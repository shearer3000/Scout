package web

import (
	"context"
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

	runner := newRunner(ctx, jobs, 1, time.Minute, func(_ context.Context, rawURL string, media bool, single bool, onProgress func(crawler.Progress)) (crawler.CrawlResult, error) {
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
