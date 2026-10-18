package crawler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCrawlLogDateAndAppend(t *testing.T) {
	t.Chdir(t.TempDir())
	beforeMidnight := time.Date(2026, time.October, 19, 23, 59, 59, 0, time.Local)
	for _, text := range []string{"first\n", "second\n"} {
		file, err := openCrawlLog(beforeMidnight)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
	file, err := openCrawlLog(beforeMidnight.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("new day\n")); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"scout-2026-10-19.log": "first\nsecond\n",
		"scout-2026-10-20.log": "new day\n",
	} {
		data, err := os.ReadFile(filepath.Join("logs", name))
		if err != nil || string(data) != want {
			t.Fatalf("%s = %q, error = %v; want %q", name, data, err, want)
		}
	}
}

func TestCrawlLogFilesystemFailures(t *testing.T) {
	for _, blockFile := range []bool{false, true} {
		name := "directory"
		if blockFile {
			name = "file"
		}
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if blockFile {
				// Block both dates so this test also works across midnight.
				for _, now := range []time.Time{time.Now(), time.Now().Add(24 * time.Hour)} {
					if err := os.MkdirAll(filepath.Join("logs", "scout-"+now.Format("2006-01-02")+".log"), 0750); err != nil {
						t.Fatal(err)
					}
				}
			} else if err := os.WriteFile("logs", []byte("not a directory"), 0640); err != nil {
				t.Fatal(err)
			}
			client := &http.Client{Transport: loggingTransport(func(*http.Request) (*http.Response, error) {
				t.Error("crawl must not fetch when its log cannot be opened")
				return nil, errors.New("unexpected request")
			})}
			_, err := (Crawler{Client: client}).Crawl(context.Background(), "https://example.com")
			if err == nil || !strings.Contains(err.Error(), "crawl log") {
				t.Fatalf("error = %v, want explicit crawl log error", err)
			}
		})
	}
}

func TestCrawlLogRetainsWriteAndCloseErrors(t *testing.T) {
	t.Chdir(t.TempDir())
	file, err := openCrawlLog(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := file.file.Close(); err != nil {
		t.Fatal(err)
	}
	slog.New(slog.NewTextHandler(file, nil)).Info("crawl_started")
	err = file.Close()
	if !errors.Is(err, os.ErrClosed) || !strings.Contains(err.Error(), "write crawl log") ||
		!strings.Contains(err.Error(), "close crawl log") {
		t.Fatalf("error = %v, want retained write and close errors", err)
	}
}

func TestConcurrentCrawlsAppendCompleteRecords(t *testing.T) {
	t.Chdir(t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	const count = 12
	var workers sync.WaitGroup
	for index := range count {
		workers.Go(func() {
			_, err := (Crawler{CrawlID: fmt.Sprintf("crawl-%d", index)}).Crawl(ctx, "https://example.com")
			if !errors.Is(err, context.Canceled) {
				t.Errorf("crawl error = %v, want cancellation", err)
			}
		})
	}
	workers.Wait()
	files, err := filepath.Glob(filepath.Join("logs", "scout-*.log"))
	if err != nil {
		t.Fatal(err)
	}
	starts, finishes := make(map[string]int), make(map[string]int)
	for _, filename := range files {
		data, err := os.ReadFile(filename)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			var id string
			for _, field := range strings.Fields(line) {
				if value, ok := strings.CutPrefix(field, "crawl_id="); ok {
					id = value
				}
			}
			if id == "" || !strings.Contains(line, "domain=example.com") {
				t.Fatalf("incomplete record: %q", line)
			}
			switch {
			case strings.Contains(line, "msg=crawl_started"):
				starts[id]++
			case strings.Contains(line, "msg=crawl_finished") && strings.Contains(line, "outcome=cancelled"):
				finishes[id]++
			default:
				t.Fatalf("unexpected record: %q", line)
			}
		}
	}
	for index := range count {
		id := fmt.Sprintf("crawl-%d", index)
		if starts[id] != 1 || finishes[id] != 1 {
			t.Fatalf("%s: starts=%d, finishes=%d; want one each", id, starts[id], finishes[id])
		}
	}
}
