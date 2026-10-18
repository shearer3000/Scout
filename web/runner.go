package web

import (
	"context"
	"time"

	"scout/crawler"
	"scout/web/job"
)

type crawlFunc func(context.Context, string, string, bool, bool, func(crawler.Progress)) (crawler.CrawlResult, error)

type crawlRequest struct {
	id     string
	url    string
	media  bool
	single bool
}

type Runner struct {
	jobs    *job.Store
	queue   chan crawlRequest
	timeout time.Duration
	crawl   crawlFunc
}

func NewRunner(ctx context.Context, jobs *job.Store, workers int, timeout time.Duration) *Runner {
	return newRunner(ctx, jobs, workers, timeout, runCrawler)
}

func newRunner(ctx context.Context, jobs *job.Store, workers int, timeout time.Duration, crawl crawlFunc) *Runner {
	if workers < 1 {
		workers = 1
	}

	runner := &Runner{
		jobs:    jobs,
		queue:   make(chan crawlRequest, 100),
		timeout: timeout,
		crawl:   crawl,
	}
	for range workers {
		go runner.work(ctx)
	}
	return runner
}

func (runner *Runner) Enqueue(id string, rawURL string, media bool, single bool) bool {
	select {
	case runner.queue <- crawlRequest{id: id, url: rawURL, media: media, single: single}:
		return true
	default:
		return false
	}
}

func (runner *Runner) work(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case request := <-runner.queue:
			runner.run(ctx, request)
		}
	}
}

func (runner *Runner) run(parent context.Context, request crawlRequest) {
	now := time.Now().UTC()
	if !runner.jobs.Update(request.id, func(crawl *job.Crawl) {
		crawl.Status = job.StatusRunning
		crawl.UpdatedAt = now
	}) {
		return
	}

	ctx, cancel := context.WithTimeout(parent, runner.timeout)
	defer cancel()

	result, err := runner.crawl(ctx, request.id, request.url, request.media, request.single, func(progress crawler.Progress) {
		runner.jobs.Update(request.id, func(crawl *job.Crawl) {
			crawl.Progress = progress
			crawl.UpdatedAt = time.Now().UTC()
		})
	})

	runner.jobs.Update(request.id, func(crawl *job.Crawl) {
		crawl.UpdatedAt = time.Now().UTC()
		if err != nil {
			crawl.Status = job.StatusFailed
			crawl.Error = err.Error()
			return
		}

		crawl.Status = job.StatusCompleted
		crawl.Result = &result
	})
}

func runCrawler(ctx context.Context, crawlID string, rawURL string, media bool, single bool, onProgress func(crawler.Progress)) (crawler.CrawlResult, error) {
	return crawler.Crawler{
		CrawlID:    crawlID,
		Media:      media,
		Single:     single,
		OnProgress: onProgress,
	}.Crawl(ctx, rawURL)
}
