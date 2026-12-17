package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// RateLimitResult captures the allowance decision and retry hint for a key.
type RateLimitResult struct {
	Allowed    bool
	Remaining  int
	RetryAfter time.Duration
}

// RateLimiterStore abstracts rate-limit state so the default single-instance
// MemoryRateLimiter can be replaced with a shared Redis-backed store in multi-replica deployments.
type RateLimiterStore interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (RateLimitResult, error)
}

type bucketEntry struct {
	timestamps []time.Time
	lastSeen   time.Time
}

// MemoryRateLimiter implements a thread-safe in-memory sliding-window rate limiter.
//
// NOTE: This limiter provides single-instance protection only. When scaling Nexus horizontally
// across multiple Go API containers behind a load balancer, swap this implementation for a shared
// Redis-backed RateLimiterStore so limits apply globally across replicas.
type MemoryRateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*bucketEntry
	now     func() time.Time
}

func NewMemoryRateLimiter(nowFn func() time.Time) *MemoryRateLimiter {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &MemoryRateLimiter{
		buckets: make(map[string]*bucketEntry),
		now:     nowFn,
	}
}

func (m *MemoryRateLimiter) Allow(_ context.Context, key string, limit int, window time.Duration) (RateLimitResult, error) {
	if limit <= 0 || window <= 0 {
		return RateLimitResult{Allowed: true, Remaining: 0}, nil
	}

	now := m.now().UTC()
	cutoff := now.Add(-window)

	m.mu.Lock()
	defer m.mu.Unlock()

	entry, exists := m.buckets[key]
	if !exists {
		entry = &bucketEntry{}
		m.buckets[key] = entry
	}

	// Prune timestamps outside the sliding window.
	kept := entry.timestamps[:0]
	for _, ts := range entry.timestamps {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	entry.timestamps = kept
	entry.lastSeen = now

	if len(entry.timestamps) >= limit {
		oldest := entry.timestamps[0]
		retryAfter := oldest.Add(window).Sub(now)
		if retryAfter < time.Second {
			retryAfter = time.Second
		}
		return RateLimitResult{
			Allowed:    false,
			Remaining:  0,
			RetryAfter: retryAfter,
		}, nil
	}

	entry.timestamps = append(entry.timestamps, now)
	return RateLimitResult{
		Allowed:   true,
		Remaining: limit - len(entry.timestamps),
	}, nil
}

// CleanupExpired removes inactive buckets whose entries have aged past maxWindow.
func (m *MemoryRateLimiter) CleanupExpired(maxWindow time.Duration) int {
	cutoff := m.now().UTC().Add(-maxWindow)

	m.mu.Lock()
	defer m.mu.Unlock()

	removed := 0
	for key, entry := range m.buckets {
		kept := entry.timestamps[:0]
		for _, ts := range entry.timestamps {
			if ts.After(cutoff) {
				kept = append(kept, ts)
			}
		}
		entry.timestamps = kept
		if len(entry.timestamps) == 0 && !entry.lastSeen.After(cutoff) {
			delete(m.buckets, key)
			removed++
		}
	}
	return removed
}

// StartCleanup launches a background ticker that periodically prunes expired buckets
// until ctx is cancelled.
func (m *MemoryRateLimiter) StartCleanup(ctx context.Context, interval, maxWindow time.Duration) {
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.CleanupExpired(maxWindow)
			}
		}
	}()
}

func (m *MemoryRateLimiter) BucketCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.buckets)
}

// ClientIP resolves the caller's IP address safely. Unless trustProxy is true,
// X-Forwarded-For is ignored so untrusted clients cannot spoof their IP.
func ClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := net.ParseIP(strings.TrimSpace(parts[0])); ip != nil {
				return ip.String()
			}
		}
	}

	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	if addr := strings.TrimSpace(r.RemoteAddr); addr != "" {
		return addr
	}
	return "unknown"
}

// HashRateLimitIdentifier hashes sensitive identifiers (like normalized email) with SHA-256
// so raw email addresses are never held as keys or leaked in logs.
func HashRateLimitIdentifier(prefix, normalized string) string {
	sum := sha256.Sum256([]byte(prefix + ":" + normalized))
	return prefix + ":" + hex.EncodeToString(sum[:])
}

func WriteRateLimitHeaders(w http.ResponseWriter, limit int, res RateLimitResult) {
	if limit > 0 {
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(limit))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(res.Remaining))
	}
	if !res.Allowed && res.RetryAfter > 0 {
		secs := int(res.RetryAfter.Seconds())
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
	}
}
