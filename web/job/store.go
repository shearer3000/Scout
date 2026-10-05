package job

import (
	"sync"
	"time"

	"scout/crawler"
)

type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
)

type Crawl struct {
	ID        string
	URL       string
	Media     bool
	Single    bool
	Status    Status
	Progress  crawler.Progress
	Result    *crawler.CrawlResult
	Error     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Store struct {
	mu    sync.RWMutex
	jobs  map[string]Crawl
	order []string
}

func NewStore() *Store {
	return &Store{jobs: make(map[string]Crawl)}
}

func (store *Store) Create(crawl Crawl) bool {
	store.mu.Lock()
	defer store.mu.Unlock()

	if _, exists := store.jobs[crawl.ID]; exists {
		return false
	}

	store.jobs[crawl.ID] = clone(crawl)
	store.order = append(store.order, crawl.ID)
	return true
}

func (store *Store) Get(id string) (Crawl, bool) {
	store.mu.RLock()
	defer store.mu.RUnlock()

	crawl, exists := store.jobs[id]
	return clone(crawl), exists
}

func (store *Store) List() []Crawl {
	store.mu.RLock()
	defer store.mu.RUnlock()

	crawls := make([]Crawl, 0, len(store.order))
	for index := len(store.order) - 1; index >= 0; index-- {
		crawls = append(crawls, clone(store.jobs[store.order[index]]))
	}
	return crawls
}

func (store *Store) Clear() {
	store.mu.Lock()
	defer store.mu.Unlock()

	store.jobs = make(map[string]Crawl)
	store.order = nil
}

func (store *Store) Update(id string, update func(*Crawl)) bool {
	store.mu.Lock()
	defer store.mu.Unlock()

	crawl, exists := store.jobs[id]
	if !exists {
		return false
	}

	update(&crawl)
	store.jobs[id] = clone(crawl)
	return true
}

func clone(crawl Crawl) Crawl {
	if crawl.Result != nil {
		result := *crawl.Result
		result.Links = append([]crawler.LinkResult(nil), crawl.Result.Links...)
		crawl.Result = &result
	}
	return crawl
}
