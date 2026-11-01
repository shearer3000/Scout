package job

import (
	"testing"
	"time"

	"scout/crawler"
)

func TestRedirectStoreSnapshotsSummaryAndFilters(t *testing.T) {
	store := NewStore()
	owner := store.Session("", time.Now())
	inputs := []crawler.RedirectInput{{URL: "https://example.com/%E4%B8%AD"}, {URL: "bad", Error: "invalid input"}, {URL: "https://example.com/temp"}}
	rows := []crawler.RedirectResult{
		{RedirectInput: inputs[0], InitialStatus: 301, FinalStatus: 200, FinalURL: "https://example.com/landing"},
		{RedirectInput: inputs[1], Error: inputs[1].Error},
		{RedirectInput: inputs[2], InitialStatus: 302, FinalStatus: 200, FinalURL: "https://other.example/landing"},
	}
	store.Create(Crawl{ID: "check", OwnerID: owner, Kind: KindRedirectCheck, Status: StatusCompleted,
		RedirectInputs: inputs, RedirectResult: &crawler.RedirectCheckResult{Rows: rows, Duration: time.Second}, UpdatedAt: time.Now()})
	inputs[0].URL = "changed"
	rows[0].FinalStatus = 404
	for range 2 {
		check, _ := store.GetFor(owner, "check")
		if check.RedirectInputs[0].URL == "changed" || check.RedirectResult.Rows[0].FinalStatus != 200 {
			t.Fatal("store shares mutable redirect data")
		}
		check.RedirectInputs[0].URL = "changed"
		check.RedirectResult.Rows[0].FinalStatus = 404
	}
	summary, exists := store.SummaryFor(owner, "check")
	if !exists || !summary.HasResult || summary.Checked != 3 || summary.Passed != 1 || summary.Warnings != 2 ||
		summary.Duration != time.Second || summary.RedirectResult != nil || summary.Result != nil {
		t.Fatalf("incorrect summary: %+v", summary)
	}
	summary.RedirectInputs[0].URL = "changed"
	if check, _ := store.Get("check"); check.RedirectInputs[0].URL == "changed" {
		t.Fatal("summary leaks input slice")
	}
	for _, test := range []struct {
		query  string
		issues bool
		count  int
	}{
		{"", false, 3}, {"", true, 2}, {" LANDING ", false, 2}, {"landing", true, 1},
		{"%e4%b8%ad", false, 1}, {"\u4e2d", false, 1}, {"bad", true, 1},
	} {
		filtered, exists := store.RedirectResultsFor(owner, "check", test.issues, test.query)
		if !exists || len(filtered) != test.count {
			t.Fatalf("query=%q issues=%t: %+v", test.query, test.issues, filtered)
		}
		if len(filtered) > 0 {
			filtered[0].URL = "changed"
		}
	}
	if _, exists := store.RedirectResultsFor("other-owner", "check", false, ""); exists {
		t.Fatal("results leaked across sessions")
	}
	store.Expire(time.Now().Add(ResultTTL + time.Minute))
	if _, exists := store.Get("check"); exists {
		t.Fatal("redirect job did not expire")
	}
}
