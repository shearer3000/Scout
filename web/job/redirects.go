package job

import (
	"strings"

	"scout/crawler"
)

func (store *Store) RedirectResultsFor(ownerID, id string, issuesOnly bool, query string) ([]crawler.RedirectResult, bool) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	crawl, exists := store.jobs[id]
	if !exists || ownerID == "" || crawl.OwnerID != ownerID || crawl.Kind != KindRedirectCheck ||
		crawl.Status != StatusCompleted || crawl.RedirectResult == nil {
		return nil, false
	}
	query = strings.ToLower(strings.TrimSpace(query))
	rows := make([]crawler.RedirectResult, 0, len(crawl.RedirectResult.Rows))
	for _, row := range crawl.RedirectResult.Rows {
		if issuesOnly && row.Passed() {
			continue
		}
		if query != "" && !crawler.RedirectURLMatches(row.URL, query) && !crawler.RedirectURLMatches(row.FinalURL, query) {
			continue
		}
		rows = append(rows, row)
	}
	return rows, true
}
