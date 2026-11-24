package web

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"scout/crawler"
	"scout/web/job"
)

func TestRedirectCheckWorkflow(t *testing.T) {
	t.Chdir(t.TempDir())
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/old":
			http.Redirect(w, r, "/landing", 301)
		case "/temporary":
			http.Redirect(w, r, "/landing", 302)
		default:
			w.WriteHeader(200)
		}
	}))
	defer target.Close()
	jobs := job.NewStore()
	owner := jobs.Session("", time.Now())
	runner := &Runner{jobs: jobs, queue: make(chan crawlRequest, 100), timeout: time.Minute}
	handler := NewServer(jobs, runner, slog.New(slog.NewTextHandler(io.Discard, nil)))
	raw := `"` + target.URL + `/old",sheeting/",` + "\n\"" + target.URL + "/temporary\",\n\"" + target.URL + "/old\","
	request := sessionRequest(owner, http.MethodPost, "/redirect-checks")
	request.Body = io.NopCloser(strings.NewReader(url.Values{"urls": {raw}}.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted || response.Header().Get("HX-Trigger") != "redirectCheckQueued" {
		t.Fatalf("submission: %d %s", response.Code, response.Body.String())
	}
	crawls := jobs.ListFor(owner)
	if len(crawls) != 1 || len(runner.queue) != 1 || crawls[0].Kind != job.KindRedirectCheck ||
		len(crawls[0].RedirectInputs) != 4 || crawls[0].URL != "" || crawls[0].Media || crawls[0].Single {
		t.Fatalf("expected one typed list job: %+v", crawls)
	}
	id := crawls[0].ID
	runner.run(context.Background(), <-runner.queue)
	check, _ := jobs.GetFor(owner, id)
	if check.Status != job.StatusCompleted || check.Result != nil || check.RedirectResult == nil ||
		len(check.RedirectResult.Rows) != 4 || !check.RedirectResult.Rows[0].Passed() ||
		check.RedirectResult.Rows[1].Error == "" || check.RedirectResult.Rows[2].Passed() || !check.RedirectResult.Rows[3].Passed() {
		t.Fatalf("unexpected report: %+v", check)
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, sessionRequest(owner, http.MethodGet, "/crawls/"+id+"/results"))
	if response.Code != 200 || !strings.Contains(response.Body.String(), "Redirect check results") ||
		!strings.Contains(response.Body.String(), "Issues only") {
		t.Fatalf("dedicated results missing: %d %s", response.Code, response.Body.String())
	}
	for _, test := range []struct {
		query string
		rows  int
	}{
		{"view=all", 4},
		{"view=warnings", 2},
		{"view=all&q=landing", 3},
		{"view=all&q=absent", 0},
	} {
		response = httptest.NewRecorder()
		handler.ServeHTTP(response, sessionRequest(owner, http.MethodGet, "/crawls/"+id+"/results/rows?"+test.query))
		body := response.Body.String()
		if response.Code != 200 || strings.Count(body, `class="redirect-result `) != test.rows || strings.Count(body, "<th ") != 4 {
			t.Fatalf("%s: %d %s", test.query, response.Code, body)
		}
	}
	other := jobs.Session("", time.Now())
	for _, path := range []string{"/crawls/" + id + "/results", "/crawls/" + id + "/results/rows?view=all", "/crawls/" + id} {
		response = httptest.NewRecorder()
		handler.ServeHTTP(response, sessionRequest(other, http.MethodGet, path))
		if response.Code != 404 {
			t.Fatalf("job leaked across sessions: %s %d", path, response.Code)
		}
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, sessionRequest(owner, http.MethodPost, "/crawls/"+id+"/replay"))
	replayed := jobs.ListFor(owner)[0]
	if response.Code != 202 || replayed.ID == id || replayed.Kind != job.KindRedirectCheck ||
		!reflect.DeepEqual(replayed.RedirectInputs, check.RedirectInputs) || len(runner.queue) != 1 {
		t.Fatalf("replay did not preserve the whole list: %d %+v", response.Code, replayed)
	}
}

func TestRedirectSubmissionValidationAndCapacity(t *testing.T) {
	for _, test := range []struct {
		name   string
		input  string
		full   bool
		capped bool
		status int
		jobs   int
	}{
		{"empty", "", false, false, 422, 0},
		{"all-invalid", "bad\nftp://example.com", false, false, 422, 0},
		{"too-many", strings.Repeat("https://example.com\n", 101), false, false, 422, 0},
		{"too-large", strings.Repeat("x", crawler.MaxRedirectInputBytes+1), false, false, 422, 0},
		{"queue-full", "https://example.com", true, false, 503, 1},
		{"session-full", "https://example.com", false, true, 429, job.MaxJobsPerSession},
	} {
		t.Run(test.name, func(t *testing.T) {
			jobs := job.NewStore()
			owner := jobs.Session("", time.Now())
			var queue enqueuer = &recordingEnqueuer{}
			if test.full {
				queue = fullEnqueuer{}
			}
			if test.capped {
				for index := range job.MaxJobsPerSession {
					jobs.Create(job.Crawl{ID: string(rune('a' + index)), OwnerID: owner, Status: job.StatusQueued})
				}
			}
			handler := NewServer(jobs, queue, slog.New(slog.NewTextHandler(io.Discard, nil)))
			request := sessionRequest(owner, http.MethodPost, "/redirect-checks")
			request.Body = io.NopCloser(strings.NewReader(url.Values{"urls": {test.input}}.Encode()))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status || len(jobs.ListFor(owner)) != test.jobs ||
				response.Header().Get("HX-Trigger") != "" {
				t.Fatalf("status=%d jobs=%d body=%s", response.Code, len(jobs.ListFor(owner)), response.Body.String())
			}
			if test.status == 422 && response.Header().Get("HX-Retarget") != "#redirect-form .form-errors" {
				t.Fatal("validation feedback not directed to redirect form")
			}
			if test.full && jobs.ListFor(owner)[0].Status != job.StatusFailed {
				t.Fatal("queue failure was not stored explicitly")
			}
		})
	}
}

func TestRedirectRunnerUsesSharedLifecycle(t *testing.T) {
	for _, mode := range []string{"complete", "queued-cancel", "running-cancel", "timeout", "removed"} {
		t.Run(mode, func(t *testing.T) {
			jobs := job.NewStore()
			inputs := []crawler.RedirectInput{{URL: "https://example.com/old"}}
			jobs.Create(job.Crawl{ID: "check", Kind: job.KindRedirectCheck, RedirectInputs: inputs, Status: job.StatusQueued})
			runner := &Runner{jobs: jobs, timeout: time.Second, queue: make(chan crawlRequest, 1)}
			called := false
			runner.crawl = func(context.Context, string, string, string, bool, bool, func(crawler.Progress)) (crawler.CrawlResult, error) {
				t.Fatal("redirect job entered crawl traversal")
				return crawler.CrawlResult{}, nil
			}
			runner.checkRedirects = func(ctx context.Context, id string, clientIP string, entries []crawler.RedirectInput, progress func(crawler.Progress)) (crawler.RedirectCheckResult, error) {
				called = true
				if id != "check" || clientIP != "203.0.113.10" || entries[0].URL != inputs[0].URL {
					t.Fatal("checker received incorrect inputs")
				}
				progress(crawler.Progress{Checked: 1, Found: 1})
				if mode == "running-cancel" {
					runner.Cancel(id)
				}
				if mode == "running-cancel" || mode == "timeout" {
					<-ctx.Done()
					return crawler.RedirectCheckResult{}, ctx.Err()
				}
				return crawler.RedirectCheckResult{Rows: []crawler.RedirectResult{{RedirectInput: inputs[0], InitialStatus: 301, FinalURL: "https://example.com/new", FinalStatus: 200}}}, nil
			}
			if !runner.EnqueueRedirectCheck("check", inputs, "203.0.113.10") || runner.EnqueueRedirectCheck("overflow", inputs, "203.0.113.10") {
				t.Fatal("queue capacity not respected")
			}
			inputsCopy := append([]crawler.RedirectInput(nil), inputs...)
			inputs[0].URL = "https://changed.example"
			request := <-runner.queue
			if request.redirects[0].URL != inputsCopy[0].URL {
				t.Fatal("queued inputs share caller memory")
			}
			inputs = inputsCopy
			if mode == "queued-cancel" {
				runner.Cancel("check")
			}
			if mode == "removed" {
				jobs.Clear()
			}
			if mode == "timeout" {
				runner.timeout = time.Millisecond
			}
			runner.run(context.Background(), request)
			check, exists := jobs.Get("check")
			if mode == "removed" {
				if exists || called {
					t.Fatal("removed job was run or recreated")
				}
				return
			}
			if mode == "complete" && (!called || check.Status != job.StatusCompleted || check.RedirectResult == nil || check.Result != nil || check.Progress.Checked != 1) {
				t.Fatalf("job did not complete as redirect check: %+v", check)
			}
			if strings.Contains(mode, "cancel") && (check.Status != job.StatusCancelled || check.RedirectResult != nil) {
				t.Fatalf("cancellation overwritten: %+v", check)
			}
			if mode == "queued-cancel" && called {
				t.Fatal("cancelled queued check was executed")
			}
			if mode == "timeout" && (check.Status != job.StatusFailed || check.Error == "" || check.RedirectResult != nil) {
				t.Fatalf("timeout was not explicit: %+v", check)
			}
		})
	}
}
