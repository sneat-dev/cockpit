package facade4desk

import (
	"context"
	"sync"
	"time"

	"github.com/sneat-dev/desk/backend/const4desk"
)

type cachedAccountEntry struct {
	active    bool
	expiresAt time.Time
}

// CachedAccountStatus wraps an AccountStatus adapter with an in-process
// per-owner TTL cache (default 10 minutes) so machine authentication does not
// hit Firebase Auth on every request.
type CachedAccountStatus struct {
	inner      AccountStatus
	clock      Clock
	ttl        time.Duration
	maxEntries int
	mu         sync.Mutex
	entries    map[string]cachedAccountEntry
}

// NewCachedAccountStatus wraps inner with a per-owner TTL cache.
func NewCachedAccountStatus(inner AccountStatus, clock Clock, ttl time.Duration) *CachedAccountStatus {
	return NewCachedAccountStatusWithCap(inner, clock, ttl, const4desk.MaxLimiterEntries)
}

// NewCachedAccountStatusWithCap wraps inner with a bounded per-owner TTL cache.
func NewCachedAccountStatusWithCap(inner AccountStatus, clock Clock, ttl time.Duration, maxEntries int) *CachedAccountStatus {
	if clock == nil {
		clock = RealClock{}
	}
	if ttl <= 0 {
		ttl = const4desk.AccountStatusCacheTTL
	}
	if maxEntries < 1 {
		maxEntries = const4desk.MaxLimiterEntries
	}
	return &CachedAccountStatus{
		inner:      inner,
		clock:      clock,
		ttl:        ttl,
		maxEntries: maxEntries,
		entries:    make(map[string]cachedAccountEntry),
	}
}

// IsAccountActive returns the cached status for userID if fresh, otherwise queries inner.
// Transient errors from inner are never cached.
func (c *CachedAccountStatus) IsAccountActive(ctx context.Context, userID string) (bool, error) {
	now := c.clock.Now().UTC()
	c.mu.Lock()
	if entry, ok := c.entries[userID]; ok && now.Before(entry.expiresAt) {
		c.mu.Unlock()
		return entry.active, nil
	}
	c.mu.Unlock()

	active, err := c.inner.IsAccountActive(ctx, userID)
	if err != nil {
		return false, err
	}

	c.mu.Lock()
	if len(c.entries) >= c.maxEntries {
		for k, e := range c.entries {
			if !now.Before(e.expiresAt) {
				delete(c.entries, k)
			}
		}
	}
	c.entries[userID] = cachedAccountEntry{
		active:    active,
		expiresAt: now.Add(c.ttl),
	}
	c.mu.Unlock()
	return active, nil
}

// Invalidate removes userID from the cache so the next check queries inner immediately.
func (c *CachedAccountStatus) Invalidate(userID string) {
	c.mu.Lock()
	delete(c.entries, userID)
	c.mu.Unlock()
}
