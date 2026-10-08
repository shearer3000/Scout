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

func TestRunnerSkipsRemovedQueuedCrawl(t *testing.T) {
	jobs := job.NewStore()
	jobs.Create(job.Crawl{ID: "removed", Status: job.StatusQueued})
	jobs.Clear()
	runner := &Runner{jobs: jobs, crawl: func(context.Context, string, bool, bool, func(crawler.Progress)) (crawler.CrawlResult, error) {
		t.Fatal("runner invoked crawler for a removed job")
		return crawler.CrawlResult{}, nil
	}}
	runner.run(context.Background(), crawlRequest{id: "removed"})
}

func TestRunnerDoesNotRestoreRemovedRunningCrawl(t *testing.T) {
	jobs := job.NewStore()
	jobs.Create(job.Crawl{ID: "removed", Status: job.StatusQueued})
	runner := &Runner{jobs: jobs, timeout: time.Minute, crawl: func(_ context.Context, _ string, _ bool, _ bool, progress func(crawler.Progress)) (crawler.CrawlResult, error) {
		jobs.Clear()
		progress(crawler.Progress{Checked: 1})
		return crawler.CrawlResult{}, nil
	}}
	runner.run(context.Background(), crawlRequest{id: "removed"})
	if len(jobs.List()) != 0 {
		t.Fatal("late runner update restored a removed crawl")
	}
}
