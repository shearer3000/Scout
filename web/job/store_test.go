package job

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"scout/crawler"
)

func TestStoreScopesCrawlsToSession(t *testing.T) {
	store := NewStore()
	now := time.Now()
	first := store.Session("", now)
	second := store.Session("", now)
	store.Create(Crawl{ID: "first", OwnerID: first})
	store.Create(Crawl{ID: "second", OwnerID: second})
	if _, exists := store.GetFor(second, "first"); exists {
		t.Fatal("another session can read the crawl")
	}
	if _, exists := store.GetFor(first, "first"); !exists {
		t.Fatal("owner cannot read the crawl")
	}
	if crawls := store.ListFor(first); len(crawls) != 1 || crawls[0].ID != "first" {
		t.Fatalf("ListFor() = %v, want only first", crawls)
	}
	store.ClearFor(first)
	if _, exists := store.Get("first"); exists {
		t.Fatal("ClearFor() left owner's crawl")
	}
	if _, exists := store.GetFor(second, "second"); !exists {
		t.Fatal("ClearFor() removed another session's crawl")
	}
}

func TestStoreExpiresResultsAndSessions(t *testing.T) {
	store := NewStore()
	now := time.Now()
	owner := store.Session("", now)
	store.Create(Crawl{ID: "done", OwnerID: owner, Status: StatusCompleted, UpdatedAt: now})
	store.Create(Crawl{ID: "cancelled", OwnerID: owner, Status: StatusCancelled, UpdatedAt: now})
	store.Create(Crawl{ID: "running", OwnerID: owner, Status: StatusRunning, UpdatedAt: now})
	store.Expire(now.Add(ResultTTL))
	if _, exists := store.Get("done"); exists {
		t.Fatal("completed result did not expire")
	}
	if _, exists := store.Get("cancelled"); exists {
		t.Fatal("cancelled crawl did not expire")
	}
	if _, exists := store.Get("running"); !exists {
		t.Fatal("active crawl expired with completed results")
	}
	store.Expire(now.Add(SessionTTL))
	if len(store.List()) != 0 || len(store.order) != 0 {
		t.Fatal("expired session left jobs or order entries")
	}
	if store.Update("running", func(*Crawl) {}) {
		t.Fatal("late update restored an expired crawl")
	}
	if fresh := store.Session(owner, now.Add(SessionTTL)); fresh == owner || fresh == "" {
		t.Fatal("expired session was not replaced")
	}
}

func TestStoreSessionRefreshAndLimits(t *testing.T) {
	store := NewStore()
	now := time.Now()
	owner := store.Session("untrusted-cookie", now)
	if owner == "untrusted-cookie" || owner == "" {
		t.Fatal("accepted a client-chosen session ID")
	}
	if store.Session(owner, now.Add(time.Hour)) != owner {
		t.Fatal("valid session was not reused")
	}
	store.Expire(now.Add(SessionTTL))
	if _, exists := store.sessions[owner]; !exists {
		t.Fatal("refreshed session expired too early")
	}
	for index := range MaxJobsPerSession {
		if !store.Create(Crawl{ID: fmt.Sprint(index), OwnerID: owner}) {
			t.Fatal("crawl rejected below session limit")
		}
	}
	if store.Create(Crawl{ID: "overflow", OwnerID: owner}) {
		t.Fatal("session job limit was not enforced")
	}
	store.ClearFor(owner)
	if !store.Create(Crawl{ID: "after-clear", OwnerID: owner}) {
		t.Fatal("clearing did not release capacity")
	}
}

func TestStoreConcurrentCreatesEnforceSessionLimit(t *testing.T) {
	store := NewStore()
	owner := store.Session("", time.Now())
	var workers sync.WaitGroup
	for index := range MaxJobsPerSession * 2 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			store.Create(Crawl{ID: fmt.Sprint(index), OwnerID: owner})
		}()
	}
	workers.Wait()
	if crawls := store.ListFor(owner); len(crawls) != MaxJobsPerSession {
		t.Fatalf("concurrent creates stored %d jobs, want %d", len(crawls), MaxJobsPerSession)
	}
}

func TestStoreGlobalCapacityAndRecovery(t *testing.T) {
	store := NewStore()
	for index := range MaxJobs {
		if !store.Create(Crawl{ID: fmt.Sprint(index)}) {
			t.Fatal("job rejected below global capacity")
		}
	}
	if store.Create(Crawl{ID: "overflow"}) {
		t.Fatal("global job capacity was not enforced")
	}
	store.Clear()
	if !store.Create(Crawl{ID: "after-clear"}) {
		t.Fatal("clearing did not release global capacity")
	}
	now := time.Now()
	first := ""
	for range MaxSessions {
		id := store.Session("", now)
		if id == "" {
			t.Fatal("session rejected below capacity")
		}
		if first == "" {
			first = id
		}
	}
	if store.Session("", now) != "" {
		t.Fatal("session capacity was not enforced")
	}
	if store.Session(first, now) != first {
		t.Fatal("existing session rejected at capacity")
	}
	if store.Session("", now.Add(SessionTTL)) == "" {
		t.Fatal("expiration did not release session capacity")
	}
}

func TestStoreCleanupStopsOnShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	finished := make(chan struct{})
	go func() {
		NewStore().RunCleanup(ctx)
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("cleanup did not stop on shutdown")
	}
}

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
