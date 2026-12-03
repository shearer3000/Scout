package crawler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
)

type StatusResult struct {
	RedirectInput
	Status   int
	Location string
	Error    string
}

func (result StatusResult) Passed() bool {
	return result.Error == "" && result.Status >= 200 && result.Status < 300
}

type StatusCheckResult struct {
	Rows     []StatusResult
	Duration time.Duration
}

// StatusChecker records the first response of each URL without following
// redirects. Unlike RedirectChecker, it has no entry limit.
type StatusChecker struct {
	Client     *http.Client
	Logger     *slog.Logger
	CheckID    string
	OnProgress func(Progress)
}

func (checker StatusChecker) Check(ctx context.Context, inputs []RedirectInput) (result StatusCheckResult, checkErr error) {
	if len(inputs) == 0 {
		return result, errors.New("status checks require at least one entry")
	}
	start := time.Now()
	logger := checker.Logger
	if logger == nil {
		file, err := OpenCrawlLog(start)
		if err != nil {
			return result, err
		}
		defer func() { checkErr = errors.Join(checkErr, file.Close()) }()
		logger = slog.New(slog.NewTextHandler(file, nil))
	}
	id := checker.CheckID
	if id == "" {
		id = uuid.NewString()
	}
	logger = logger.With("check_id", id)
	logger.InfoContext(ctx, "status_check_started", "entries", len(inputs))
	checked, issues := 0, 0
	completed := false
	defer func() {
		result.Duration = time.Since(start)
		outcome, level := "failed", slog.LevelError
		if checkErr == nil && completed {
			outcome, level = "completed", slog.LevelInfo
		} else if errors.Is(checkErr, context.Canceled) {
			outcome, level = "cancelled", slog.LevelWarn
		} else if errors.Is(checkErr, context.DeadlineExceeded) {
			outcome, level = "timed_out", slog.LevelWarn
		}
		logger.Log(ctx, level, "status_check_finished", "outcome", outcome,
			"checked", checked, "issues", issues, "duration_ms", result.Duration.Milliseconds())
	}()

	client := *http.DefaultClient
	if checker.Client != nil {
		client = *checker.Client
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	result.Rows = make([]StatusResult, len(inputs))
	var mu sync.Mutex
	report := func() {
		if checker.OnProgress != nil {
			checker.OnProgress(Progress{Checked: checked, Queued: len(inputs) - checked, Found: len(inputs)})
		}
	}
	report()
	tasks := make(chan int)
	var workers sync.WaitGroup
	for range min(redirectConcurrency, len(inputs)) {
		workers.Go(func() {
			for index := range tasks {
				if ctx.Err() != nil {
					continue
				}
				row := checkStatusURL(ctx, &client, inputs[index])
				result.Rows[index] = row
				mu.Lock()
				checked++
				if !row.Passed() {
					issues++
					logger.WarnContext(ctx, "status_check_issue", "url", row.URL,
						"status", row.Status, "location", row.Location, "error", row.Error)
				}
				report()
				mu.Unlock()
			}
		})
	}
submit:
	for index := range inputs {
		select {
		case <-ctx.Done():
			break submit
		case tasks <- index:
		}
	}
	close(tasks)
	workers.Wait()
	completed = ctx.Err() == nil
	return result, ctx.Err()
}

func checkStatusURL(parent context.Context, client *http.Client, input RedirectInput) StatusResult {
	result := StatusResult{RedirectInput: input, Error: input.Error}
	if result.Error != "" {
		return result
	}
	ctx, cancel := context.WithTimeout(parent, redirectURLTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, input.URL, nil)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	request.Header.Set("User-Agent", DefaultUserAgent)
	response, err := client.Do(request)
	if err != nil {
		result.Error = "Request failed: " + err.Error()
		return result
	}
	response.Body.Close()
	result.Status = response.StatusCode
	if response.StatusCode >= 300 && response.StatusCode < 400 {
		if location, err := response.Location(); err == nil {
			result.Location = location.String()
		} else {
			result.Location = response.Header.Get("Location")
		}
	}
	return result
}
