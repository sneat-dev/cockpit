package facade4cockpit

import (
	"container/list"
	"context"
	"math"
	"sync"
	"time"

	"github.com/sneat-dev/cockpit/backend/const4cockpit"
)

// TokenBucketLimiter is an O(1) LRU-backed, self-evicting in-process
// token-bucket rate limiter implementing Limiter.
//
// NOTE: A cross-instance limiter (Firestore sharded counters, Memorystore, or a
// Cloud Armor policy on cockpit.sneat.dev) is an open question in
// spec/plans/cockpit-server/README.md. This in-process implementation enforces the
// exact cockpit-ingest#req:rate-limits quotas per instance and is easily swapped
// behind the Limiter port once the hosting decision is finalized.
type TokenBucketLimiter struct {
	clock      Clock
	maxEntries int
	mu         sync.Mutex
	entries    map[string]*list.Element
	lru        *list.List // front = most recently used, back = least recently used
}

type bucketPolicy struct {
	limit  int
	burst  int
	window time.Duration
}

func (p bucketPolicy) refillPeriod() time.Duration {
	ratePerSec := float64(p.limit) / p.window.Seconds()
	return time.Duration(math.Ceil(float64(p.burst)/ratePerSec)) * time.Second
}

type bucketState struct {
	key        string
	policy     bucketPolicy
	tokens     float64
	lastRefill time.Time
	lastSeen   time.Time
	timestamps []time.Time
}

// NewTokenBucketLimiter returns an in-process Limiter with the default cap
// (const4cockpit.MaxLimiterEntries = 100,000).
func NewTokenBucketLimiter(clock Clock) *TokenBucketLimiter {
	return NewTokenBucketLimiterWithCap(clock, const4cockpit.MaxLimiterEntries)
}

// NewTokenBucketLimiterWithCap returns an in-process Limiter capping total entries at maxEntries.
func NewTokenBucketLimiterWithCap(clock Clock, maxEntries int) *TokenBucketLimiter {
	if clock == nil {
		clock = RealClock{}
	}
	if maxEntries < 1 {
		maxEntries = const4cockpit.MaxLimiterEntries
	}
	return &TokenBucketLimiter{
		clock:      clock,
		maxEntries: maxEntries,
		entries:    make(map[string]*list.Element),
		lru:        list.New(),
	}
}

// Len returns the current number of tracked buckets.
func (l *TokenBucketLimiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.lru.Len()
}

func policyForBucket(bucket LimitBucket) (bucketPolicy, bool) {
	switch bucket {
	case LimitSnapshot:
		return bucketPolicy{
			limit:  const4cockpit.SnapshotRateLimitPerHour,
			burst:  const4cockpit.SnapshotRateLimitBurst,
			window: time.Hour,
		}, true
	case LimitHeartbeat:
		return bucketPolicy{
			limit:  const4cockpit.HeartbeatRateLimitPerMinute,
			burst:  const4cockpit.HeartbeatRateLimitPerMinute,
			window: time.Minute,
		}, true
	case LimitConnectStart:
		return bucketPolicy{
			limit:  const4cockpit.ConnectStartRateLimitPerHour,
			burst:  const4cockpit.ConnectStartRateLimitPerHour,
			window: time.Hour,
		}, true
	case LimitApprovalUser:
		return bucketPolicy{
			limit:  const4cockpit.ApprovalUserRateLimitPerHour,
			burst:  const4cockpit.ApprovalUserRateLimitPerHour,
			window: time.Hour,
		}, true
	case LimitApprovalIP:
		return bucketPolicy{
			limit:  const4cockpit.ApprovalIPRateLimitPerHour,
			burst:  const4cockpit.ApprovalIPRateLimitPerHour,
			window: time.Hour,
		}, true
	case LimitSetup:
		return bucketPolicy{limit: const4cockpit.PortfolioSetupPerMinute, burst: const4cockpit.PortfolioSetupBurst, window: time.Minute}, true
	case LimitPortfolio:
		return bucketPolicy{limit: const4cockpit.PortfolioRequestsPerMinute, burst: const4cockpit.PortfolioRequestBurst, window: time.Minute}, true
	case LimitInstallation:
		return bucketPolicy{limit: const4cockpit.PortfolioInstallationPerMinute, burst: const4cockpit.PortfolioInstallationBurst, window: time.Minute}, true
	case LimitFleetRead:
		return bucketPolicy{
			limit:  const4cockpit.FleetReadRateLimitPerMinute,
			burst:  const4cockpit.FleetReadRateLimitBurst,
			window: time.Minute,
		}, true
	default:
		return bucketPolicy{}, false
	}
}

