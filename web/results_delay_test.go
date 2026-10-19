package web

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"scout/crawler"
	"scout/web/job"
)

func TestResultsDelayAppliesOnlyToSubsequentPages(t *testing.T) {
	for _, test := range []struct {
		name  string
		delay time.Duration
		path  string
		want  time.Duration
	}{
		{"zero", 0, "/results/rows?view=all&page=2", 0},
		{"summary", 2000 * time.Millisecond, "/results", 0},
		{"implicit first page", 2000 * time.Millisecond, "/results/rows?view=all", 0},
		{"explicit first page", 2000 * time.Millisecond, "/results/rows?view=all&page=1", 0},
		{"second page", 2000 * time.Millisecond, "/results/rows?view=all&page=2", 2 * time.Second},
		{"filtered page", 2000 * time.Millisecond, "/results/rows?view=warnings&q=example&page=2", 2 * time.Second},
	} {
		t.Run(test.name, func(t *testing.T) {
			original := resultsDelay
			resultsDelay = test.delay
			t.Cleanup(func() { resultsDelay = original })
			synctest.Test(t, func(t *testing.T) {
				jobs := job.NewStore()
				owner := jobs.Session("", time.Now())
				links := make([]crawler.LinkResult, 201)
				for index := range links {
					links[index] = crawler.LinkResult{URL: "https://example.com", StatusCode: 404}
				}
				jobs.Create(job.Crawl{ID: "done", OwnerID: owner, Status: job.StatusCompleted, UpdatedAt: time.Now(),
					Result: &crawler.CrawlResult{Links: links}})
				handler := NewServer(jobs, &recordingEnqueuer{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
				response := httptest.NewRecorder()
				start := time.Now()
				handler.ServeHTTP(response, sessionRequest(owner, http.MethodGet, "/crawls/done"+test.path))
				if elapsed := time.Since(start); elapsed != test.want {
					t.Fatalf("request took %v, want %v", elapsed, test.want)
				}
				if response.Code != http.StatusOK || response.Body.Len() == 0 {
					t.Fatalf("status=%d, body length=%d", response.Code, response.Body.Len())
				}
			})
		})
	}
}

func TestResultsDelayStopsOnCancellation(t *testing.T) {
	original := resultsDelay
	resultsDelay = 2000 * time.Millisecond
	t.Cleanup(func() { resultsDelay = original })
	synctest.Test(t, func(t *testing.T) {
		jobs := job.NewStore()
		owner := jobs.Session("", time.Now())
		jobs.Create(job.Crawl{ID: "done", OwnerID: owner, Status: job.StatusCompleted, UpdatedAt: time.Now(),
			Result: &crawler.CrawlResult{}})
		handler := NewServer(jobs, &recordingEnqueuer{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		request := sessionRequest(owner, http.MethodGet, "/crawls/done/results/rows?view=all&page=2").WithContext(ctx)
		response := httptest.NewRecorder()
		done := make(chan struct{})
		start := time.Now()
		go func() {
			handler.ServeHTTP(response, request)
			close(done)
		}()
		synctest.Wait()
		time.Sleep(100 * time.Millisecond)
		cancel()
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("request is still waiting after cancellation")
		}
		if time.Since(start) != 100*time.Millisecond || response.Body.Len() != 0 {
			t.Fatalf("canceled request took %v and rendered %d bytes", time.Since(start), response.Body.Len())
		}
	})
}
