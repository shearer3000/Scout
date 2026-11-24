package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"scout/crawler"
	"scout/web/job"

	"github.com/google/uuid"
)

func sessionRequest(ownerID, method, path string) *http.Request {
	request := httptest.NewRequest(method, path, nil)
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: ownerID})
	return request
}

type recordingEnqueuer struct {
	id        string
	clientIP  string
	url       string
	media     bool
	single    bool
	calls     int
	redirects []crawler.RedirectInput
}

func TestFavicon(t *testing.T) {
	handler := NewServer(job.NewStore(), &recordingEnqueuer{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		t.Run(method, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(method, "/favicon.svg", nil))

			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
			}
			if got := response.Header().Get("Content-Type"); got != "image/svg+xml" {
				t.Fatalf("Content-Type = %q, want image/svg+xml", got)
			}
			if method == http.MethodGet {
				body := response.Body.String()
				for _, want := range []string{
					`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 82 82" fill="#202020" shape-rendering="crispEdges">`,
					`<rect x="22" y="1" width="54" height="19"/>`,
					`<rect x="6" y="16" width="19" height="20"/>`,
					`<rect x="22" y="32" width="37" height="19"/>`,
					`<rect x="56" y="47" width="20" height="19"/>`,
					`<rect x="6" y="63" width="53" height="19"/>`,
				} {
					if !strings.Contains(body, want) {
						t.Fatalf("favicon is missing %q: %s", want, body)
					}
				}
			}
			if method == http.MethodHead && response.Body.Len() != 0 {
				t.Fatal("HEAD response must not contain a body")
			}
		})
	}
}

func (queue *recordingEnqueuer) Enqueue(id string, rawURL string, media bool, single bool, clientIP string) bool {
	queue.id = id
	queue.clientIP = clientIP
	queue.url = rawURL
	queue.media = media
	queue.single = single
	queue.calls++
	return true
}

func (*recordingEnqueuer) Cancel(string) {}

func (queue *recordingEnqueuer) EnqueueRedirectCheck(id string, inputs []crawler.RedirectInput, clientIP string) bool {
	queue.id = id
	queue.clientIP = clientIP
	queue.redirects = append([]crawler.RedirectInput(nil), inputs...)
	queue.calls++
	return true
}

func TestCreateCrawlReturnsAcceptedTemplFragment(t *testing.T) {
	jobs := job.NewStore()
	queue := &recordingEnqueuer{}
	handler := NewServer(jobs, queue, slog.New(slog.NewTextHandler(io.Discard, nil)))
	form := url.Values{"url": {"https://example.com/docs"}, "media": {"on"}, "single": {"on"}}
	request := httptest.NewRequest(http.MethodPost, "/crawls", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusAccepted, response.Body.String())
	}
	if uuid.Validate(queue.id) != nil {
		t.Fatalf("queued ID %q is not a UUID", queue.id)
	}
	if queue.url != "https://example.com/docs" || !queue.media || !queue.single || queue.calls != 1 {
		t.Fatalf("queued request = (%q, %t, %t, %d calls), want URL, media, single, one call", queue.url, queue.media, queue.single, queue.calls)
	}
	if response.Header().Get("Location") != "/crawls/"+queue.id {
		t.Fatalf("Location = %q, want crawl resource", response.Header().Get("Location"))
	}
	if !strings.Contains(response.Body.String(), queue.id) || !strings.Contains(response.Body.String(), "queued") {
		t.Fatalf("response fragment does not contain queued crawl: %s", response.Body.String())
	}
	if !strings.Contains(response.Body.String(), ">"+queue.id[:8]+"</span>") {
		t.Fatalf("response fragment does not contain abbreviated crawl ID: %s", response.Body.String())
	}

	stored, exists := jobs.Get(queue.id)
	if !exists || stored.URL != queue.url || !stored.Media || !stored.Single || stored.Status != job.StatusQueued {
		t.Fatalf("stored crawl = %+v, exists = %t", stored, exists)
	}
}

func TestCreateCrawlDefaultsToHTTPS(t *testing.T) {
	queue := &recordingEnqueuer{}
	handler := NewServer(job.NewStore(), queue, slog.New(slog.NewTextHandler(io.Discard, nil)))
	request := httptest.NewRequest(http.MethodPost, "/crawls", strings.NewReader("url=example.com"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusAccepted, response.Body.String())
	}
	if queue.url != "https://example.com" || queue.media || queue.single || queue.calls != 1 {
		t.Fatalf("queued request = (%q, %d calls), want HTTPS URL and one call", queue.url, queue.calls)
	}
}

