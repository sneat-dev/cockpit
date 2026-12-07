package facade4cockpit

import (
	"container/list"
	"context"
	"sync"
	"time"

	"github.com/sneat-dev/cockpit/backend/const4cockpit"
)

type cachedAccountEntry struct {
	userID    string
	active    bool
	expiresAt time.Time
}

// CachedAccountStatus wraps an AccountStatus adapter with an O(1) LRU-bounded,
// generation-guarded per-owner TTL cache (default 10 minutes). A lookup that
// started before Invalidate never writes its stale result back, and the cap is
// enforced even when every entry is fresh by evicting the oldest entry.
type CachedAccountStatus struct {
	inner      AccountStatus
	clock      Clock
	ttl        time.Duration
	maxEntries int
	mu         sync.Mutex
	entries    map[string]*list.Element
	lru        *list.List // front = newest, back = oldest
	gen        map[string]uint64
	inflight   map[string]int
}

// NewCachedAccountStatus wraps inner with a per-owner TTL cache.
func NewCachedAccountStatus(inner AccountStatus, clock Clock, ttl time.Duration) *CachedAccountStatus {
	return NewCachedAccountStatusWithCap(inner, clock, ttl, const4cockpit.MaxLimiterEntries)
}

// NewCachedAccountStatusWithCap wraps inner with a bounded per-owner TTL cache.
func NewCachedAccountStatusWithCap(inner AccountStatus, clock Clock, ttl time.Duration, maxEntries int) *CachedAccountStatus {
	if clock == nil {
		clock = RealClock{}
	}
	if ttl <= 0 {
		ttl = const4cockpit.AccountStatusCacheTTL
	}
	if maxEntries < 1 {
		maxEntries = const4cockpit.MaxLimiterEntries
	}
	return &CachedAccountStatus{
		inner:      inner,
		clock:      clock,
		ttl:        ttl,
		maxEntries: maxEntries,
		entries:    make(map[string]*list.Element),
		lru:        list.New(),
		gen:        make(map[string]uint64),
		inflight:   make(map[string]int),
	}
}

// Len returns the current number of cached owner entries.
func (c *CachedAccountStatus) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lru.Len()
}

func (c *CachedAccountStatus) removeElemLocked(elem *list.Element) {
	entry := elem.Value.(*cachedAccountEntry)
	c.lru.Remove(elem)
	delete(c.entries, entry.userID)
}

// IsAccountActive returns the cached status for userID if fresh, otherwise queries inner.
// Transient errors from inner are never cached, and any lookup started before
// Invalidate(userID) discards its result instead of writing back stale data.
func (c *CachedAccountStatus) IsAccountActive(ctx context.Context, userID string) (bool, error) {
	now := c.clock.Now().UTC()
	c.mu.Lock()
	if elem, ok := c.entries[userID]; ok {
		entry := elem.Value.(*cachedAccountEntry)
		if now.Before(entry.expiresAt) {
			c.lru.MoveToFront(elem)
			active := entry.active
			c.mu.Unlock()
			return active, nil
		}
		c.removeElemLocked(elem)
	}
	startGen := c.gen[userID]
	c.inflight[userID]++
	c.mu.Unlock()

	active, err := c.inner.IsAccountActive(ctx, userID)

	c.mu.Lock()
	defer c.mu.Unlock()
	c.inflight[userID]--
	stale := c.gen[userID] != startGen
	if c.inflight[userID] == 0 {
		delete(c.inflight, userID)
		delete(c.gen, userID)
	}
	if err != nil || stale {
		return active, err
	}

	writeNow := c.clock.Now().UTC()
	if elem, exists := c.entries[userID]; exists {
		entry := elem.Value.(*cachedAccountEntry)
		entry.active = active
		entry.expiresAt = writeNow.Add(c.ttl)
		c.lru.MoveToFront(elem)
		return active, nil
	}
	for c.lru.Len() >= c.maxEntries {
		c.removeElemLocked(c.lru.Back())
	}
	entry := &cachedAccountEntry{
		userID:    userID,
		active:    active,
		expiresAt: writeNow.Add(c.ttl),
	}
	c.entries[userID] = c.lru.PushFront(entry)
	return active, nil
}

// Invalidate removes userID from the cache and bumps its per-key generation so
// any in-flight lookup for userID cannot write back a stale result.
func (c *CachedAccountStatus) Invalidate(userID string) {
	c.mu.Lock()
	if elem, ok := c.entries[userID]; ok {
		c.removeElemLocked(elem)
	}
	if c.inflight[userID] > 0 {
		c.gen[userID]++
	}
	c.mu.Unlock()
}
