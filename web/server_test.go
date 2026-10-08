package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"scout/crawler"
	"scout/web/job"

	"github.com/google/uuid"
)

type recordingEnqueuer struct {
	id     string
	url    string
	media  bool
	single bool
	calls  int
}

func (queue *recordingEnqueuer) Enqueue(id string, rawURL string, media bool, single bool) bool {
	queue.id = id
	queue.url = rawURL
	queue.media = media
	queue.single = single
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
	sourceID := "123e4567-e89b-12d3-a456-426614174000"
	jobs.Create(job.Crawl{
		ID:     sourceID,
		URL:    "https://example.com/docs",
		Media:  true,
		Single: true,
		Status: job.StatusCompleted,
	})
	queue := &recordingEnqueuer{}
	handler := NewServer(jobs, queue, slog.New(slog.NewTextHandler(io.Discard, nil)))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/crawls/"+sourceID+"/replay", nil))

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
			if test.status != "" {
				jobs.Create(job.Crawl{ID: test.sourceID, URL: "https://example.com", Status: test.status})
			}
			queue := &recordingEnqueuer{}
			handler := NewServer(jobs, queue, slog.New(slog.NewTextHandler(io.Discard, nil)))
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/crawls/"+test.sourceID+"/replay", nil))

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, test.wantStatus)
			}
			if queue.calls != 0 {
				t.Fatalf("Enqueue() calls = %d, want 0", queue.calls)
			}
		})
	}
}

func TestGetCrawlResultsReturnsSelectedCrawl(t *testing.T) {
	crawlID := "123e4567-e89b-12d3-a456-426614174000"
	jobs := job.NewStore()
	jobs.Create(job.Crawl{
		ID:     crawlID,
		URL:    "https://example.com/docs",
		Status: job.StatusRunning,
	})
	handler := NewServer(jobs, &recordingEnqueuer{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/crawls/"+crawlID+"/results", nil))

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
	jobs.Create(job.Crawl{ID: crawlID, Status: job.StatusCompleted, Result: &result})
	handler := NewServer(jobs, &recordingEnqueuer{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/crawls/"+crawlID+"/results/1/backlinks", nil))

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
	jobs.Create(job.Crawl{ID: crawlID, Status: job.StatusCompleted, Result: &result})
	handler := NewServer(jobs, &recordingEnqueuer{}, slog.New(slog.NewTextHandler(io.Discard, nil)))

	for _, path := range []string{
		"/crawls/missing/results/0/backlinks",
		"/crawls/" + crawlID + "/results/not-a-number/backlinks",
		"/crawls/" + crawlID + "/results/1/backlinks",
		"/crawls/" + crawlID + "/results/0/backlinks",
	} {
		t.Run(path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
			if response.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusNotFound, response.Body.String())
			}
		})
	}
}

func TestClearCrawlsDeletesAllResultsAndReturnsInitialState(t *testing.T) {
	jobs := job.NewStore()
	jobs.Create(job.Crawl{ID: "first", URL: "https://example.com/", Status: job.StatusCompleted})
	jobs.Create(job.Crawl{ID: "second", URL: "https://example.org/", Status: job.StatusFailed})
	handler := NewServer(jobs, &recordingEnqueuer{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodDelete, "/crawls", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}
	if crawls := jobs.List(); len(crawls) != 0 {
		t.Fatalf("stored crawls = %v, want none", crawls)
	}
	body := response.Body.String()
	for _, want := range []string{"No activity yet.", "Let's go!", `id="quick-crawl-form"`, `id="results"`, `hx-swap-oob="innerHTML"`} {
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
