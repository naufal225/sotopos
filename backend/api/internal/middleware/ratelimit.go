package middleware

import (
	"sync"
	"time"

	"sotopos/internal/config"
)

type RateLimitKind string

const (
	RateLimitLogin       RateLimitKind = "login"
	RateLimitPair        RateLimitKind = "pair"
	RateLimitRefresh     RateLimitKind = "refresh"
	RateLimitPin         RateLimitKind = "pin"
	RateLimitPairingCode RateLimitKind = "pairing_code"
	RateLimitCheckout    RateLimitKind = "checkout"
	RateLimitSync        RateLimitKind = "sync"
)

const (
	rateLimitCleanupInterval = time.Minute
	rateLimitIdleTTL         = 10 * time.Minute
	rateLimitMaxBuckets      = 100000
)

type tokenBucket struct {
	tokens   float64
	capacity float64
	refill   float64 // tokens per second
	lastSeen time.Time
}

type RateLimiter struct {
	mu          sync.Mutex
	enabled     bool
	limits      map[RateLimitKind]int
	buckets     map[string]*tokenBucket
	now         func() time.Time
	lastCleanup time.Time
}

func NewRateLimiter(cfg config.RateLimitConfig) *RateLimiter {
	return &RateLimiter{
		enabled: cfg.Enabled,
		limits: map[RateLimitKind]int{
			RateLimitLogin:       cfg.LoginPerMinute,
			RateLimitPair:        cfg.PairPerMinute,
			RateLimitRefresh:     cfg.RefreshPerMinute,
			RateLimitPin:         cfg.PinPerMinute,
			RateLimitPairingCode: cfg.PairingCodePerMinute,
			RateLimitCheckout:    cfg.CheckoutPerMinute,
			RateLimitSync:        cfg.SyncPerMinute,
		},
		buckets: make(map[string]*tokenBucket),
		now:     time.Now,
	}
}

func (l *RateLimiter) Allow(kind RateLimitKind, subject string) bool {
	if l == nil || !l.enabled {
		return true
	}
	limit := l.limits[kind]
	if limit <= 0 {
		return true
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	if l.lastCleanup.IsZero() || now.Sub(l.lastCleanup) >= rateLimitCleanupInterval {
		l.cleanupLocked(now)
		l.lastCleanup = now
	}

	key := string(kind) + "\x00" + subject
	bucket, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= rateLimitMaxBuckets {
			l.evictOldestLocked()
		}
		capacity := float64(limit)
		bucket = &tokenBucket{
			tokens:   capacity,
			capacity: capacity,
			refill:   capacity / 60.0,
			lastSeen: now,
		}
		l.buckets[key] = bucket
	}

	elapsed := now.Sub(bucket.lastSeen).Seconds()
	if elapsed > 0 {
		bucket.tokens += elapsed * bucket.refill
		if bucket.tokens > bucket.capacity {
			bucket.tokens = bucket.capacity
		}
	}
	bucket.lastSeen = now

	if bucket.tokens < 1 {
		return false
	}
	bucket.tokens--
	return true
}

func (l *RateLimiter) cleanupLocked(now time.Time) {
	for key, bucket := range l.buckets {
		if now.Sub(bucket.lastSeen) >= rateLimitIdleTTL {
			delete(l.buckets, key)
		}
	}
}

func (l *RateLimiter) evictOldestLocked() {
	var oldestKey string
	var oldestTime time.Time
	for key, bucket := range l.buckets {
		if oldestKey == "" || bucket.lastSeen.Before(oldestTime) {
			oldestKey = key
			oldestTime = bucket.lastSeen
		}
	}
	if oldestKey != "" {
		delete(l.buckets, oldestKey)
	}
}
