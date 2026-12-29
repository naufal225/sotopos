package middleware

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"sotopos/internal/config"
)

func TestRateLimiterNilAndDisabledAllowEverything(t *testing.T) {
	var nilLimiter *RateLimiter
	require.True(t, nilLimiter.Allow(RateLimitLogin, "ip"))

	disabled := NewRateLimiter(config.RateLimitConfig{Enabled: false, LoginPerMinute: 1})
	for i := 0; i < 10; i++ {
		require.True(t, disabled.Allow(RateLimitLogin, "ip"))
	}
}

func TestRateLimiterEnforcesBurstAndRefills(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	limiter := NewRateLimiter(config.RateLimitConfig{
		Enabled:           true,
		LoginPerMinute:    2,
		CheckoutPerMinute: 60,
	})
	limiter.now = func() time.Time { return now }

	require.True(t, limiter.Allow(RateLimitLogin, "198.51.100.1|owner@example.com"))
	now = now.Add(time.Second)
	require.True(t, limiter.Allow(RateLimitLogin, "198.51.100.1|owner@example.com"))
	require.False(t, limiter.Allow(RateLimitLogin, "198.51.100.1|owner@example.com"))

	require.True(t, limiter.Allow(RateLimitLogin, "198.51.100.1|other@example.com"))
	require.True(t, limiter.Allow(RateLimitCheckout, "device-1"))

	now = now.Add(30 * time.Second)
	require.True(t, limiter.Allow(RateLimitLogin, "198.51.100.1|owner@example.com"))
	require.False(t, limiter.Allow(RateLimitLogin, "198.51.100.1|owner@example.com"))
}

func TestRateLimiterCleanupRemovesIdleBuckets(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	limiter := NewRateLimiter(config.RateLimitConfig{Enabled: true, LoginPerMinute: 5})
	limiter.now = func() time.Time { return now }

	require.True(t, limiter.Allow(RateLimitLogin, "old"))
	require.Len(t, limiter.buckets, 1)

	now = now.Add(rateLimitIdleTTL + time.Second)
	require.True(t, limiter.Allow(RateLimitLogin, "new"))
	require.Len(t, limiter.buckets, 1)
	require.Contains(t, limiter.buckets, "login\x00new")
}

func TestRateLimiterEvictsWhenAtCapacity(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	limiter := NewRateLimiter(config.RateLimitConfig{Enabled: true, LoginPerMinute: 5})
	limiter.now = func() time.Time { return now }
	limiter.buckets["login\x00first"] = &tokenBucket{lastSeen: now.Add(-time.Hour)}
	limiter.buckets["login\x00second"] = &tokenBucket{lastSeen: now}

	for i := 0; i < rateLimitMaxBuckets-2; i++ {
		limiter.buckets[fmt.Sprintf("bulk-%d", i)] = &tokenBucket{lastSeen: now}
	}
	require.GreaterOrEqual(t, len(limiter.buckets), rateLimitMaxBuckets-1)
	require.True(t, limiter.Allow(RateLimitLogin, "new"))
	_, hasFirst := limiter.buckets["login\x00first"]
	require.False(t, hasFirst)
}
