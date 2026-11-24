package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"scout/crawler"
	"scout/web/job"
)

func TestBatchCrawls(t *testing.T) {
	for _, test := range []struct {
		name, addresses string
		status, queued  int
		failed          []string
	}{
		{"valid", "example.com, https://example.org\nexample.net", 202, 3, nil},
		{"mixed", "example.com ftp://example.org", 207, 1, []string{"ftp://example.org"}},
		{"invalid", "ftp://example.org", 422, 0, []string{"ftp://example.org"}},
		{"empty", " , \n", 422, 0, nil},
	} {
		for _, formID := range []string{"crawl-form", "quick-crawl-form"} {
			t.Run(test.name+"/"+formID, func(t *testing.T) {
				jobs := job.NewStore()
				queue := &recordingEnqueuer{}
				form := url.Values{"formID": {formID}, "url": {test.addresses}, "media": {"on"}, "single": {"on"}}
				request := httptest.NewRequest(http.MethodPost, "/crawls/batch", strings.NewReader(form.Encode()))
				request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				response := httptest.NewRecorder()
				NewServer(jobs, queue, slog.New(slog.NewTextHandler(io.Discard, nil))).ServeHTTP(response, request)
				if response.Code != test.status || queue.calls != test.queued {
					t.Fatalf("status=%d queued=%d body=%s", response.Code, queue.calls, response.Body.String())
				}
				var event struct {
					Finished struct {
						FormID   string   `json:"formID"`
						Failed   []string `json:"failed"`
						Complete bool     `json:"complete"`
					} `json:"batchFinished"`
				}
				if err := json.Unmarshal([]byte(response.Header().Get("HX-Trigger")), &event); err != nil {
					t.Fatal(err)
				}
				if event.Finished.FormID != formID || strings.Join(event.Finished.Failed, "|") != strings.Join(test.failed, "|") ||
					event.Finished.Complete != (test.status == 202) {
					t.Fatalf("unexpected outcome: %+v", event)
				}
				if response.Header().Get("HX-Retarget") != "#"+formID+" .form-errors" {
					t.Fatal("error target is not scoped to the submitting form")
				}
				if test.queued > 0 && (!queue.media || !queue.single || !strings.Contains(response.Body.String(), `hx-swap-oob="afterbegin"`)) {
					t.Fatal("batch lost options or activity updates")
				}
			})
		}
	}
}

type fullEnqueuer struct{}

func (fullEnqueuer) Enqueue(string, string, bool, bool, string) bool { return false }

func (fullEnqueuer) EnqueueRedirectCheck(string, []crawler.RedirectInput, string) bool { return false }

func (fullEnqueuer) Cancel(string) {}

func TestBatchCrawlFailuresRemainVisible(t *testing.T) {
	for _, full := range []bool{false, true} {
		jobs := job.NewStore()
		owner := jobs.Session("", time.Now())
		var queue enqueuer = fullEnqueuer{}
		if !full {
			queue = &recordingEnqueuer{}
			for i := range job.MaxJobsPerSession {
				jobs.Create(job.Crawl{ID: string(rune('a' + i)), OwnerID: owner, Status: job.StatusQueued})
			}
		}
		request := httptest.NewRequest(http.MethodPost, "/crawls/batch", strings.NewReader("formID=crawl-form&url=example.com"))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: owner})
		response := httptest.NewRecorder()
		NewServer(jobs, queue, slog.New(slog.NewTextHandler(io.Discard, nil))).ServeHTTP(response, request)
		want := "capacity reached"
		if full {
			want = "queue is full"
		}
		if response.Code != 422 || !strings.Contains(response.Body.String(), want) {
			t.Fatalf("missing actionable failure: %d %s", response.Code, response.Body.String())
		}
		if full && !strings.Contains(response.Body.String(), "failed") {
			t.Fatal("queue rejection left an invisible failed crawl")
		}
	}
}

func TestBatchRejectsMalformedForms(t *testing.T) {
	handler := NewServer(job.NewStore(), &recordingEnqueuer{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	for _, body := range []string{"formID=other&url=example.com", "formID=crawl-form&url=" + strings.Repeat("a", 8192), "formID=%zz"} {
		request := httptest.NewRequest(http.MethodPost, "/crawls/batch", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("malformed form status=%d", response.Code)
		}
	}
}
