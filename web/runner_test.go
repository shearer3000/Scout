package web

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"scout/crawler"
	"scout/web/job"
)

func TestRunnerCompletesCrawlWithSettingsAndProgress(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	jobs := job.NewStore()
	now := time.Now().UTC()
	jobs.Create(job.Crawl{ID: "crawl-id", URL: "https://example.com/", Media: true, Single: true, Status: job.StatusQueued, CreatedAt: now, UpdatedAt: now})
	finished := make(chan struct{})

	runner := newRunner(ctx, jobs, 1, time.Minute, func(_ context.Context, crawlID string, rawURL string, media bool, single bool, onProgress func(crawler.Progress)) (crawler.CrawlResult, error) {
		if crawlID != "crawl-id" {
			t.Errorf("crawl ID = %q, want crawl-id", crawlID)
		}
		if rawURL != "https://example.com/" || !media || !single {
			t.Errorf("crawl arguments = (%q, %t, %t), want URL, media and single", rawURL, media, single)
		}
		onProgress(crawler.Progress{Checked: 2, Queued: 1, Found: 3})
		close(finished)
		return crawler.CrawlResult{PageURL: rawURL, Links: []crawler.LinkResult{{URL: rawURL, StatusCode: 200}}}, nil
	})

	if !runner.Enqueue("crawl-id", "https://example.com/", true, true) {
		t.Fatal("Enqueue() = false, want true")
	}
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("runner did not invoke crawler")
	}

	deadline := time.Now().Add(time.Second)
	for {
		stored, _ := jobs.Get("crawl-id")
		if stored.Status == job.StatusCompleted {
			if stored.Progress.Checked != 2 || stored.Result == nil || len(stored.Result.Links) != 1 {
				t.Fatalf("completed crawl = %+v", stored)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("crawl status = %q, want completed", stored.Status)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestRunnerSkipsRemovedQueuedCrawl(t *testing.T) {
	jobs := job.NewStore()
	jobs.Create(job.Crawl{ID: "removed", Status: job.StatusQueued})
	jobs.Clear()
	runner := &Runner{jobs: jobs, crawl: func(context.Context, string, string, bool, bool, func(crawler.Progress)) (crawler.CrawlResult, error) {
		t.Fatal("runner invoked crawler for a removed job")
		return crawler.CrawlResult{}, nil
	}}
	runner.run(context.Background(), crawlRequest{id: "removed"})
}

func TestRunnerDoesNotRestoreRemovedRunningCrawl(t *testing.T) {
	jobs := job.NewStore()
	jobs.Create(job.Crawl{ID: "removed", Status: job.StatusQueued})
	runner := &Runner{jobs: jobs, timeout: time.Minute, crawl: func(_ context.Context, _, _ string, _ bool, _ bool, progress func(crawler.Progress)) (crawler.CrawlResult, error) {
		jobs.Clear()
		progress(crawler.Progress{Checked: 1})
		return crawler.CrawlResult{}, nil
	}}
	runner.run(context.Background(), crawlRequest{id: "removed"})
	if len(jobs.List()) != 0 {
		t.Fatal("late runner update restored a removed crawl")
	}
}

func TestRunnerLifecycleLogsUseJobID(t *testing.T) {
	for _, timeout := range []bool{false, true} {
		name := "completed"
		if timeout {
			name = "timed_out"
		}
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.URL.Path == "/child/" && timeout {
					<-request.Context().Done()
					return
				}
				writer.Header().Set("Content-Type", "text/html")
				if request.URL.Path == "/" {
					writer.Write([]byte(`<a href="/child/">Child</a>`))
				}
			}))
			defer server.Close()
			var output bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&output, nil)))
			defer slog.SetDefault(previous)
			jobs := job.NewStore()
			jobs.Create(job.Crawl{ID: "web-job-id", URL: server.URL, Status: job.StatusQueued})
			duration := time.Minute
			if timeout {
				duration = 100 * time.Millisecond
			}
			runner := &Runner{jobs: jobs, timeout: duration, crawl: runCrawler}
			runner.run(context.Background(), crawlRequest{id: "web-job-id", url: server.URL})
			crawl, exists := jobs.Get("web-job-id")
			wantStatus := job.StatusCompleted
			if timeout {
				wantStatus = job.StatusFailed
			}
			if !exists || crawl.Status != wantStatus {
				t.Fatalf("crawl = %+v, want status %s", crawl, wantStatus)
			}
			decoder := json.NewDecoder(&output)
			for _, event := range []string{"crawl_started", "crawl_finished"} {
				var record struct {
					ID      string `json:"crawl_id"`
					Message string `json:"msg"`
					Outcome string `json:"outcome"`
				}
				if err := decoder.Decode(&record); err != nil {
					t.Fatal(err)
				}
				if record.ID != "web-job-id" || record.Message != event {
					t.Fatalf("log record = %+v", record)
				}
				if event == "crawl_finished" && record.Outcome != name {
					t.Fatalf("outcome = %q, want %q", record.Outcome, name)
				}
			}
			if decoder.More() {
				t.Fatal("unexpected additional lifecycle events")
			}
		})
	}
}
