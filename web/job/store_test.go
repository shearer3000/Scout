package job

import (
	"testing"
	"time"

	"scout/crawler"
)

func TestStoreReturnsIndependentSnapshots(t *testing.T) {
	store := NewStore()
	createdAt := time.Now()
	result := crawler.CrawlResult{Links: []crawler.LinkResult{{URL: "https://example.com/"}}}
	created := store.Create(Crawl{
		ID:        "crawl-id",
		URL:       "https://example.com/",
		Status:    StatusCompleted,
		Result:    &result,
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	})
	if !created {
		t.Fatal("Create() = false, want true")
	}

	got, exists := store.Get("crawl-id")
	if !exists {
		t.Fatal("Get() did not find created crawl")
	}
	got.Result.Links[0].URL = "https://changed.example/"

	again, _ := store.Get("crawl-id")
	if again.Result.Links[0].URL != "https://example.com/" {
		t.Fatalf("stored result URL = %q, want independent snapshot", again.Result.Links[0].URL)
	}
}

func TestStoreListsNewestCrawlFirst(t *testing.T) {
	store := NewStore()
	store.Create(Crawl{ID: "first"})
	store.Create(Crawl{ID: "second"})

	crawls := store.List()
	if len(crawls) != 2 || crawls[0].ID != "second" || crawls[1].ID != "first" {
		t.Fatalf("List() IDs = %v, want [second first]", []string{crawls[0].ID, crawls[1].ID})
	}
}

func TestStoreClearRemovesAllCrawls(t *testing.T) {
	store := NewStore()
	store.Create(Crawl{ID: "first"})
	store.Create(Crawl{ID: "second"})

	store.Clear()

	if crawls := store.List(); len(crawls) != 0 {
		t.Fatalf("List() = %v, want no crawls", crawls)
	}
	if _, exists := store.Get("first"); exists {
		t.Fatal("Get(first) found a cleared crawl")
	}
	if store.Update("second", func(*Crawl) {}) {
		t.Fatal("Update(second) = true after clear")
	}
}
