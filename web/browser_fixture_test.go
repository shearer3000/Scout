package web

import (
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"scout/crawler"
	"scout/web/job"
	"scout/web/preset"
)

// This opt-in server uses real handlers and templates without making outbound crawl requests.
func TestBrowserFixture(t *testing.T) {
	address := os.Getenv("SCOUT_BROWSER_ADDR")
	if address == "" {
		t.Skip("started by the Playwright web server")
	}
	jobs := job.NewStore()
	runner := &Runner{jobs: jobs, queue: make(chan crawlRequest, 100)}
	handler := NewServer(jobs, runner, slog.New(slog.NewTextHandler(io.Discard, nil)), ServerOptions{
		Presets: []preset.CrawlerPreset{{ID: "fixture", Name: "Core Properties", Group: "Test", Domains: []string{"preset-a.example", "preset-b.example"}}},
	})
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	fixture := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			if _, err := r.Cookie(sessionCookieName); err != nil {
				owner := jobs.Session("", time.Now())
				r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: owner})
				for _, suffix := range []string{"a", "b", "running"} {
					crawl := job.Crawl{ID: owner + "-" + suffix, OwnerID: owner, URL: "https://" + suffix + ".example/", Status: job.StatusCompleted, CreatedAt: time.Now(), UpdatedAt: time.Now()}
					if suffix == "running" {
						crawl.Status = job.StatusRunning
					} else {
						links := make([]crawler.LinkResult, 250)
						for i := range links {
							links[i] = crawler.LinkResult{URL: fmt.Sprintf("https://%s.example/page-%03d", suffix, i), StatusCode: 200, Backlinks: []string{"https://source.example/"}}
						}
						crawl.Result = &crawler.CrawlResult{Links: links}
					}
					if !jobs.Create(crawl) {
						t.Error("unable to seed browser fixture")
					}
				}
			}
		}
		handler.ServeHTTP(w, r)
		if cookie, err := r.Cookie(sessionCookieName); err == nil {
			for _, check := range jobs.ListFor(cookie.Value) {
				if check.Kind != job.KindRedirectCheck || check.Status != job.StatusQueued {
					continue
				}
				rows := make([]crawler.RedirectResult, len(check.RedirectInputs))
				for index, input := range check.RedirectInputs {
					row := crawler.RedirectResult{RedirectInput: input, Error: input.Error}
					if row.Error == "" {
						row.InitialStatus, row.FinalStatus = 301, 200
						row.FinalURL = input.URL + "-landing"
						if strings.Contains(input.URL, "/temporary") {
							row.InitialStatus = 302
						}
						if strings.Contains(input.URL, "/missing") {
							row.FinalStatus = 404
						}
					}
					rows[index] = row
				}
				jobs.Update(check.ID, func(stored *job.Crawl) {
					stored.Status = job.StatusCompleted
					stored.Progress = crawler.Progress{Checked: len(rows), Found: len(rows)}
					stored.RedirectResult = &crawler.RedirectCheckResult{Rows: rows, Duration: time.Millisecond}
				})
			}
		}
	})
	t.Logf("Browser fixture listening on %s", address)
	if err := http.Serve(listener, fixture); err != nil {
		t.Fatal(err)
	}
}
