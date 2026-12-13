package sitereport

import (
	"strings"
	"sync"
	"time"
)

// Building a report re-renders on every edit. The data behind it changes at
// most daily, so each source is read once per project and period and reused
// for 30 minutes: editing a layout costs no extra Google reads.
const (
	dataCacheTTL = 30 * time.Minute
	// emptyCacheTTL is how long "not connected" or "nothing saved yet" is
	// reused: a source the user connects, or a first check they run, shows
	// in the builder within minutes instead of half an hour.
	emptyCacheTTL    = 2 * time.Minute
	dataCacheMaxKeys = 500
)

type cacheEntry struct {
	value  any
	reason string
	at     time.Time
}

// dataCache holds recent source reads. Errors are not cached, so a Google
// hiccup is retried on the next edit, not served for half an hour.
type dataCache struct {
	mu    sync.Mutex
	items map[string]cacheEntry
}

func (e cacheEntry) ttl() time.Duration {
	if e.reason != "" {
		return emptyCacheTTL
	}
	return dataCacheTTL
}

func cacheKey(organizationID, projectID, source string, p Period) string {
	return strings.Join([]string{organizationID, projectID, source, p.Start.Format(day), p.End.Format(day), p.PrevStart.Format(day), p.PrevEnd.Format(day)}, "|")
}

func (s *Service) cached(key string, load func() (any, string)) (any, string) {
	now := s.now()
	c := &s.cache
	c.mu.Lock()
	if hit, ok := c.items[key]; ok && now.Sub(hit.at) < hit.ttl() {
		c.mu.Unlock()
		return hit.value, hit.reason
	}
	c.mu.Unlock()
	value, reason := load()
	if strings.HasPrefix(reason, "Could not load") {
		return value, reason
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items == nil || len(c.items) >= dataCacheMaxKeys {
		c.items = map[string]cacheEntry{}
	}
	c.items[key] = cacheEntry{value: value, reason: reason, at: now}
	return value, reason
}
