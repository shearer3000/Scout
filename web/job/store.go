package job

import (
	"context"
	"fmt"
	"sync"
	"time"

	"scout/crawler"

	"github.com/google/uuid"
)

const (
	SessionTTL        = 4 * time.Hour
	ResultTTL         = time.Hour
	MaxJobsPerSession = 20
	MaxJobs           = 200
	MaxSessions       = 1000
)

type Status string

type Kind string

const (
	KindCrawl         Kind = "crawl"
	KindRedirectCheck Kind = "redirect-check"
)

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
)

type Crawl struct {
	ID             string
	OwnerID        string
	Kind           Kind
	URL            string
	Media          bool
	Single         bool
	Status         Status
	Progress       crawler.Progress
	Result         *crawler.CrawlResult
	Error          string
	CreatedAt      time.Time
	UpdatedAt      time.Time
	RedirectInputs []crawler.RedirectInput
	RedirectResult *crawler.RedirectCheckResult
}

func (crawl Crawl) Label() string {
	if crawl.Kind == KindRedirectCheck {
		return fmt.Sprintf("Redirect check: %d URLs", len(crawl.RedirectInputs))
	}
	return crawl.URL
}

type Store struct {
	mu       sync.RWMutex
	jobs     map[string]Crawl
	order    []string
	sessions map[string]time.Time
}

func NewStore() *Store {
	return &Store{jobs: make(map[string]Crawl), sessions: make(map[string]time.Time)}
}

func (store *Store) Session(id string, now time.Time) string {
	store.mu.Lock()
	defer store.mu.Unlock()

	store.expire(now)
	if _, exists := store.sessions[id]; !exists {
		if len(store.sessions) >= MaxSessions {
			return ""
		}
		id = uuid.NewString()
	}
	store.sessions[id] = now
	return id
}

func (store *Store) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			store.Expire(now)
		}
	}
}

func (store *Store) Expire(now time.Time) {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.expire(now)
}

func (store *Store) expire(now time.Time) {
	for id, lastSeen := range store.sessions {
		if !now.Before(lastSeen.Add(SessionTTL)) {
			delete(store.sessions, id)
			for crawlID, crawl := range store.jobs {
				if crawl.OwnerID == id {
					delete(store.jobs, crawlID)
				}
			}
		}
	}
	for id, crawl := range store.jobs {
		if (crawl.Status == StatusCompleted || crawl.Status == StatusFailed || crawl.Status == StatusCancelled) && !now.Before(crawl.UpdatedAt.Add(ResultTTL)) {
			delete(store.jobs, id)
		}
	}
	store.compactOrder()
}

func (store *Store) compactOrder() {
	order := store.order[:0]
	for _, id := range store.order {
		if _, exists := store.jobs[id]; exists {
			order = append(order, id)
		}
	}
	store.order = order
}

func (store *Store) GetFor(ownerID, id string) (Crawl, bool) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	crawl, exists := store.jobs[id]
	if !exists || ownerID == "" || crawl.OwnerID != ownerID {
		return Crawl{}, false
	}
	return clone(crawl), true
}

func (store *Store) ListFor(ownerID string) []Crawl {
	store.mu.RLock()
	defer store.mu.RUnlock()
	crawls := make([]Crawl, 0)
	for index := len(store.order) - 1; index >= 0; index-- {
		crawl := store.jobs[store.order[index]]
		if ownerID != "" && crawl.OwnerID == ownerID {
			crawls = append(crawls, clone(crawl))
		}
	}
	return crawls
}

func (store *Store) ClearFor(ownerID string) {
	store.mu.Lock()
	defer store.mu.Unlock()
	for id, crawl := range store.jobs {
		if ownerID != "" && crawl.OwnerID == ownerID {
			delete(store.jobs, id)
		}
	}
	store.compactOrder()
}

func (store *Store) Create(crawl Crawl) bool {
	store.mu.Lock()
	defer store.mu.Unlock()

	if _, exists := store.jobs[crawl.ID]; exists {
		return false
	}
	if len(store.jobs) >= MaxJobs {
		return false
	}
	if crawl.OwnerID != "" {
		if _, exists := store.sessions[crawl.OwnerID]; !exists {
			return false
		}
		count := 0
		for _, existing := range store.jobs {
			if existing.OwnerID == crawl.OwnerID {
				count++
			}
		}
		if count >= MaxJobsPerSession {
			return false
		}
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
	crawl.RedirectInputs = append([]crawler.RedirectInput(nil), crawl.RedirectInputs...)
	if crawl.RedirectResult != nil {
		result := *crawl.RedirectResult
		result.Rows = append([]crawler.RedirectResult(nil), result.Rows...)
		crawl.RedirectResult = &result
	}
	if crawl.Result != nil {
		result := *crawl.Result
		result.Links = append([]crawler.LinkResult(nil), crawl.Result.Links...)
		crawl.Result = &result
	}
	return crawl
}
