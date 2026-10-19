package job

import (
	"fmt"
	"testing"
	"time"

	"scout/crawler"
)

func TestResultsSummaryAndPagination(t *testing.T) {
	store := NewStore()
	owner := store.Session("", time.Now())
	links := make([]crawler.LinkResult, 605)
	for index := range links {
		status := 200
		if index%2 == 0 {
			status = 404
		}
		links[index] = crawler.LinkResult{URL: fmt.Sprintf("https://example.com/page-%03d", index), StatusCode: status}
	}
	links[604].Backlinks = []string{"https://example.com/source"}
	store.Create(Crawl{ID: "done", OwnerID: owner, Status: StatusCompleted, Result: &crawler.CrawlResult{
		Links: links, Duration: 3 * time.Second,
	}})
	summary, exists := store.SummaryFor(owner, "done")
	if !exists || !summary.HasResult || summary.Result != nil || summary.Checked != 605 ||
		summary.Warnings != 303 || summary.FourXX != 303 || summary.FiveXX != 0 || summary.Duration != 3*time.Second {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	for _, test := range []struct {
		name     string
		warnings bool
		query    string
		page     int
		count    int
		first    int
		last     int
		more     bool
	}{
		{"all-first", false, "", 1, 200, 0, 199, true},
		{"all-second", false, "", 2, 200, 200, 399, true},
		{"all-last", false, "", 4, 5, 600, 604, false},
		{"warnings-first", true, "", 1, 200, 0, 398, true},
		{"warnings-last", true, "", 2, 103, 400, 604, false},
		{"filter-all", false, " PAGE-60 ", 1, 5, 600, 604, false},
		{"filter-warnings", true, "PAGE-60", 1, 3, 600, 604, false},
		{"empty", true, "absent", 1, 0, 0, 0, false},
		{"beyond-end", false, "", 5, 0, 0, 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			page, exists := store.ResultsFor(owner, "done", test.warnings, test.query, test.page)
			if !exists || len(page.Rows) != test.count || page.HasMore != test.more {
				t.Fatalf("page count=%d, more=%t, exists=%t", len(page.Rows), page.HasMore, exists)
			}
			if test.count > 0 && (page.Rows[0].Index != test.first || page.Rows[test.count-1].Index != test.last) {
				t.Fatalf("original result indexes not preserved: first=%d last=%d", page.Rows[0].Index, page.Rows[test.count-1].Index)
			}
		})
	}
	if _, exists := store.SummaryFor("another-owner", "done"); exists {
		t.Fatal("summary leaked across sessions")
	}
	if _, exists := store.ResultsFor("another-owner", "done", false, "", 1); exists {
		t.Fatal("results leaked across sessions")
	}
}

func TestResultsPageBoundaries(t *testing.T) {
	for _, count := range []int{0, 1, 199, 200, 201, 400, 401} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			store := NewStore()
			owner := store.Session("", time.Now())
			store.Create(Crawl{ID: "done", OwnerID: owner, Status: StatusCompleted,
				Result: &crawler.CrawlResult{Links: make([]crawler.LinkResult, count)}})
			for page := 1; page <= 3; page++ {
				got, exists := store.ResultsFor(owner, "done", false, "", page)
				want := min(max(count-(page-1)*ResultsPageSize, 0), ResultsPageSize)
				if !exists || len(got.Rows) != want || got.HasMore != (count > page*ResultsPageSize) {
					t.Fatalf("page %d: count=%d more=%t", page, len(got.Rows), got.HasMore)
				}
			}
		})
	}
}

func TestResultsFilterMatchesEncodedAndDisplayedAddresses(t *testing.T) {
	store := NewStore()
	owner := store.Session("", time.Now())
	store.Create(Crawl{ID: "done", OwnerID: owner, Status: StatusCompleted, Result: &crawler.CrawlResult{
		Links: []crawler.LinkResult{{URL: "https://example.com/%E4%B8%AD%E6%96%87/", StatusCode: 200}},
	}})
	for _, query := range []string{"%e4%b8%ad", "\u4e2d\u6587"} {
		page, exists := store.ResultsFor(owner, "done", false, query, 1)
		if !exists || len(page.Rows) != 1 {
			t.Fatalf("query %q did not match the address", query)
		}
	}
}
