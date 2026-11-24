package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"scout/crawler"
	"scout/web/job"
)

func TestRunnerFailsWhenCrawlLogCannotBeOpened(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("logs", []byte("not a directory"), 0640); err != nil {
		t.Fatal(err)
	}
	jobs := job.NewStore()
	jobs.Create(job.Crawl{ID: "blocked-log", Status: job.StatusQueued})
	runner := &Runner{jobs: jobs, timeout: time.Second, crawl: runCrawler}
	runner.run(context.Background(), crawlRequest{id: "blocked-log", url: "http://127.0.0.1:1/"})
	crawl, exists := jobs.Get("blocked-log")
	if !exists || crawl.Status != job.StatusFailed || crawl.Result != nil ||
		!strings.Contains(crawl.Error, "create crawl log directory") {
		t.Fatalf("crawl = %+v, want explicit logging failure", crawl)
	}
}

func TestRunnerCompletesCrawlWithSettingsAndProgress(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	jobs := job.NewStore()
	now := time.Now().UTC()
	jobs.Create(job.Crawl{ID: "crawl-id", URL: "https://example.com/", Media: true, Single: true, Status: job.StatusQueued, CreatedAt: now, UpdatedAt: now})
	finished := make(chan struct{})

	runner := newRunner(ctx, jobs, 1, time.Minute, func(_ context.Context, crawlID string, clientIP string, rawURL string, media bool, single bool, onProgress func(crawler.Progress)) (crawler.CrawlResult, error) {
		if crawlID != "crawl-id" {
			t.Errorf("crawl ID = %q, want crawl-id", crawlID)
		}
		if clientIP != "203.0.113.5" {
			t.Errorf("client IP = %q, want 203.0.113.5", clientIP)
		}
		if rawURL != "https://example.com/" || !media || !single {
			t.Errorf("crawl arguments = (%q, %t, %t), want URL, media and single", rawURL, media, single)
		}
		onProgress(crawler.Progress{Checked: 2, Queued: 1, Found: 3})
		close(finished)
		return crawler.CrawlResult{PageURL: rawURL, Links: []crawler.LinkResult{{URL: rawURL, StatusCode: 200}}}, nil
	})

	if !runner.Enqueue("crawl-id", "https://example.com/", true, true, "203.0.113.5") {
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
	runner := &Runner{jobs: jobs, crawl: func(context.Context, string, string, string, bool, bool, func(crawler.Progress)) (crawler.CrawlResult, error) {
		t.Fatal("runner invoked crawler for a removed job")
		return crawler.CrawlResult{}, nil
	}}
	runner.run(context.Background(), crawlRequest{id: "removed"})
}

func TestRunnerCancel(t *testing.T) {
	for _, running := range []bool{false, true} {
		name := "queued"
		if running {
			name = "running"
		}
		t.Run(name, func(t *testing.T) {
			jobs := job.NewStore()
			jobs.Create(job.Crawl{ID: "cancel-me", Status: job.StatusQueued})
			started, finished := make(chan struct{}), make(chan struct{})
			runner := &Runner{jobs: jobs, timeout: time.Minute}
			runner.crawl = func(ctx context.Context, _, _, _ string, _, _ bool, progress func(crawler.Progress)) (crawler.CrawlResult, error) {
				if !running {
					t.Error("cancelled queued crawl was started")
					return crawler.CrawlResult{}, nil
				}
				progress(crawler.Progress{Checked: 2, Queued: 3})
				close(started)
				<-ctx.Done()
				progress(crawler.Progress{Checked: 99})
				return crawler.CrawlResult{PageURL: "https://example.com/"}, nil
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if running {
				go func() {
					runner.run(ctx, crawlRequest{id: "cancel-me"})
					close(finished)
				}()
				select {
				case <-started:
				case <-time.After(time.Second):
					t.Fatal("crawl did not start")
				}
			}
			runner.Cancel("cancel-me")
			runner.Cancel("cancel-me")
			if running {
				select {
				case <-finished:
				case <-time.After(time.Second):
					t.Fatal("cancel did not interrupt the crawl")
				}
			} else {
				runner.run(ctx, crawlRequest{id: "cancel-me"})
			}
			crawl, _ := jobs.Get("cancel-me")
			wantChecked := 0
			if running {
				wantChecked = 2
			}
			if crawl.Status != job.StatusCancelled || crawl.Result != nil || crawl.Error != "" || crawl.Progress.Checked != wantChecked {
				t.Fatalf("cancelled crawl = %+v", crawl)
			}
			if len(runner.cancels) != 0 {
				t.Fatal("finished crawl retained its cancel function")
			}
		})
	}
}

func TestRunnerDoesNotRestoreRemovedRunningCrawl(t *testing.T) {
	jobs := job.NewStore()
	jobs.Create(job.Crawl{ID: "removed", Status: job.StatusQueued})
	runner := &Runner{jobs: jobs, timeout: time.Minute, crawl: func(_ context.Context, _, _, _ string, _ bool, _ bool, progress func(crawler.Progress)) (crawler.CrawlResult, error) {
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
			t.Chdir(t.TempDir())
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
			jobs := job.NewStore()
			jobs.Create(job.Crawl{ID: "web-job-id", URL: server.URL, Status: job.StatusQueued})
			duration := time.Minute
			if timeout {
				duration = 100 * time.Millisecond
			}
			runner := &Runner{jobs: jobs, timeout: duration, crawl: runCrawler}
			runner.run(context.Background(), crawlRequest{id: "web-job-id", clientIP: "203.0.113.5", url: server.URL})
			crawl, exists := jobs.Get("web-job-id")
			wantStatus := job.StatusCompleted
			if timeout {
				wantStatus = job.StatusFailed
			}
			if !exists || crawl.Status != wantStatus {
				t.Fatalf("crawl = %+v, want status %s", crawl, wantStatus)
			}
			files, err := filepath.Glob(filepath.Join("logs", "scout-*.log"))
			if err != nil || len(files) != 1 {
				t.Fatalf("log files = %v, error = %v", files, err)
			}
			data, err := os.ReadFile(files[0])
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(lines) != 2 {
				t.Fatalf("logs = %s, want two events", data)
			}
			for index, event := range []string{"crawl_started", "crawl_finished"} {
				if !strings.Contains(lines[index], "crawl_id=web-job-id") ||
					!strings.Contains(lines[index], "client_ip=203.0.113.5") ||
					!strings.Contains(lines[index], "msg="+event) {
					t.Fatalf("log record = %q", lines[index])
				}
			}
			if !strings.Contains(lines[1], "outcome="+name) {
				t.Fatalf("finish record = %q, want outcome=%s", lines[1], name)
			}
		})
	}
}

func TestRunnerRedirectLogsIncludeClientIP(t *testing.T) {
	t.Chdir(t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/old" {
			http.Redirect(writer, request, "/new", http.StatusFound)
			return
		}
		writer.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	jobs := job.NewStore()
	inputs := []crawler.RedirectInput{{URL: server.URL + "/old"}}
	jobs.Create(job.Crawl{ID: "redirect-job-id", Kind: job.KindRedirectCheck, RedirectInputs: inputs, Status: job.StatusQueued})
	runner := &Runner{jobs: jobs, timeout: time.Minute}
	runner.run(context.Background(), crawlRequest{
		id:        "redirect-job-id",
		clientIP:  "203.0.113.7",
		kind:      job.KindRedirectCheck,
		redirects: inputs,
	})

	crawl, exists := jobs.Get("redirect-job-id")
	if !exists || crawl.Status != job.StatusCompleted {
		t.Fatalf("crawl = %+v, want completed", crawl)
	}
	files, err := filepath.Glob(filepath.Join("logs", "scout-*.log"))
	if err != nil || len(files) != 1 {
		t.Fatalf("log files = %v, error = %v", files, err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 3 {
		t.Fatalf("logs = %s, want three events", data)
	}
	for index, event := range []string{"redirect_check_started", "redirect_check_issue", "redirect_check_finished"} {
		if !strings.Contains(lines[index], "check_id=redirect-job-id") ||
			!strings.Contains(lines[index], "client_ip=203.0.113.7") ||
			!strings.Contains(lines[index], "msg="+event) {
			t.Fatalf("log record = %q", lines[index])
		}
	}
}
