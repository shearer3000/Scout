package crawler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type loggingTransport func(*http.Request) (*http.Response, error)

func (transport loggingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

type lifecycleRecord struct {
	Time       string `json:"time"`
	Level      string `json:"level"`
	Message    string `json:"msg"`
	CrawlID    string `json:"crawl_id"`
	Domain     string `json:"domain"`
	DurationMS *int64 `json:"duration_ms"`
	Outcome    string `json:"outcome"`
	Checked    int    `json:"checked"`
	Warnings   int    `json:"warnings"`
}

func lifecycleRecords(t *testing.T, output string) []lifecycleRecord {
	t.Helper()
	var records []lifecycleRecord
	decoder := json.NewDecoder(strings.NewReader(output))
	for {
		var record lifecycleRecord
		err := decoder.Decode(&record)
		if errors.Is(err, io.EOF) {
			return records
		}
		if err != nil {
			t.Fatal(err)
		}
		records = append(records, record)
	}
}

func TestCrawlLifecycleLogs(t *testing.T) {
	fetchErr := errors.New("transport failed with secret details")
	for _, test := range []struct {
		name        string
		single      bool
		seedStatus  int
		childStatus int
		seedErr     error
		cancelled   bool
		wantErr     error
		level       string
		outcome     string
		checked     int
		warnings    int
	}{
		{name: "recursive", level: "INFO", outcome: "completed", checked: 3},
		{name: "single", single: true, level: "INFO", outcome: "completed", checked: 2},
		{name: "forbidden seed", seedStatus: 403, level: "INFO", outcome: "completed", checked: 1, warnings: 1},
		{name: "missing child", childStatus: 404, level: "INFO", outcome: "completed", checked: 2, warnings: 1},
		{name: "seed failure", seedErr: fetchErr, wantErr: fetchErr, level: "ERROR", outcome: "failed", checked: 1, warnings: 1},
		{name: "cancelled before fetch", cancelled: true, wantErr: context.Canceled, level: "WARN", outcome: "cancelled"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if test.cancelled {
				cancel()
			}
			requests := 0
			client := &http.Client{Transport: loggingTransport(func(request *http.Request) (*http.Response, error) {
				requests++
				status, body := http.StatusOK, ""
				switch request.URL.Path {
				case "/":
					if test.seedErr != nil {
						return nil, test.seedErr
					}
					body = `<a href="/child/">Child</a>`
					if test.seedStatus != 0 {
						status = test.seedStatus
					}
				case "/child/":
					body = `<a href="/deep/">Deep</a>`
					if test.childStatus != 0 {
						status = test.childStatus
					}
				}
				return &http.Response{
					StatusCode: status,
					Request:    request,
					Header:     http.Header{"Content-Type": {"text/html"}},
					Body:       io.NopCloser(strings.NewReader(body)),
				}, nil
			})}
			result, err := (Crawler{
				Client: client, Logger: slog.New(slog.NewJSONHandler(&output, nil)),
				CrawlID: "test-crawl", Single: test.single,
			}).Crawl(ctx, "https://alice:secret@example.com/?token=private#fragment")
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("error = %v, want %v", err, test.wantErr)
			}
			records := lifecycleRecords(t, output.String())
			if len(records) != 2 {
				t.Fatalf("records = %+v, want exactly two events", records)
			}
			start, finish := records[0], records[1]
			if start.Message != "crawl_started" || start.Level != "INFO" || start.DurationMS != nil {
				t.Fatalf("start = %+v", start)
			}
			if finish.Message != "crawl_finished" || finish.Level != test.level || finish.Outcome != test.outcome {
				t.Fatalf("finish = %+v", finish)
			}
			for _, record := range records {
				if record.CrawlID != "test-crawl" || record.Domain != "example.com" || record.Time == "" {
					t.Fatalf("common fields = %+v", record)
				}
			}
			if finish.DurationMS == nil || *finish.DurationMS < 0 {
				t.Fatalf("finish duration = %v, want nonnegative milliseconds", finish.DurationMS)
			}
			if err == nil && *finish.DurationMS != result.Duration.Milliseconds() {
				t.Fatalf("logged duration = %d, result duration = %v", *finish.DurationMS, result.Duration)
			}
			if finish.Checked != test.checked || requests != test.checked || finish.Warnings != test.warnings {
				t.Fatalf("finish = %+v, requests = %d; want checked=%d warnings=%d", finish, requests, test.checked, test.warnings)
			}
			for _, secret := range []string{"alice", "secret", "token", "private", "fragment"} {
				if strings.Contains(output.String(), secret) {
					t.Fatalf("logs contain sensitive input %q", secret)
				}
			}
		})
	}
}