func TestCreateCrawlReturnsHTMXValidationFragment(t *testing.T) {
	queue := &recordingEnqueuer{}
	handler := NewServer(job.NewStore(), queue, slog.New(slog.NewTextHandler(io.Discard, nil)))
	request := httptest.NewRequest(http.MethodPost, "/crawls", strings.NewReader("url=ftp%3A%2F%2Fexample.com"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnprocessableEntity)
	}
	if response.Header().Get("HX-Retarget") != "#form-error" || response.Header().Get("HX-Reswap") != "innerHTML" {
		t.Fatalf("htmx headers = %q, %q", response.Header().Get("HX-Retarget"), response.Header().Get("HX-Reswap"))
	}
	if queue.calls != 0 || !strings.Contains(response.Body.String(), "absolute HTTP or HTTPS URL") {
		t.Fatalf("invalid request was queued or error was not rendered: %s", response.Body.String())
	}
}

func TestReplayCrawlCreatesFreshJobWithOriginalSettings(t *testing.T) {
	jobs := job.NewStore()
	ownerID := jobs.Session("", time.Now())
	sourceID := "123e4567-e89b-12d3-a456-426614174000"
	jobs.Create(job.Crawl{
		ID:        sourceID,
		OwnerID:   ownerID,
		URL:       "https://example.com/docs",
		Media:     true,
		Single:    true,
		Status:    job.StatusCompleted,
		UpdatedAt: time.Now(),
	})
	queue := &recordingEnqueuer{}
	handler := NewServer(jobs, queue, slog.New(slog.NewTextHandler(io.Discard, nil)))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, sessionRequest(ownerID, http.MethodPost, "/crawls/"+sourceID+"/replay"))

	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusAccepted, response.Body.String())
	}
	if uuid.Validate(queue.id) != nil || queue.id == sourceID {
		t.Fatalf("queued ID %q is not a fresh UUID", queue.id)
	}
	if queue.url != "https://example.com/docs" || !queue.media || !queue.single || queue.calls != 1 {
		t.Fatalf("queued request = (%q, %t, %t, %d calls), want original settings and one call", queue.url, queue.media, queue.single, queue.calls)
	}
	stored, exists := jobs.Get(queue.id)
	if !exists || !stored.Single || stored.Status != job.StatusQueued || stored.Result != nil || stored.Error != "" {
		t.Fatalf("replayed crawl = %+v, exists = %t", stored, exists)
	}
	if !strings.Contains(response.Body.String(), queue.id) || !strings.Contains(response.Body.String(), "queued") {
		t.Fatalf("response fragment does not contain replayed crawl: %s", response.Body.String())
	}
}

func TestReplayCrawlRejectsUnavailableSource(t *testing.T) {
	tests := []struct {
		name       string
		sourceID   string
		status     job.Status
		wantStatus int
	}{
		{name: "unknown", sourceID: "missing", wantStatus: http.StatusNotFound},
		{name: "running", sourceID: "crawl-id", status: job.StatusRunning, wantStatus: http.StatusConflict},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			jobs := job.NewStore()
			ownerID := jobs.Session("", time.Now())
			if test.status != "" {
				jobs.Create(job.Crawl{ID: test.sourceID, OwnerID: ownerID, URL: "https://example.com", Status: test.status})
			}
			queue := &recordingEnqueuer{}
			handler := NewServer(jobs, queue, slog.New(slog.NewTextHandler(io.Discard, nil)))
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, sessionRequest(ownerID, http.MethodPost, "/crawls/"+test.sourceID+"/replay"))

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, test.wantStatus)
			}
			if queue.calls != 0 {
				t.Fatalf("Enqueue() calls = %d, want 0", queue.calls)
			}
		})
	}
}

