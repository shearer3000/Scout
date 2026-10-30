package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"scout/web/job"
	"scout/web/preset"
)

func TestTriggerPreset(t *testing.T) {
	for _, htmx := range []bool{false, true} {
		for _, outcome := range []string{"success", "partial", "full", "queue rejected"} {
			t.Run(outcome+"/htmx="+map[bool]string{true: "true", false: "false"}[htmx], func(t *testing.T) {
				jobs := job.NewStore()
				owner := jobs.Session("", time.Now())
				other := jobs.Session("", time.Now())
				queue := &recordingEnqueuer{}
				var runner enqueuer = queue
				wantQueued, wantCreated, wantStatus := 2, 2, http.StatusAccepted
				initial := 0
				switch outcome {
				case "partial":
					initial = job.MaxJobsPerSession - 1
					wantQueued, wantCreated, wantStatus = 1, 1, http.StatusMultiStatus
				case "full":
					initial = job.MaxJobsPerSession
					wantQueued, wantCreated, wantStatus = 0, 0, http.StatusUnprocessableEntity
				case "queue rejected":
					runner = fullEnqueuer{}
					wantQueued, wantStatus = 0, http.StatusUnprocessableEntity
				}
				for index := range initial {
					jobs.Create(job.Crawl{ID: "existing-" + string(rune('a'+index)), OwnerID: owner, Status: job.StatusQueued})
				}
				handler := NewServer(jobs, runner, slog.New(slog.NewTextHandler(io.Discard, nil)), ServerOptions{
					Presets: []preset.CrawlerPreset{{ID: "core", Name: "Core", Domains: []string{"example.com", "https://example.org/a"}}},
				})
				request := httptest.NewRequest(http.MethodPost, "/api/presets/trigger", strings.NewReader("id=core&url=attacker.example&media=on&single=on"))
				request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: owner})
				if htmx {
					request.Header.Set("HX-Request", "true")
				}
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, request)
				if response.Code != wantStatus {
					t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
				}
				if len(jobs.ListFor(owner)) != initial+wantCreated || len(jobs.ListFor(other)) != 0 {
					t.Fatal("incorrect job count or session ownership")
				}
				for _, crawl := range jobs.ListFor(owner) {
					if strings.HasPrefix(crawl.ID, "existing-") {
						continue
					}
					if crawl.Media || crawl.Single || (crawl.URL != "https://example.com" && crawl.URL != "https://example.org/a") {
						t.Fatalf("preset did not use configured domains and modal defaults: %+v", crawl)
					}
				}
				if htmx {
					if response.Header().Get("HX-Retarget") != "#preset-form-0 .form-errors" {
						t.Fatal("missing scoped preset error target")
					}
					if strings.Contains(response.Body.String(), "domains queued.") {
						t.Fatal("unexpected informational queue count")
					}
					if wantQueued < 2 && !strings.Contains(response.Body.String(), `text-red-300`) {
						t.Fatal("missing preset error feedback")
					}
					if wantCreated > 0 && !strings.Contains(response.Body.String(), `hx-swap-oob="afterbegin"`) {
						t.Fatal("missing activity update")
					}
				} else {
					var result struct{ Queued, Failed int }
					if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
						t.Fatal(err)
					}
					if result.Queued != wantQueued || result.Failed != 2-wantQueued {
						t.Fatalf("incorrect enqueue counts: %+v", result)
					}
				}
			})
		}
	}
}

func TestPresetRequestValidation(t *testing.T) {
	for _, test := range []struct {
		name, body, contentType string
		status                  int
	}{
		{"unknown", "id=missing", "application/x-www-form-urlencoded", 404},
		{"missing", "", "application/x-www-form-urlencoded", 400},
		{"malformed form", "id=%zz", "application/x-www-form-urlencoded", 400},
		{"oversized", "id=" + strings.Repeat("a", 8192), "application/x-www-form-urlencoded", 400},
		{"JSON", `{"id":"core"}`, "application/json", 202},
		{"malformed JSON", `{`, "application/json", 400},
		{"extra JSON", `{"id":"core"} {}`, "application/json", 400},
	} {
		t.Run(test.name, func(t *testing.T) {
			queue := &recordingEnqueuer{}
			handler := NewServer(job.NewStore(), queue, slog.New(slog.NewTextHandler(io.Discard, nil)), ServerOptions{
				Presets: []preset.CrawlerPreset{{ID: "core", Name: "Core", Domains: []string{"example.com"}}},
			})
			request := httptest.NewRequest(http.MethodPost, "/api/presets/trigger", strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			if test.status != 202 && queue.calls != 0 {
				t.Fatal("invalid request queued crawls")
			}
		})
	}
}
