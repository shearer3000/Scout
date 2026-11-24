package web

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"scout/crawler"
	"scout/web/job"
)

type crawlFunc func(context.Context, string, string, string, bool, bool, func(crawler.Progress)) (crawler.CrawlResult, error)
type redirectCheckFunc func(context.Context, string, string, []crawler.RedirectInput, func(crawler.Progress)) (crawler.RedirectCheckResult, error)

type crawlRequest struct {
	id        string
	clientIP  string
	url       string
	media     bool
	single    bool
	kind      job.Kind
	redirects []crawler.RedirectInput
}

type Runner struct {
	mu             sync.Mutex
	cancels        map[string]context.CancelFunc
	jobs           *job.Store
	queue          chan crawlRequest
	timeout        time.Duration
	crawl          crawlFunc
	checkRedirects redirectCheckFunc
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

func (runner *Runner) Enqueue(id string, rawURL string, media bool, single bool, clientIP string) bool {
	select {
	case runner.queue <- crawlRequest{id: id, clientIP: clientIP, url: rawURL, media: media, single: single}:
		return true
	default:
		return false
	}
}

func (runner *Runner) EnqueueRedirectCheck(id string, inputs []crawler.RedirectInput, clientIP string) bool {
	request := crawlRequest{id: id, clientIP: clientIP, kind: job.KindRedirectCheck, redirects: append([]crawler.RedirectInput(nil), inputs...)}
	select {
	case runner.queue <- request:
		return true
	default:
		return false
	}
}

func (runner *Runner) Cancel(id string) {
	runner.mu.Lock()
	defer runner.mu.Unlock()

	runner.jobs.Update(id, func(crawl *job.Crawl) {
		if crawl.Status != job.StatusQueued && crawl.Status != job.StatusRunning {
			return
		}
		crawl.Status = job.StatusCancelled
		crawl.UpdatedAt = time.Now().UTC()
		if cancel := runner.cancels[id]; cancel != nil {
			cancel()
		}
	})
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
	runner.mu.Lock()
	now := time.Now().UTC()
	started := false
	runner.jobs.Update(request.id, func(crawl *job.Crawl) {
		if crawl.Status != job.StatusQueued {
			return
		}
		crawl.Status = job.StatusRunning
		crawl.UpdatedAt = now
		started = true
	})
	if !started {
		runner.mu.Unlock()
		return
	}

	ctx, cancel := context.WithTimeout(parent, runner.timeout)
	if runner.cancels == nil {
		runner.cancels = make(map[string]context.CancelFunc)
	}
	runner.cancels[request.id] = cancel
	runner.mu.Unlock()
	defer cancel()

	onProgress := func(progress crawler.Progress) {
		runner.jobs.Update(request.id, func(crawl *job.Crawl) {
			if crawl.Status != job.StatusRunning {
				return
			}
			crawl.Progress = progress
			crawl.UpdatedAt = time.Now().UTC()
		})
	}
	var result crawler.CrawlResult
	var redirectResult crawler.RedirectCheckResult
	var err error
	if request.kind == job.KindRedirectCheck {
		check := runner.checkRedirects
		if check == nil {
			check = runRedirectChecker
		}
		redirectResult, err = check(ctx, request.id, request.clientIP, request.redirects, onProgress)
	} else {
		result, err = runner.crawl(ctx, request.id, request.clientIP, request.url, request.media, request.single, onProgress)
	}

	runner.mu.Lock()
	defer runner.mu.Unlock()
	delete(runner.cancels, request.id)
	runner.jobs.Update(request.id, func(crawl *job.Crawl) {
		if crawl.Status != job.StatusRunning {
			return
		}
		crawl.UpdatedAt = time.Now().UTC()
		if err != nil {
			crawl.Status = job.StatusFailed
			crawl.Error = err.Error()
			return
		}

		crawl.Status = job.StatusCompleted
		if request.kind == job.KindRedirectCheck {
			crawl.RedirectResult = &redirectResult
		} else {
			crawl.Result = &result
		}
	})
}

func openRunnerLog(clientIP string) (*slog.Logger, func() error, error) {
	file, err := crawler.OpenCrawlLog(time.Now())
	if err != nil {
		return nil, nil, err
	}
	logger := slog.New(slog.NewTextHandler(file, nil))
	if clientIP != "" {
		logger = logger.With("client_ip", clientIP)
	}
	return logger, file.Close, nil
}

func runRedirectChecker(ctx context.Context, id string, clientIP string, inputs []crawler.RedirectInput, onProgress func(crawler.Progress)) (result crawler.RedirectCheckResult, err error) {
	logger, closeLog, err := openRunnerLog(clientIP)
	if err != nil {
		return crawler.RedirectCheckResult{}, err
	}
	defer func() {
		err = errors.Join(err, closeLog())
	}()
	return crawler.RedirectChecker{
		CheckID:    id,
		Logger:     logger,
		OnProgress: onProgress,
	}.Check(ctx, inputs)
}

func runCrawler(ctx context.Context, crawlID string, clientIP string, rawURL string, media bool, single bool, onProgress func(crawler.Progress)) (result crawler.CrawlResult, err error) {
	logger, closeLog, err := openRunnerLog(clientIP)
	if err != nil {
		return crawler.CrawlResult{}, err
	}
	defer func() {
		err = errors.Join(err, closeLog())
	}()
	return crawler.Crawler{
		CrawlID:    crawlID,
		Logger:     logger,
		Media:      media,
		Single:     single,
		OnProgress: onProgress,
	}.Crawl(ctx, rawURL)
}