func TestCancelCrawl(t *testing.T) {
	for _, test := range []struct {
		name    string
		status  job.Status
		foreign bool
		code    int
	}{
		{name: "queued", status: job.StatusQueued, code: http.StatusOK},
		{name: "running", status: job.StatusRunning, code: http.StatusOK},
		{name: "cancelled", status: job.StatusCancelled, code: http.StatusOK},
		{name: "completed", status: job.StatusCompleted, code: http.StatusOK},
		{name: "failed", status: job.StatusFailed, code: http.StatusOK},
		{name: "missing", code: http.StatusNotFound},
		{name: "foreign", status: job.StatusRunning, foreign: true, code: http.StatusNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			jobs := job.NewStore()
			owner := jobs.Session("", time.Now())
			if test.status != "" {
				jobs.Create(job.Crawl{ID: "cancel-me", OwnerID: owner, Status: test.status, UpdatedAt: time.Now()})
			}
			requester := owner
			if test.foreign {
				requester = jobs.Session("", time.Now())
			}
			handler := NewServer(jobs, &Runner{jobs: jobs}, slog.New(slog.NewTextHandler(io.Discard, nil)))
			for range 2 {
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, sessionRequest(requester, http.MethodPost, "/crawls/cancel-me/cancel"))
				if response.Code != test.code {
					t.Fatalf("status = %d, want %d: %s", response.Code, test.code, response.Body.String())
				}
				want := test.status
				if !test.foreign && (want == job.StatusQueued || want == job.StatusRunning) {
					want = job.StatusCancelled
				}
				if crawl, exists := jobs.Get("cancel-me"); exists {
					if crawl.Status != want {
						t.Fatalf("status = %q, want %q", crawl.Status, want)
					}
					if test.code == http.StatusOK && (!strings.Contains(response.Body.String(), string(want)) || strings.Contains(response.Body.String(), `hx-trigger="every 1s"`)) {
						t.Fatalf("response is not a terminal crawl row: %s", response.Body.String())
					}
				}
			}
		})
	}
}

func TestGetCrawlResultsReturnsSelectedCrawl(t *testing.T) {
	crawlID := "123e4567-e89b-12d3-a456-426614174000"
	jobs := job.NewStore()
	ownerID := jobs.Session("", time.Now())
	jobs.Create(job.Crawl{
		ID:      crawlID,
		OwnerID: ownerID,
		URL:     "https://example.com/docs",
		Status:  job.StatusRunning,
	})
	handler := NewServer(jobs, &recordingEnqueuer{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, sessionRequest(ownerID, http.MethodGet, "/crawls/"+crawlID+"/results"))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	body := response.Body.String()
	if !strings.Contains(body, "example.com") || !strings.Contains(body, "Results") || !strings.Contains(body, "Crawling") || !strings.Contains(body, ">123e4567</span>") {
		t.Fatalf("result fragment does not describe selected crawl: %s", body)
	}
}

func TestGetBacklinksReturnsSelectedResultBacklinks(t *testing.T) {
	crawlID := "123e4567-e89b-12d3-a456-426614174000"
	result := crawler.CrawlResult{Links: []crawler.LinkResult{
		{URL: "https://example.com/first"},
		{URL: "https://example.com/second", Backlinks: []string{"https://example.com/source"}},
	}}
	jobs := job.NewStore()
	ownerID := jobs.Session("", time.Now())
	jobs.Create(job.Crawl{ID: crawlID, OwnerID: ownerID, Status: job.StatusCompleted, Result: &result, UpdatedAt: time.Now()})
	handler := NewServer(jobs, &recordingEnqueuer{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, sessionRequest(ownerID, http.MethodGet, "/crawls/"+crawlID+"/results/1/backlinks"))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}
	body := response.Body.String()
	if !strings.Contains(body, `id="backlinks-1"`) || !strings.Contains(body, "https://example.com/source") {
		t.Fatalf("backlink fragment does not describe selected result: %s", body)
	}
}

func TestGetBacklinksRejectsUnavailableResult(t *testing.T) {
	crawlID := "123e4567-e89b-12d3-a456-426614174000"
	result := crawler.CrawlResult{Links: []crawler.LinkResult{{URL: "https://example.com/first"}}}
	jobs := job.NewStore()
	ownerID := jobs.Session("", time.Now())
	jobs.Create(job.Crawl{ID: crawlID, OwnerID: ownerID, Status: job.StatusCompleted, Result: &result, UpdatedAt: time.Now()})
	handler := NewServer(jobs, &recordingEnqueuer{}, slog.New(slog.NewTextHandler(io.Discard, nil)))

	for _, path := range []string{
		"/crawls/missing/results/0/backlinks",
		"/crawls/" + crawlID + "/results/not-a-number/backlinks",
		"/crawls/" + crawlID + "/results/1/backlinks",
		"/crawls/" + crawlID + "/results/0/backlinks",
	} {
		t.Run(path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, sessionRequest(ownerID, http.MethodGet, path))
			if response.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusNotFound, response.Body.String())
			}
		})
	}
}

