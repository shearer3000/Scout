package web

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"scout/web/job"
	"scout/web/views"

	"github.com/a-h/templ"
	"github.com/google/uuid"
)

type enqueuer interface {
	Enqueue(id string, rawURL string, media bool, single bool) bool
}

type Server struct {
	jobs   *job.Store
	runner enqueuer
	logger *slog.Logger
}

func NewServer(jobs *job.Store, runner enqueuer, logger *slog.Logger) http.Handler {
	server := &Server{jobs: jobs, runner: runner, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", server.index)
	mux.HandleFunc("POST /crawls", server.createCrawl)
	mux.HandleFunc("POST /crawls/{id}/replay", server.replayCrawl)
	mux.HandleFunc("DELETE /crawls", server.clearCrawls)
	mux.HandleFunc("GET /crawls/{id}", server.getCrawl)
	mux.HandleFunc("GET /crawls/{id}/results", server.getCrawlResults)
	mux.HandleFunc("GET /crawls/{id}/results/{index}/backlinks", server.getBacklinks)
	return mux
}

func (server *Server) index(w http.ResponseWriter, r *http.Request) {
	server.render(w, r, http.StatusOK, views.Page(server.jobs.List()))
}

func (server *Server) createCrawl(w http.ResponseWriter, r *http.Request) {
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
	source, exists := server.jobs.Get(r.PathValue("id"))
	if !exists {
		http.NotFound(w, r)
		return
	}
	if source.Status != job.StatusCompleted {
		http.Error(w, "Only completed crawls can be replayed", http.StatusConflict)
		return
	}

	server.startCrawl(w, r, source.URL, source.Media, source.Single)
}

func (server *Server) startCrawl(w http.ResponseWriter, r *http.Request, rawURL string, media bool, single bool) {
	now := time.Now().UTC()
	crawl := job.Crawl{
		ID:        uuid.NewString(),
		URL:       rawURL,
		Media:     media,
		Single:    single,
		Status:    job.StatusQueued,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if !server.jobs.Create(crawl) {
		http.Error(w, "Unable to create crawl", http.StatusInternalServerError)
		return
	}
	if !server.runner.Enqueue(crawl.ID, crawl.URL, crawl.Media, crawl.Single) {
		server.jobs.Update(crawl.ID, func(crawl *job.Crawl) {
			crawl.Status = job.StatusFailed
			crawl.Error = "The crawl queue is full."
			crawl.UpdatedAt = time.Now().UTC()
		})
		http.Error(w, "Crawl queue is full", http.StatusServiceUnavailable)
		return
	}

	w.Header().Set("Location", "/crawls/"+url.PathEscape(crawl.ID))
	server.render(w, r, http.StatusAccepted, views.CreateCrawlResponse(crawl))
}

func (server *Server) clearCrawls(w http.ResponseWriter, r *http.Request) {
	server.jobs.Clear()
	server.render(w, r, http.StatusOK, views.ClearCrawlsResponse())
}

func (server *Server) getCrawl(w http.ResponseWriter, r *http.Request) {
	crawl, exists := server.jobs.Get(r.PathValue("id"))
	if !exists {
		http.NotFound(w, r)
		return
	}
	server.render(w, r, http.StatusOK, views.CrawlRow(crawl))
}

func (server *Server) getCrawlResults(w http.ResponseWriter, r *http.Request) {
	crawl, exists := server.jobs.Get(r.PathValue("id"))
	if !exists {
		http.NotFound(w, r)
		return
	}
	server.render(w, r, http.StatusOK, views.CrawlResults(crawl))
}

func (server *Server) getBacklinks(w http.ResponseWriter, r *http.Request) {
	crawl, exists := server.jobs.Get(r.PathValue("id"))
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
