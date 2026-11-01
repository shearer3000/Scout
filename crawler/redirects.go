package crawler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	redirectConcurrency = 4
	redirectURLTimeout  = 30 * time.Second
	maxRedirectHops     = 10
)

type RedirectResult struct {
	RedirectInput
	InitialStatus int
	FinalURL      string
	FinalStatus   int
	Error         string
}

func (result RedirectResult) Passed() bool {
	return result.Error == "" && result.InitialStatus == http.StatusMovedPermanently && result.FinalStatus == http.StatusOK
}

type RedirectCheckResult struct {
	Rows     []RedirectResult
	Duration time.Duration
}

type RedirectChecker struct {
	Client     *http.Client
	Logger     *slog.Logger
	CheckID    string
	OnProgress func(Progress)
}

func (checker RedirectChecker) Check(ctx context.Context, inputs []RedirectInput) (result RedirectCheckResult, checkErr error) {
	if len(inputs) == 0 || len(inputs) > MaxRedirectEntries {
		return result, fmt.Errorf("redirect checks require between 1 and %d entries", MaxRedirectEntries)
	}
	start := time.Now()
	logger := checker.Logger
	if logger == nil {
		file, err := openCrawlLog(start)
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
	logger.InfoContext(ctx, "redirect_check_started", "entries", len(inputs))
	checked, issues := 0, 0
	completed := false
	defer func() {
		result.Duration = time.Since(start)
		outcome, level := "failed", slog.LevelError
		if checkErr == nil && completed {
			outcome, level = "completed", slog.LevelInfo
		} else if checkErr != nil {
			if errors.Is(checkErr, context.Canceled) {
				outcome, level = "cancelled", slog.LevelWarn
			} else if errors.Is(checkErr, context.DeadlineExceeded) {
				outcome, level = "timed_out", slog.LevelWarn
			}
		}
		logger.Log(ctx, level, "redirect_check_finished", "outcome", outcome,
			"checked", checked, "issues", issues, "duration_ms", result.Duration.Milliseconds())
	}()

	client := *http.DefaultClient
	if checker.Client != nil {
		client = *checker.Client
	}
	// Observe every response without changing the caller's redirect policy.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	result.Rows = make([]RedirectResult, len(inputs))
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
				row := checkRedirectURL(ctx, &client, inputs[index])
				result.Rows[index] = row
				mu.Lock()
				checked++
				if !row.Passed() {
					issues++
					logger.WarnContext(ctx, "redirect_check_issue", "url", row.URL,
						"initial_status", row.InitialStatus, "final_status", row.FinalStatus, "error", row.Error)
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

type initialResponseTransport struct {
	base   http.RoundTripper
	status *int
}

func (transport initialResponseTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := transport.base.RoundTrip(request)
	if response != nil && *transport.status == 0 {
		*transport.status = response.StatusCode
	}
	return response, err
}

func checkRedirectURL(parent context.Context, client *http.Client, input RedirectInput) RedirectResult {
	result := RedirectResult{RedirectInput: input, Error: input.Error}
	if result.Error == "" {
		if err := validateRedirectURL(input.URL); err != nil {
			result.Error = err.Error()
		}
	}
	if result.Error != "" {
		return result
	}
	ctx, cancel := context.WithTimeout(parent, redirectURLTimeout)
	defer cancel()
	requestClient := *client
	transport := requestClient.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	// Client.Do can reject a malformed Location before returning its response.
	requestClient.Transport = initialResponseTransport{base: transport, status: &result.InitialStatus}
	current := input.URL
	seen := make(map[string]bool)
	for hops := 0; ; hops++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, current, nil)
		if err != nil {
			result.Error = err.Error()
			return result
		}
		key := *request.URL
		key.Fragment, key.RawFragment = "", ""
		if seen[key.String()] {
			result.Error = "Redirect loop detected."
			return result
		}
		seen[key.String()] = true
		request.Header.Set("User-Agent", DefaultUserAgent)
		response, err := requestClient.Do(request)
		if err != nil {
			result.Error = "Request failed: " + err.Error()
			return result
		}
		response.Body.Close()
		if hops == 0 {
			result.InitialStatus = response.StatusCode
		}
		switch response.StatusCode {
		case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		default:
			result.FinalURL = response.Request.URL.String()
			result.FinalStatus = response.StatusCode
			return result
		}
		if hops >= maxRedirectHops {
			result.Error = fmt.Sprintf("Exceeded %d redirect hops.", maxRedirectHops)
			return result
		}
		if response.Header.Get("Location") == "" {
			result.Error = "Redirect has no Location header."
			return result
		}
		next, err := response.Location()
		if err != nil {
			result.Error = "Invalid redirect Location: " + err.Error()
			return result
		}
		if err := validateRedirectURL(next.String()); err != nil {
			result.Error = "Invalid redirect target: " + err.Error()
			return result
		}
		current = next.String()
	}
}

func RedirectInitialStatus(result RedirectResult) string {
	if result.RedirectInput.Error != "" {
		return "Not checked"
	}
	if result.InitialStatus == 0 {
		return "Unknown"
	}
	if result.InitialStatus == http.StatusMovedPermanently {
		return "Yes"
	}
	return fmt.Sprintf("No (%d)", result.InitialStatus)
}

func RedirectFinalStatus(result RedirectResult) string {
	if result.Error != "" {
		return result.Error
	}
	if result.FinalStatus == 0 {
		return "No final response"
	}
	return fmt.Sprint(result.FinalStatus)
}

func RedirectURLMatches(raw, query string) bool {
	return strings.Contains(strings.ToLower(raw), query) || strings.Contains(strings.ToLower(DisplayURL(raw)), query)
}
