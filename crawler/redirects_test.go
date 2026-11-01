package crawler

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRedirectCheckerOutcomes(t *testing.T) {
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer destination.Close()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet || r.UserAgent() != DefaultUserAgent {
			t.Errorf("request = %s, User-Agent = %q", r.Method, r.UserAgent())
		}
		switch r.URL.Path {
		case "/301", "/302", "/303", "/307", "/308":
			status, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/"))
			http.Redirect(w, r, "/ok?x=1,2", status)
		case "/chain":
			http.Redirect(w, r, "/302", 301)
		case "/missing":
			http.Redirect(w, r, "/404", 301)
		case "/404":
			w.WriteHeader(404)
		case "/204":
			w.WriteHeader(204)
		case "/cross":
			http.Redirect(w, r, destination.URL+"/landing", 301)
		case "/loop":
			http.Redirect(w, r, "/loop", 301)
		case "/no-location":
			w.WriteHeader(301)
		case "/bad-location":
			w.Header().Set("Location", "http://[broken")
			w.WriteHeader(301)
		case "/ftp":
			http.Redirect(w, r, "ftp://example.com/file", 301)
		case "/exact":
			if r.RequestURI != "/exact?x=%2F&y=1,2" {
				t.Errorf("URL was rewritten: %s", r.RequestURI)
			}
			http.Redirect(w, r, "/ok", 301)
		case "/body":
			http.Redirect(w, r, "/stream", 301)
		case "/stream":
			w.Header().Set("Content-Length", "1000000000")
			w.WriteHeader(200)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		default:
			if strings.HasPrefix(r.URL.Path, "/hops/") {
				hop, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/hops/"))
				http.Redirect(w, r, fmt.Sprintf("/hops/%d", hop+1), 301)
				return
			}
			w.WriteHeader(200)
		}
	}))
	defer server.Close()
	client := server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return fmt.Errorf("original policy") }
	var logs bytes.Buffer
	checker := RedirectChecker{Client: client, CheckID: "test-check", Logger: slog.New(slog.NewTextHandler(&logs, nil))}
	paths := []string{"/301", "/302", "/303", "/307", "/308", "/chain", "/missing", "/ok", "/204", "/cross", "/loop", "/no-location", "/bad-location", "/ftp", "/exact?x=%2F&y=1,2", "/body", "/hops/0"}
	inputs := make([]RedirectInput, 0, len(paths)+1)
	for _, path := range paths {
		inputs = append(inputs, RedirectInput{URL: server.URL + path})
	}
	inputs = append(inputs, RedirectInput{URL: "bad entry", Line: 20, Error: "Line 20: invalid URL"})
	last := Progress{}
	checker.OnProgress = func(progress Progress) {
		if progress.Checked < last.Checked || progress.Checked+progress.Queued != len(inputs) {
			t.Errorf("invalid progress: %+v after %+v", progress, last)
		}
		last = progress
	}
	result, err := checker.Check(context.Background(), inputs)
	if err != nil {
		t.Fatal(err)
	}
	passing := map[int]bool{0: true, 5: true, 9: true, 14: true, 15: true}
	for index, row := range result.Rows {
		if row.URL != inputs[index].URL || row.Passed() != passing[index] {
			t.Errorf("row %d: %+v", index, row)
		}
	}
	if result.Rows[0].FinalURL != server.URL+"/ok?x=1,2" || result.Rows[6].FinalStatus != 404 ||
		result.Rows[7].InitialStatus != 200 || result.Rows[8].FinalStatus != 204 ||
		result.Rows[9].FinalURL != destination.URL+"/landing" {
		t.Fatalf("incorrect terminal results: %+v", result.Rows)
	}
	for _, index := range []int{10, 11, 12, 13, 16, 17} {
		row := result.Rows[index]
		if row.Error == "" || row.FinalURL != "" || row.FinalStatus != 0 {
			t.Errorf("error row must not invent a final destination: %+v", row)
		}
		if index != 17 && row.InitialStatus != 301 {
			t.Errorf("initial response lost on redirect failure: %+v", row)
		}
	}
	if last.Checked != len(inputs) || last.Queued != 0 || result.Duration <= 0 {
		t.Fatalf("final progress/result: %+v, %+v", last, result)
	}
	if err := client.CheckRedirect(nil, nil); err == nil || err.Error() != "original policy" {
		t.Fatal("modified supplied HTTP client")
	}
	for _, want := range []string{"redirect_check_started", "redirect_check_finished", "check_id=test-check", "outcome=completed"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("missing log %q", want)
		}
	}
}

func TestRedirectCheckerHopBoundaryAndURLBudget(t *testing.T) {
	var requests atomic.Int32
	client := &http.Client{Transport: loggingTransport(func(request *http.Request) (*http.Response, error) {
		deadline, ok := request.Context().Deadline()
		if !ok || time.Until(deadline) > 30*time.Second || time.Until(deadline) < 29*time.Second {
			t.Errorf("expected 30-second per-chain budget, got %v, %t", time.Until(deadline), ok)
		}
		count := requests.Add(1)
		status := 301
		header := make(http.Header)
		header.Set("Location", fmt.Sprintf("/step-%d", count))
		if count == 11 {
			status = 200
		}
		return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader("")), Request: request}, nil
	})}
	result, err := (RedirectChecker{Client: client, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}).Check(
		context.Background(), []RedirectInput{{URL: "https://example.com/start"}})
	if err != nil || len(result.Rows) != 1 || !result.Rows[0].Passed() || requests.Load() != 11 {
		t.Fatalf("ten redirects must be allowed: %+v, requests=%d error=%v", result, requests.Load(), err)
	}
}

func TestRedirectCheckerConcurrencyAndCancellation(t *testing.T) {
	started := make(chan struct{}, redirectConcurrency)
	var active, maximum atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := active.Add(1)
		defer active.Add(-1)
		for old := maximum.Load(); count > old && !maximum.CompareAndSwap(old, count); old = maximum.Load() {
		}
		started <- struct{}{}
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	inputs := make([]RedirectInput, 12)
	for index := range inputs {
		inputs[index].URL = server.URL
	}
	done := make(chan error, 1)
	go func() {
		_, err := (RedirectChecker{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}).Check(ctx, inputs)
		done <- err
	}()
	for range redirectConcurrency {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("workers did not start")
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancellation did not interrupt requests")
	}
	if maximum.Load() > redirectConcurrency {
		t.Fatalf("too many requests: %d", maximum.Load())
	}
}

func TestRedirectCheckerRequestErrorsContinue(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			<-r.Context().Done()
			return
		}
		if r.URL.Path == "/ok" {
			return
		}
		http.Redirect(w, r, "/ok", 301)
	}))
	defer server.Close()
	client := server.Client()
	client.Timeout = 20 * time.Millisecond
	checker := RedirectChecker{Client: client, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	result, err := checker.Check(context.Background(), []RedirectInput{{URL: server.URL + "/slow"}, {URL: server.URL + "/good"}, {URL: "http://127.0.0.1:0/"}})
	if err != nil || len(result.Rows) != 3 || result.Rows[0].Error == "" || result.Rows[2].Error == "" || !result.Rows[1].Passed() {
		t.Fatalf("expected per-row request errors: %+v, %v", result, err)
	}
}