func TestCrawlLifecycleInterruptedAfterSeed(t *testing.T) {
	for _, timeout := range []bool{false, true} {
		name := "cancelled"
		if timeout {
			name = "timed_out"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			wantErr := context.Canceled
			if timeout {
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), 50*time.Millisecond)
				wantErr = context.DeadlineExceeded
			}
			defer cancel()
			var output bytes.Buffer
			requests := 0
			client := &http.Client{Transport: loggingTransport(func(request *http.Request) (*http.Response, error) {
				requests++
				if requests == 1 {
					return &http.Response{
						StatusCode: http.StatusOK,
						Request:    request,
						Header:     http.Header{"Content-Type": {"text/html"}},
						Body:       io.NopCloser(strings.NewReader(`<a href="/child/">Child</a><a href="/other/">Other</a>`)),
					}, nil
				}
				if !timeout {
					cancel()
				}
				<-request.Context().Done()
				return nil, request.Context().Err()
			})}
			_, err := (Crawler{Client: client, Logger: slog.New(slog.NewJSONHandler(&output, nil))}).Crawl(ctx, "https://example.com")
			if !errors.Is(err, wantErr) {
				t.Fatalf("error = %v, want %v", err, wantErr)
			}
			records := lifecycleRecords(t, output.String())
			if len(records) != 2 || records[1].Outcome != name || records[1].Level != "WARN" || records[1].DurationMS == nil {
				t.Fatalf("records = %+v", records)
			}
			if requests != 2 {
				t.Fatalf("requests = %d, want 2; queued work must stop", requests)
			}
		})
	}
}

func TestCrawlLifecycleDoesNotReportPanicsAsCompleted(t *testing.T) {
	var output bytes.Buffer
	func() {
		defer func() {
			if got := recover(); got != "callback panic" {
				t.Errorf("panic = %v, want callback panic to propagate", got)
			}
		}()
		_, _ = (Crawler{
			Logger:     slog.New(slog.NewJSONHandler(&output, nil)),
			OnProgress: func(Progress) { panic("callback panic") },
		}).Crawl(context.Background(), "https://example.com")
	}()
	records := lifecycleRecords(t, output.String())
	if len(records) != 2 || records[1].Outcome != "failed" || records[1].Level != "ERROR" {
		t.Fatalf("records = %+v, want failed finish", records)
	}
}

func TestCrawlLifecycleDefaultsAndInvalidURL(t *testing.T) {
	t.Chdir(t.TempDir())
	var terminal bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&terminal, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Crawl(ctx, "https://example.com")
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join("logs", "scout-*.log"))
	if err != nil || len(files) != 1 {
		t.Fatalf("log files = %v, error = %v", files, err)
	}
	output, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "msg=crawl_started") || !strings.Contains(lines[1], "outcome=cancelled") {
		t.Fatalf("log output = %s", output)
	}
	var crawlID string
	for _, field := range strings.Fields(lines[0]) {
		if value, ok := strings.CutPrefix(field, "crawl_id="); ok {
			crawlID = value
		}
	}
	if uuid.Validate(crawlID) != nil || !strings.Contains(lines[1], "crawl_id="+crawlID) || terminal.Len() != 0 {
		t.Fatalf("log output = %s, terminal output = %s", output, terminal.String())
	}
	_, err = Crawl(context.Background(), "not a URL")
	if !errors.Is(err, errInvalidURL) {
		t.Fatalf("invalid URL error = %v", err)
	}
	after, err := os.ReadFile(files[0])
	if err != nil || !bytes.Equal(output, after) {
		t.Fatalf("invalid URL changed log output: error = %v, logs = %s", err, after)
	}
}