func TestClearCrawlsDeletesAllResultsAndReturnsInitialState(t *testing.T) {
	jobs := job.NewStore()
	ownerID := jobs.Session("", time.Now())
	jobs.Create(job.Crawl{ID: "first", OwnerID: ownerID, URL: "https://example.com/", Status: job.StatusCompleted, UpdatedAt: time.Now()})
	jobs.Create(job.Crawl{ID: "second", OwnerID: ownerID, URL: "https://example.org/", Status: job.StatusFailed, UpdatedAt: time.Now()})
	handler := NewServer(jobs, &recordingEnqueuer{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, sessionRequest(ownerID, http.MethodDelete, "/crawls"))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}
	if crawls := jobs.List(); len(crawls) != 0 {
		t.Fatalf("stored crawls = %v, want none", crawls)
	}
	body := response.Body.String()
	for _, want := range []string{"No activity yet.", "Let's go", `id="quick-crawl-form"`, `id="results"`, `hx-swap-oob="innerHTML"`} {
		if !strings.Contains(body, want) {
			t.Errorf("response does not contain %q: %s", want, body)
		}
	}
}

func TestUnknownRouteReturnsNotFound(t *testing.T) {
	handler := NewServer(job.NewStore(), &recordingEnqueuer{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/unknown", nil))

	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
	}
}

func TestBrowserSessionsCannotAccessEachOthersCrawls(t *testing.T) {
	jobs := job.NewStore()
	queue := &recordingEnqueuer{}
	handler := NewServer(jobs, queue, slog.New(slog.NewTextHandler(io.Discard, nil)))
	create := func(rawURL string) (*http.Cookie, string) {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/crawls", strings.NewReader(url.Values{"url": {rawURL}}.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusAccepted {
			t.Fatalf("create status = %d; body = %s", response.Code, response.Body.String())
		}
		cookie := response.Result().Cookies()[0]
		crawlID := queue.id
		jobs.Update(crawlID, func(crawl *job.Crawl) {
			crawl.Status = job.StatusCompleted
			crawl.Result = &crawler.CrawlResult{Links: []crawler.LinkResult{{URL: rawURL, Backlinks: []string{rawURL}}}}
		})
		return cookie, crawlID
	}
	first, firstID := create("https://first.example/")
	second, secondID := create("https://second.example/")
	if first.Value == second.Value {
		t.Fatal("different browsers received the same session")
	}
	for _, browser := range []struct {
		cookie  *http.Cookie
		ownID   string
		otherID string
	}{{first, firstID, secondID}, {second, secondID, firstID}} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, sessionRequest(browser.cookie.Value, http.MethodGet, "/"))
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), browser.ownID) || strings.Contains(response.Body.String(), browser.otherID) {
			t.Fatal("homepage did not isolate browser crawls")
		}
		for _, endpoint := range []struct{ method, suffix string }{
			{http.MethodGet, ""},
			{http.MethodGet, "/results"},
			{http.MethodGet, "/results/0/backlinks"},
			{http.MethodPost, "/replay"},
		} {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, sessionRequest(browser.cookie.Value, endpoint.method, "/crawls/"+browser.otherID+endpoint.suffix))
			if response.Code != http.StatusNotFound {
				t.Fatalf("foreign %s %s status = %d, want 404", endpoint.method, endpoint.suffix, response.Code)
			}
			if endpoint.method == http.MethodGet {
				response = httptest.NewRecorder()
				handler.ServeHTTP(response, sessionRequest(browser.cookie.Value, endpoint.method, "/crawls/"+browser.ownID+endpoint.suffix))
				if response.Code != http.StatusOK {
					t.Fatalf("owner %s status = %d, want 200", endpoint.suffix, response.Code)
				}
			}
		}
	}
	if queue.calls != 2 {
		t.Fatal("foreign replay was queued")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, sessionRequest(first.Value, http.MethodDelete, "/crawls"))
	if response.Code != http.StatusOK || len(jobs.ListFor(first.Value)) != 0 || len(jobs.ListFor(second.Value)) != 1 {
		t.Fatal("clear did not isolate browser crawls")
	}
}

