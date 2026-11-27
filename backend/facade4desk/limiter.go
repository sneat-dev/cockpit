package facade4desk

import (
	"context"
	"math"
	"sync"
	"time"

	"github.com/sneat-dev/desk/backend/const4desk"
)

// TokenBucketLimiter is an in-process token-bucket rate limiter implementing Limiter.
//
// NOTE: A cross-instance limiter (Firestore sharded counters, Memorystore, or a
// Cloud Armor policy on desk.sneat.dev) is an open question in
// spec/plans/desk-server/README.md. This in-process implementation enforces the
// exact desk-ingest#req:rate-limits quotas per instance and is easily swapped
// behind the Limiter port once the hosting decision is finalized.
type TokenBucketLimiter struct {
	clock Clock
	mu    sync.Mutex
	state map[string]*bucketState
}

type bucketPolicy struct {
	limit  int
	burst  int
	window time.Duration
}

type bucketState struct {
	tokens     float64
	lastRefill time.Time
	timestamps []time.Time
}

// NewTokenBucketLimiter returns an in-process Limiter using clock.
func NewTokenBucketLimiter(clock Clock) *TokenBucketLimiter {
	if clock == nil {
		clock = RealClock{}
	}
	return &TokenBucketLimiter{
		clock: clock,
		state: make(map[string]*bucketState),
	}
}

func policyForBucket(bucket LimitBucket) (bucketPolicy, bool) {
	switch bucket {
	case LimitSnapshot:
		return bucketPolicy{
			limit:  const4desk.SnapshotRateLimitPerHour,
			burst:  const4desk.SnapshotRateLimitBurst,
			window: time.Hour,
		}, true
	case LimitHeartbeat:
		return bucketPolicy{
			limit:  const4desk.HeartbeatRateLimitPerMinute,
			burst:  const4desk.HeartbeatRateLimitPerMinute,
			window: time.Minute,
		}, true
	case LimitConnectStart:
		return bucketPolicy{
			limit:  const4desk.ConnectStartRateLimitPerHour,
			burst:  const4desk.ConnectStartRateLimitPerHour,
			window: time.Hour,
		}, true
	default:
		return bucketPolicy{}, false
	}
}

// Allow checks both the burst token bucket and the rolling window quota for (bucket, key).
func (l *TokenBucketLimiter) Allow(_ context.Context, bucket LimitBucket, key string) (bool, time.Duration, error) {
	policy, ok := policyForBucket(bucket)
	if !ok {
		return true, 0, nil
	}
	now := l.clock.Now().UTC()
	mapKey := string(bucket) + ":" + key

	l.mu.Lock()
	defer l.mu.Unlock()

	st := l.state[mapKey]
	if st == nil {
		st = &bucketState{
			tokens:     float64(policy.burst),
			lastRefill: now,
		}
		l.state[mapKey] = st
	}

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
		// Round up to whole seconds for Retry-After.
		secs := time.Duration(math.Ceil(retry.Seconds())) * time.Second
		return false, secs, nil
	}

	st.tokens -= 1.0
	st.timestamps = append(st.timestamps, now)
	return true, 0, nil
}
