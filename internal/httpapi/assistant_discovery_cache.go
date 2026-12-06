package httpapi

import (
	"sync"
	"time"
)

const (
	assistantDiscoveryCacheLimit = 256 // independently for HTTP and Cursor
	assistantCursorStaleTTL      = time.Hour
)

// modelDiscoveryCache bounds process-wide model metadata without adding a
// background worker. Expired entries are swept on writes and removed on their
// own reads. Cursor may reuse stale data while refreshing within its grace
// period; a failure does not extend the grace period.
type modelDiscoveryCache struct {
	mu      sync.Mutex
	entries map[string]assistantDiscoveryEntry
}

func (e assistantDiscoveryEntry) retainedUntil() time.Time {
	if e.staleUntil.After(e.expires) {
		return e.staleUntil
	}
	return e.expires
}

func (c *modelDiscoveryCache) load(key string, now time.Time) (assistantDiscoveryEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if ok && !now.Before(e.retainedUntil()) {
		delete(c.entries, key)
		return assistantDiscoveryEntry{}, false
	}
	return e, ok
}

func (c *modelDiscoveryCache) store(key string, e assistantDiscoveryEntry, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var oldestKey string
	var oldest time.Time
	for k, existing := range c.entries {
		end := existing.retainedUntil()
		if !now.Before(end) {
			delete(c.entries, k)
		} else if oldest.IsZero() || end.Before(oldest) {
			oldestKey, oldest = k, end
		}
	}
	if !now.Before(e.retainedUntil()) {
		return
	}
	if _, exists := c.entries[key]; !exists && len(c.entries) >= assistantDiscoveryCacheLimit {
		delete(c.entries, oldestKey)
	}
	if c.entries == nil {
		c.entries = make(map[string]assistantDiscoveryEntry)
	}
	c.entries[key] = e
}

func (c *modelDiscoveryCache) delete(key string) {
	c.mu.Lock()
	delete(c.entries, key)
	c.mu.Unlock()
}

func (c *modelDiscoveryCache) clear() {
	c.mu.Lock()
	c.entries = nil
	c.mu.Unlock()
}
