package web

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"scout/crawler"
	"scout/web/job"
	"scout/web/preset"
	"scout/web/views"

	"github.com/a-h/templ"
	"github.com/google/uuid"
)

type enqueuer interface {
	Enqueue(id string, rawURL string, media bool, single bool, clientIP string) bool
	EnqueueRedirectCheck(id string, inputs []crawler.RedirectInput, clientIP string) bool
	Cancel(id string)
}

type Server struct {
	jobs          *job.Store
	runner        enqueuer
	logger        *slog.Logger
	secureCookies bool
	presets       []preset.CrawlerPreset
}

const sessionCookieName = "scout_session"

// Set to 0 to disable simulated latency between result batches.
var resultsDelay = 0 * time.Millisecond

//go:embed favicon.svg
var assets embed.FS

type sessionKey struct{}

type ServerOptions struct {
	SecureCookies bool
	Presets       []preset.CrawlerPreset
}

func NewServer(jobs *job.Store, runner enqueuer, logger *slog.Logger, options ...ServerOptions) http.Handler {
	server := &Server{jobs: jobs, runner: runner, logger: logger}
	if len(options) > 0 {
		server.secureCookies = options[0].SecureCookies
		server.presets = options[0].Presets
	}
	mux := http.NewServeMux()
	mux.Handle("GET /favicon.svg", http.FileServerFS(assets))
	mux.HandleFunc("GET /{$}", server.index)
	mux.HandleFunc("POST /crawls", server.createCrawl)
	mux.HandleFunc("POST /redirect-checks", server.createRedirectCheck)
	mux.HandleFunc("POST /crawls/batch", server.createCrawls)
	mux.HandleFunc("POST /api/presets/trigger", server.triggerPreset)
	mux.HandleFunc("POST /crawls/{id}/replay", server.replayCrawl)
	mux.HandleFunc("POST /crawls/{id}/cancel", server.cancelCrawl)
	mux.HandleFunc("DELETE /crawls", server.clearCrawls)
	mux.HandleFunc("GET /crawls/{id}", server.getCrawl)
	mux.HandleFunc("GET /crawls/{id}/results", server.getCrawlResults)
	mux.HandleFunc("GET /crawls/{id}/results/rows", server.getResultRows)
	mux.HandleFunc("GET /crawls/{id}/results/{index}/backlinks", server.getBacklinks)
	return server.withSession(mux)
}

func (server *Server) withSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(w, "Cross-site requests are not allowed", http.StatusForbidden)
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				parsed, err := url.Parse(origin)
				scheme := "http"
				if r.TLS != nil || server.secureCookies {
					scheme = "https"
				}
				if err != nil || parsed.Scheme != scheme || !strings.EqualFold(parsed.Host, r.Host) {
					http.Error(w, "Cross-site requests are not allowed", http.StatusForbidden)
					return
				}
			}
		}

		id := ""
		if cookie, err := r.Cookie(sessionCookieName); err == nil {
			id = cookie.Value
		}
		now := time.Now().UTC()
		id = server.jobs.Session(id, now)
		if id == "" {
			http.Error(w, "Session capacity reached", http.StatusServiceUnavailable)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name: sessionCookieName, Value: id, Path: "/",
			HttpOnly: true, Secure: r.TLS != nil || server.secureCookies,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   int(job.SessionTTL.Seconds()), Expires: now.Add(job.SessionTTL),
		})
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey{}, id)))
	})
}

func sessionID(r *http.Request) string {
	id, _ := r.Context().Value(sessionKey{}).(string)
	return id
}

func (server *Server) index(w http.ResponseWriter, r *http.Request) {
	server.render(w, r, http.StatusOK, views.Page(server.jobs.ListFor(sessionID(r)), server.presets...))
}

func (server *Server) createCrawl(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8*1024)
	if err := r.ParseForm(); err != nil {
		server.validationError(w, r, "Unable to read the submitted form.")
		return
	}

	rawURL, valid := normaliseURL(r.FormValue("url"))
	if !valid {
		server.validationError(w, r, "Enter an absolute HTTP or HTTPS URL.")
		return
	}

	server.startCrawl(w, r, rawURL, r.Form.Has("media"), r.Form.Has("single"))
}

func (server *Server) replayCrawl(w http.ResponseWriter, r *http.Request) {
	source, exists := server.jobs.GetFor(sessionID(r), r.PathValue("id"))
	if !exists {
		http.NotFound(w, r)
		return
	}
	if source.Status != job.StatusCompleted {
		http.Error(w, "Only completed crawls can be replayed", http.StatusConflict)
		return
	}

	if source.Kind == job.KindRedirectCheck {
		server.startRedirectCheck(w, r, source.RedirectInputs, false)
	} else {
		server.startCrawl(w, r, source.URL, source.Media, source.Single)
	}
}

