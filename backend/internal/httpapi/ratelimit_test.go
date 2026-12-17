package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestMemoryRateLimiterWindowAndExpiration(t *testing.T) {
	current := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	limiter := NewMemoryRateLimiter(func() time.Time { return current })
	ctx := context.Background()
	window := 15 * time.Minute

	for i := 0; i < 3; i++ {
		res, err := limiter.Allow(ctx, "ip:1.2.3.4", 3, window)
		if err != nil {
			t.Fatalf("allow %d: %v", i, err)
		}
		if !res.Allowed {
			t.Fatalf("expected request %d to be allowed", i+1)
		}
	}

	blocked, err := limiter.Allow(ctx, "ip:1.2.3.4", 3, window)
	if err != nil {
		t.Fatalf("blocked allow: %v", err)
	}
	if blocked.Allowed {
		t.Fatalf("expected 4th request within window to be rejected")
	}

	// Different key remains independent.
	other, err := limiter.Allow(ctx, "ip:5.6.7.8", 3, window)
	if err != nil || !other.Allowed {
		t.Fatalf("expected unrelated key to remain allowed")
	}

	// Advancing past window expires older entries so temporary limit resets cleanly.
	current = current.Add(16 * time.Minute)
	afterReset, err := limiter.Allow(ctx, "ip:1.2.3.4", 3, window)
	if err != nil || !afterReset.Allowed {
		t.Fatalf("expected bucket to allow requests again after window expiry")
	}

	// Advance another 16 minutes and prune expired buckets.
	current = current.Add(16 * time.Minute)
	removed := limiter.CleanupExpired(window)
	if removed != 2 {
		t.Fatalf("expected 2 expired buckets removed, got %d", removed)
	}
	if limiter.BucketCount() != 0 {
		t.Fatalf("expected 0 remaining buckets, got %d", limiter.BucketCount())
	}
}

func TestMemoryRateLimiterConcurrentRequests(t *testing.T) {
	limiter := NewMemoryRateLimiter(nil)
	ctx := context.Background()

	const total = 25
	const limit = 5
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowedCount := 0
	rejectedCount := 0

	startGate := make(chan struct{})
	for i := 0; i < total; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-startGate
			res, err := limiter.Allow(ctx, "concurrent:key", limit, time.Minute)
			if err != nil {
				t.Errorf("allow err: %v", err)
				return
			}
			mu.Lock()
			if res.Allowed {
				allowedCount++
			} else {
				rejectedCount++
			}
			mu.Unlock()
		}()
	}

	close(startGate)
	wg.Wait()

	if allowedCount != limit || rejectedCount != total-limit {
		t.Fatalf("expected allowed=%d rejected=%d, got allowed=%d rejected=%d", limit, total-limit, allowedCount, rejectedCount)
	}
}

func TestClientIPTrustProxyBehavior(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.RemoteAddr = "10.0.0.5:41234"
	req.Header.Set("X-Forwarded-For", "203.0.113.9, 10.0.0.5")

	if got := ClientIP(req, false); got != "10.0.0.5" {
		t.Fatalf("with trustProxy=false expected RemoteAddr host 10.0.0.5, got %q", got)
	}
	if got := ClientIP(req, true); got != "203.0.113.9" {
		t.Fatalf("with trustProxy=true expected client IP 203.0.113.9, got %q", got)
	}
}
