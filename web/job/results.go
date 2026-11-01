package job

import (
	"strings"
	"time"

	"scout/crawler"
)

const ResultsPageSize = 200

type ResultsSummary struct {
	Crawl
	HasResult bool
	Checked   int
	Warnings  int
	FourXX    int
	FiveXX    int
	Duration  time.Duration
	Passed    int
}

func Summarize(crawl Crawl) ResultsSummary {
	summary := ResultsSummary{Crawl: crawl, HasResult: crawl.Result != nil}
	summary.Result = nil
	summary.RedirectInputs = append([]crawler.RedirectInput(nil), crawl.RedirectInputs...)
	summary.RedirectResult = nil
	if crawl.Kind == KindRedirectCheck {
		summary.HasResult = crawl.RedirectResult != nil
		if crawl.RedirectResult != nil {
			summary.Checked = len(crawl.RedirectResult.Rows)
			summary.Duration = crawl.RedirectResult.Duration
			for _, row := range crawl.RedirectResult.Rows {
				if row.Passed() {
					summary.Passed++
				} else {
					summary.Warnings++
				}
			}
		}
		return summary
	}
	if crawl.Result != nil {
		summary.Checked = len(crawl.Result.Links)
		summary.Duration = crawl.Result.Duration
		status := crawl.Result.StatusSummary()
		summary.FourXX, summary.FiveXX = status.FourXX, status.FiveXX
		for _, link := range crawl.Result.Links {
			if link.HasWarning() {
				summary.Warnings++
			}
		}
	}
	return summary
}

type IndexedResult struct {
	Index int
	Link  crawler.LinkResult
}

type ResultsPage struct {
	Rows    []IndexedResult
	HasMore bool
}

func (store *Store) SummaryFor(ownerID, id string) (ResultsSummary, bool) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	crawl, exists := store.jobs[id]
	if !exists || ownerID == "" || crawl.OwnerID != ownerID {
		return ResultsSummary{}, false
	}
	return Summarize(crawl), true
}

func (store *Store) ResultsFor(ownerID, id string, warningsOnly bool, query string, page int) (ResultsPage, bool) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	crawl, exists := store.jobs[id]
	if !exists || ownerID == "" || crawl.OwnerID != ownerID || crawl.Status != StatusCompleted || crawl.Result == nil {
		return ResultsPage{}, false
	}

	results := ResultsPage{Rows: make([]IndexedResult, 0, ResultsPageSize)}
	query = strings.ToLower(strings.TrimSpace(query))
	skip := (page - 1) * ResultsPageSize
	for index, link := range crawl.Result.Links {
		if warningsOnly && !link.HasWarning() {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(link.URL), query) &&
			!strings.Contains(strings.ToLower(crawler.DisplayURL(link.URL)), query) {
			continue
		}
		if skip > 0 {
			skip--
			continue
		}
		if len(results.Rows) == ResultsPageSize {
			results.HasMore = true
			break
		}
		results.Rows = append(results.Rows, IndexedResult{Index: index, Link: link})
	}
	return results, true
}
