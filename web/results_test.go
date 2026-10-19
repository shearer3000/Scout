package web

import (
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"scout/crawler"
	"scout/web/job"
)

func TestResultRowsEndpoint(t *testing.T) {
	original := resultsDelay
	resultsDelay = 0
	t.Cleanup(func() { resultsDelay = original })
	jobs := job.NewStore()
	owner := jobs.Session("", time.Now())
	links := make([]crawler.LinkResult, 601)
	for index := range links {
		links[index] = crawler.LinkResult{URL: fmt.Sprintf("https://example.com/match-%03d", index), StatusCode: 200}
		if index%2 == 0 {
			links[index].StatusCode = 404
			links[index].Backlinks = []string{"https://example.com/source"}
		}
	}
	jobs.Create(job.Crawl{ID: "done", OwnerID: owner, Status: job.StatusCompleted, UpdatedAt: time.Now(), Result: &crawler.CrawlResult{Links: links}})
	jobs.Create(job.Crawl{ID: "running", OwnerID: owner, Status: job.StatusRunning})
	handler := NewServer(jobs, &recordingEnqueuer{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	for _, test := range []struct {
		path   string
		status int
		count  int
		more   bool
	}{
		{"/crawls/done/results/rows?view=all", 200, 200, true},
		{"/crawls/done/results/rows?view=all&page=2", 200, 200, true},
		{"/crawls/done/results/rows?view=all&page=4", 200, 1, false},
		{"/crawls/done/results/rows?view=warnings", 200, 200, true},
		{"/crawls/done/results/rows?view=warnings&page=2&q=match", 200, 101, false},
		{"/crawls/done/results/rows?view=warnings&q=match-600", 200, 1, false},
		{"/crawls/done/results/rows?view=all&q=absent", 200, 0, false},
		{"/crawls/done/results/rows?view=all&page=20", 200, 0, false},
		{"/crawls/done/results/rows", 400, 0, false},
		{"/crawls/done/results/rows?view=invalid", 400, 0, false},
		{"/crawls/done/results/rows?view=all&page=0", 400, 0, false},
		{"/crawls/done/results/rows?view=all&page=-1", 400, 0, false},
		{"/crawls/done/results/rows?view=all&page=", 400, 0, false},
		{"/crawls/done/results/rows?view=all&page=abc", 400, 0, false},
		{"/crawls/done/results/rows?view=all&page=9223372036854775807", 400, 0, false},
		{"/crawls/missing/results/rows?view=all", 404, 0, false},
		{"/crawls/running/results/rows?view=all", 404, 0, false},
	} {
		t.Run(test.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, sessionRequest(owner, http.MethodGet, test.path))
			body := response.Body.String()
			if response.Code != test.status || strings.Count(body, `class="result-group"`) != test.count ||
				strings.Contains(body, `class="results-next-page"`) != test.more {
				t.Fatalf("status=%d rows=%d more=%t", response.Code, strings.Count(body, `class="result-group"`), strings.Contains(body, `class="results-next-page"`))
			}
		})
	}

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, sessionRequest(owner, http.MethodGet, "/crawls/done/results/rows?view=warnings&page=2&q=match"))
	if !strings.Contains(response.Body.String(), "/results/400/backlinks") ||
		strings.Contains(response.Body.String(), "/results/0/backlinks") ||
		strings.Contains(response.Body.String(), "<table") {
		t.Fatal("subsequent page has incorrect backlink indexes or includes a nested table")
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, sessionRequest(owner, http.MethodGet, "/crawls/done/results/rows?view=warnings&q=match"))
	body := html.UnescapeString(response.Body.String())
	for _, want := range []string{"page=2&q=match&view=warnings", `hx-target="this"`, `hx-swap="outerHTML"`, `hx-trigger="intersect once, retry"`,
		`class="results-loading" role="status"`, "Loading more results...", `class="results-load-error" role="alert" hidden`, ">Retry</button>"} {
		if !strings.Contains(body, want) {
			t.Fatalf("infinite scroll trigger missing %q", want)
		}
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, sessionRequest(jobs.Session("", time.Now()), http.MethodGet, "/crawls/done/results/rows?view=all"))
	if response.Code != http.StatusNotFound {
		t.Fatal("results endpoint exposed another session's results")
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, sessionRequest(owner, http.MethodGet, "/crawls/done/results"))
	if strings.Contains(response.Body.String(), `class="result-group"`) ||
		!strings.Contains(response.Body.String(), ">601</dd>") ||
		!strings.Contains(response.Body.String(), ">301</dd>") {
		t.Fatal("initial response must contain full statistics without result rows")
	}
}