func TestSessionCookieSecurityAndReuse(t *testing.T) {
	for _, test := range []struct {
		name        string
		address     string
		secureProxy bool
		wantSecure  bool
	}{
		{"local HTTP", "http://example.com/", false, false},
		{"direct HTTPS", "https://example.com/", false, true},
		{"HTTPS proxy", "http://example.com/", true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			jobs := job.NewStore()
			handler := NewServer(jobs, &recordingEnqueuer{}, slog.New(slog.NewTextHandler(io.Discard, nil)), ServerOptions{SecureCookies: test.secureProxy})
			request := httptest.NewRequest(http.MethodGet, test.address, nil)
			request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "client-chosen"})
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			cookies := response.Result().Cookies()
			if len(cookies) != 1 {
				t.Fatalf("cookies = %v, want one", cookies)
			}
			cookie := cookies[0]
			if cookie.Value == "client-chosen" || uuid.Validate(cookie.Value) != nil || !cookie.HttpOnly || cookie.Secure != test.wantSecure || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.MaxAge != int(job.SessionTTL.Seconds()) {
				t.Fatalf("unexpected session cookie: %+v", cookie)
			}
			if response.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatal("response allows caching private data")
			}
			request = httptest.NewRequest(http.MethodGet, test.address, nil)
			request.AddCookie(cookie)
			response = httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Result().Cookies()[0].Value != cookie.Value {
				t.Fatal("valid cookie did not reuse session")
			}
			jobs.Expire(time.Now().Add(job.SessionTTL))
			response = httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Result().Cookies()[0].Value == cookie.Value {
				t.Fatal("expired cookie regained its session")
			}
		})
	}
}

func TestCrawlLimitDoesNotQueueExtraWork(t *testing.T) {
	jobs := job.NewStore()
	ownerID := jobs.Session("", time.Now())
	for range job.MaxJobsPerSession {
		jobs.Create(job.Crawl{ID: uuid.NewString(), OwnerID: ownerID, URL: "https://example.com/", Status: job.StatusQueued})
	}
	queue := &recordingEnqueuer{}
	handler := NewServer(jobs, queue, slog.New(slog.NewTextHandler(io.Discard, nil)))
	request := sessionRequest(ownerID, http.MethodPost, "/crawls")
	request.Body = io.NopCloser(strings.NewReader("url=example.com"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusTooManyRequests || queue.calls != 0 {
		t.Fatalf("status = %d, queue calls = %d, want 429 and no work", response.Code, queue.calls)
	}
}

func TestCrossSiteWritesAreRejected(t *testing.T) {
	for _, headers := range []map[string]string{
		{"Origin": "https://attacker.example"},
		{"Origin": "null"},
		{"Sec-Fetch-Site": "cross-site"},
	} {
		jobs := job.NewStore()
		queue := &recordingEnqueuer{}
		handler := NewServer(jobs, queue, slog.New(slog.NewTextHandler(io.Discard, nil)))
		request := httptest.NewRequest(http.MethodPost, "/crawls", strings.NewReader("url=example.com"))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for name, value := range headers {
			request.Header.Set(name, value)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden || queue.calls != 0 || len(response.Result().Cookies()) != 0 {
			t.Fatalf("cross-site headers %v: status = %d, calls = %d", headers, response.Code, queue.calls)
		}
	}
}

func TestCreateCrawlPassesClientIP(t *testing.T) {
	for _, test := range []struct {
		name       string
		remoteAddr string
		forwarded  []string
		wantIP     string
	}{
		{name: "direct IPv4", remoteAddr: "198.51.100.4:54321", wantIP: "198.51.100.4"},
		{name: "direct IPv6", remoteAddr: "[2001:db8::9]:54321", wantIP: "2001:db8::9"},
		{name: "loopback proxy with IIS port", remoteAddr: "127.0.0.1:54321", forwarded: []string{"203.0.113.8:43210"}, wantIP: "203.0.113.8"},
		{name: "loopback proxy uses rightmost forwarded IP", remoteAddr: "[::1]:54321", forwarded: []string{"198.51.100.1, 203.0.113.9:43210"}, wantIP: "203.0.113.9"},
		{name: "non-loopback ignores spoofed forwarded header", remoteAddr: "198.51.100.4:54321", forwarded: []string{"203.0.113.8"}, wantIP: "198.51.100.4"},
	} {
		t.Run(test.name, func(t *testing.T) {
			queue := &recordingEnqueuer{}
			handler := NewServer(job.NewStore(), queue, slog.New(slog.NewTextHandler(io.Discard, nil)))
			request := httptest.NewRequest(http.MethodPost, "/crawls", strings.NewReader("url=https://example.com"))
			request.RemoteAddr = test.remoteAddr
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			for _, value := range test.forwarded {
				request.Header.Add("X-Forwarded-For", value)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusAccepted {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusAccepted)
			}
			if queue.clientIP != test.wantIP {
				t.Fatalf("clientIP = %q, want %q", queue.clientIP, test.wantIP)
			}
		})
	}
}