func (server *Server) cancelCrawl(w http.ResponseWriter, r *http.Request) {
	if _, exists := server.jobs.GetFor(sessionID(r), r.PathValue("id")); !exists {
		http.NotFound(w, r)
		return
	}
	server.runner.Cancel(r.PathValue("id"))
	server.getCrawl(w, r)
}

func (server *Server) createCrawls(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8*1024)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Unable to read the submitted addresses (maximum 8 KB).", http.StatusBadRequest)
		return
	}
	formID := r.FormValue("formID")
	if formID != "crawl-form" && formID != "quick-crawl-form" {
		http.Error(w, "Invalid crawl form.", http.StatusBadRequest)
		return
	}
	addresses := strings.FieldsFunc(r.FormValue("url"), func(r rune) bool {
		return r == ',' || unicode.IsSpace(r)
	})
	failed := make([]string, 0)
	messages := make([]string, 0)
	crawls := make([]job.Crawl, 0)
	for _, address := range addresses {
		rawURL, valid := normaliseURL(address)
		if !valid {
			failed = append(failed, address)
			messages = append(messages, address+": Enter an HTTP or HTTPS address.")
			continue
		}
		crawl, _, message := server.queueCrawl(r, rawURL, r.Form.Has("media"), r.Form.Has("single"))
		if crawl.ID != "" {
			crawls = append(crawls, crawl)
		}
		if message != "" {
			failed = append(failed, address)
			messages = append(messages, address+": "+message)
		}
	}
	if len(addresses) == 0 {
		messages = append(messages, "Enter at least one HTTP or HTTPS address.")
	}
	event, err := json.Marshal(map[string]any{
		"batchFinished": map[string]any{"formID": formID, "failed": failed, "complete": len(messages) == 0},
	})
	if err != nil {
		server.logger.Error("encode batch event", "error", err)
		http.Error(w, "Unable to render the submission outcome.", http.StatusInternalServerError)
		return
	}
	status := http.StatusAccepted
	if len(messages) > 0 {
		status = http.StatusMultiStatus
		if len(failed) == len(addresses) {
			status = http.StatusUnprocessableEntity
		}
	}
	w.Header().Set("HX-Trigger", string(event))
	w.Header().Set("HX-Retarget", "#"+formID+" .form-errors")
	server.render(w, r, status, views.BatchCrawlResponse(crawls, messages))
}

func (server *Server) startCrawl(w http.ResponseWriter, r *http.Request, rawURL string, media bool, single bool) {
	crawl, status, message := server.queueCrawl(r, rawURL, media, single)
	if message != "" {
		http.Error(w, message, status)
		return
	}
	w.Header().Set("Location", "/crawls/"+url.PathEscape(crawl.ID))
	server.render(w, r, http.StatusAccepted, views.CreateCrawlResponse(crawl))
}

func (server *Server) queueCrawl(r *http.Request, rawURL string, media bool, single bool) (job.Crawl, int, string) {
	return server.queueJob(r, job.Crawl{Kind: job.KindCrawl, URL: rawURL, Media: media, Single: single})
}

func (server *Server) queueJob(r *http.Request, crawl job.Crawl) (job.Crawl, int, string) {
	now := time.Now().UTC()
	crawl.ID, crawl.OwnerID = uuid.NewString(), sessionID(r)
	crawl.Status, crawl.CreatedAt, crawl.UpdatedAt = job.StatusQueued, now, now
	if !server.jobs.Create(crawl) {
		return job.Crawl{}, http.StatusTooManyRequests, "Crawl capacity reached. Clear old crawls or try again later."
	}
	ip := clientIP(r)
	var queued bool
	if crawl.Kind == job.KindRedirectCheck {
		queued = server.runner.EnqueueRedirectCheck(crawl.ID, crawl.RedirectInputs, ip)
	} else {
		queued = server.runner.Enqueue(crawl.ID, crawl.URL, crawl.Media, crawl.Single, ip)
	}
	if !queued {
		server.jobs.Update(crawl.ID, func(crawl *job.Crawl) {
			crawl.Status = job.StatusFailed
			crawl.Error = "The crawl queue is full."
			crawl.UpdatedAt = time.Now().UTC()
		})
		crawl.Status = job.StatusFailed
		crawl.Error = "The crawl queue is full."
		return crawl, http.StatusServiceUnavailable, "Crawl queue is full. Try again later."
	}
	return crawl, http.StatusAccepted, ""
}

func (server *Server) clearCrawls(w http.ResponseWriter, r *http.Request) {
	server.jobs.ClearFor(sessionID(r))
	server.render(w, r, http.StatusOK, views.ClearCrawlsResponse())
}

func (server *Server) getCrawl(w http.ResponseWriter, r *http.Request) {
	crawl, exists := server.jobs.GetFor(sessionID(r), r.PathValue("id"))
	if !exists {
		http.NotFound(w, r)
		return
	}
	server.render(w, r, http.StatusOK, views.CrawlRow(crawl))
}