func isIdleBucket(st *bucketState, now time.Time) bool {
	idleFor := now.Sub(st.lastSeen)
	if idleFor <= st.policy.refillPeriod() || idleFor <= st.policy.window {
		return false
	}
	ratePerSec := float64(st.policy.limit) / st.policy.window.Seconds()
	refilled := math.Min(float64(st.policy.burst), st.tokens+now.Sub(st.lastRefill).Seconds()*ratePerSec)
	return refilled >= float64(st.policy.burst)
}

func (l *TokenBucketLimiter) evictIdleTailLocked(now time.Time) {
	for {
		tail := l.lru.Back()
		if tail == nil {
			return
		}
		st := tail.Value.(*bucketState)
		if !isIdleBucket(st, now) {
			return
		}
		l.lru.Remove(tail)
		delete(l.entries, st.key)
	}
}

// Allow checks both the burst token bucket and the rolling window quota for
// (bucket, key) in O(1) time using an LRU map+list, lazily evicting idle
// buckets from the LRU tail and capping total entries at maxEntries.
func (l *TokenBucketLimiter) Allow(_ context.Context, bucket LimitBucket, key string) (bool, time.Duration, error) {
	policy, ok := policyForBucket(bucket)
	if !ok {
		return true, 0, nil
	}
	now := l.clock.Now().UTC()
	mapKey := string(bucket) + ":" + key

	l.mu.Lock()
	defer l.mu.Unlock()

	l.evictIdleTailLocked(now)

	var st *bucketState
	if elem, exists := l.entries[mapKey]; exists {
		l.lru.MoveToFront(elem)
		st = elem.Value.(*bucketState)
	} else {
		if l.lru.Len() >= l.maxEntries {
			tail := l.lru.Back()
			old := tail.Value.(*bucketState)
			l.lru.Remove(tail)
			delete(l.entries, old.key)
		}
		st = &bucketState{
			key:        mapKey,
			policy:     policy,
			tokens:     float64(policy.burst),
			lastRefill: now,
			lastSeen:   now,
		}
		l.entries[mapKey] = l.lru.PushFront(st)
	}
	st.lastSeen = now

	// Refill burst tokens at limit/window rate.
	ratePerSec := float64(policy.limit) / policy.window.Seconds()
	if elapsed := now.Sub(st.lastRefill).Seconds(); elapsed > 0 {
		st.tokens = math.Min(float64(policy.burst), st.tokens+elapsed*ratePerSec)
		st.lastRefill = now
	}

	// Prune timestamps outside the rolling window.
	cutoff := now.Add(-policy.window)
	kept := st.timestamps[:0]
	for _, ts := range st.timestamps {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	st.timestamps = kept

	var retryWindow time.Duration
	if len(st.timestamps) >= policy.limit {
		retryWindow = st.timestamps[0].Add(policy.window).Sub(now)
	}
	var retryBurst time.Duration
	if st.tokens < 1.0 {
		needed := 1.0 - st.tokens
		retryBurst = time.Duration(math.Ceil(needed/ratePerSec)) * time.Second
	}
	if retryWindow > 0 || retryBurst > 0 {
		retry := max(retryWindow, retryBurst)
		if retry < time.Second {
			retry = time.Second
		}
		secs := time.Duration(math.Ceil(retry.Seconds())) * time.Second
		return false, secs, nil
	}

	st.tokens -= 1.0
	st.timestamps = append(st.timestamps, now)
	return true, 0, nil
}