func (server *Server) getCrawlResults(w http.ResponseWriter, r *http.Request) {
	crawl, exists := server.jobs.SummaryFor(sessionID(r), r.PathValue("id"))
	if !exists {
		http.NotFound(w, r)
		return
	}
	if crawl.Kind == job.KindRedirectCheck {
		server.render(w, r, http.StatusOK, views.RedirectResults(crawl))
	} else {
		server.render(w, r, http.StatusOK, views.CrawlResults(crawl))
	}
}

func (server *Server) getResultRows(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	view := query.Get("view")
	if view != "all" && view != "warnings" {
		http.Error(w, "Invalid results view", http.StatusBadRequest)
		return
	}
	page := 1
	if query.Has("page") {
		var err error
		page, err = strconv.Atoi(query.Get("page"))
		if err != nil || page < 1 || page > int(^uint(0)>>1)/job.ResultsPageSize {
			http.Error(w, "Invalid results page", http.StatusBadRequest)
			return
		}
	}
	summary, exists := server.jobs.SummaryFor(sessionID(r), r.PathValue("id"))
	if !exists {
		http.NotFound(w, r)
		return
	}
	if summary.Kind == job.KindRedirectCheck {
		if page != 1 {
			http.Error(w, "Invalid redirect results page", http.StatusBadRequest)
			return
		}
		rows, exists := server.jobs.RedirectResultsFor(sessionID(r), r.PathValue("id"), view == "warnings", query.Get("q"))
		if !exists {
			http.NotFound(w, r)
			return
		}
		server.render(w, r, http.StatusOK, views.RedirectTable(rows))
		return
	}
	results, exists := server.jobs.ResultsFor(sessionID(r), r.PathValue("id"), view == "warnings", query.Get("q"), page)
	if !exists {
		http.NotFound(w, r)
		return
	}
	if page > 1 && resultsDelay > 0 {
		timer := time.NewTimer(resultsDelay)
		defer timer.Stop()
		select {
		case <-r.Context().Done():
			return
		case <-timer.C:
		}
	}
	if page == 1 {
		server.render(w, r, http.StatusOK, views.ResultTable(r.PathValue("id"), results, view, query.Get("q")))
	} else {
		server.render(w, r, http.StatusOK, views.ResultRows(r.PathValue("id"), results, view, query.Get("q"), page))
	}
}

func (server *Server) getBacklinks(w http.ResponseWriter, r *http.Request) {
	crawl, exists := server.jobs.GetFor(sessionID(r), r.PathValue("id"))
	if !exists || crawl.Result == nil {
		http.NotFound(w, r)
		return
	}

	index, err := strconv.Atoi(r.PathValue("index"))
	if err != nil || index < 0 || index >= len(crawl.Result.Links) {
		http.NotFound(w, r)
		return
	}

	backlinks := crawl.Result.Links[index].Backlinks
	if len(backlinks) == 0 {
		http.NotFound(w, r)
		return
	}

	server.render(w, r, http.StatusOK, views.BacklinksRow(index, backlinks))
}

func (server *Server) validationError(w http.ResponseWriter, r *http.Request, message string) {
	w.Header().Set("HX-Retarget", "#form-error")
	w.Header().Set("HX-Reswap", "innerHTML")
	server.render(w, r, http.StatusUnprocessableEntity, views.FormError(message))
}

func (server *Server) render(w http.ResponseWriter, r *http.Request, status int, component templ.Component) {
	var body bytes.Buffer
	if err := component.Render(r.Context(), &body); err != nil {
		server.logger.Error("render template", "error", err)
		http.Error(w, "Unable to render response", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if _, err := body.WriteTo(w); err != nil {
		server.logger.Error("write response", "error", err)
	}
}

func normaliseURL(rawURL string) (string, bool) {
	rawURL = strings.TrimSpace(rawURL)
	if !strings.Contains(rawURL, "://") {
		rawURL = "https://" + strings.TrimPrefix(rawURL, "//")
	}

	parsed, err := url.ParseRequestURI(rawURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", false
	}
	return parsed.String(), true
}

func clientIP(r *http.Request) string {
	remote, ok := parseIP(r.RemoteAddr)
	if !ok {
		return ""
	}
	if remote.IsLoopback() {
		// IIS ARR proxies over loopback and appends the peer address to X-Forwarded-For.
		headers := r.Header.Values("X-Forwarded-For")
		for i := len(headers) - 1; i >= 0; i-- {
			parts := strings.Split(headers[i], ",")
			for j := len(parts) - 1; j >= 0; j-- {
				if addr, ok := parseIP(parts[j]); ok {
					return addr.String()
				}
			}
		}
	}
	return remote.String()
}

func parseIP(raw string) (netip.Addr, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return netip.Addr{}, false
	}
	if addr, err := netip.ParseAddr(raw); err == nil {
		return addr.Unmap(), true
	}
	host, _, err := net.SplitHostPort(raw)
	if err != nil {
		return netip.Addr{}, false
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}
