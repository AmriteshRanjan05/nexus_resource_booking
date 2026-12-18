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
	vpcCIDRs, err := ParseTrustedProxyCIDRs("10.0.0.0/8")
	if err != nil {
		t.Fatalf("parse VPC CIDRs: %v", err)
	}

	// 1. Local development / proxy trust disabled: ignore spoofed X-Forwarded-For
	directReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	directReq.RemoteAddr = "198.51.100.14:41234"
	directReq.Header.Set("X-Forwarded-For", "1.2.3.4, 5.6.7.8")
	if got := ClientIP(directReq, false); got != "198.51.100.14" {
		t.Fatalf("trust disabled expected RemoteAddr 198.51.100.14, got %q", got)
	}

	// 2. Direct attacker connecting outside TrustedCIDRs cannot spoof X-Forwarded-For even with proxy trust enabled
	spoofDirect := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	spoofDirect.RemoteAddr = "203.0.113.99:5555"
	spoofDirect.Header.Set("X-Forwarded-For", "1.1.1.1")
	if got := ClientIPWithProxyConfig(spoofDirect, ProxyTrustConfig{
		Enabled:      true,
		TrustedHops:  2,
		TrustedCIDRs: vpcCIDRs,
	}); got != "203.0.113.99" {
		t.Fatalf("untrusted RemoteAddr must ignore XFF, got %q", got)
	}

	// 3. Single proxy hop (ALB -> ECS): client spoofs leftmost, ALB appends viewer IP at right
	albReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	albReq.RemoteAddr = "10.0.1.25:41234"
	albReq.Header.Set("X-Forwarded-For", "9.9.9.9, 203.0.113.9")
	if got := ClientIPWithProxyConfig(albReq, ProxyTrustConfig{
		Enabled:      true,
		TrustedHops:  1,
		TrustedCIDRs: vpcCIDRs,
	}); got != "203.0.113.9" {
		t.Fatalf("single ALB hop expected real viewer 203.0.113.9 (ignoring spoofed 9.9.9.9), got %q", got)
	}

	// 4. Two proxy hops (CloudFront -> ALB -> ECS): selects first untrusted IP, neither blind leftmost nor rightmost
	cfAlbReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	cfAlbReq.RemoteAddr = "10.0.1.25:443"
	cfAlbReq.Header.Set("X-Forwarded-For", "9.9.9.9, 8.8.8.8, 198.51.100.42, 130.176.1.5")
	if got := ClientIPWithProxyConfig(cfAlbReq, ProxyTrustConfig{
		Enabled:      true,
		TrustedHops:  2,
		TrustedCIDRs: vpcCIDRs,
	}); got != "198.51.100.42" {
		t.Fatalf("CloudFront+ALB expected 198.51.100.42, got %q", got)
	}

	// 5. Malformed X-Forwarded-For stops right-to-left traversal cleanly without trusting spoofed left entries
	malformedReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	malformedReq.RemoteAddr = "10.0.1.25:443"
	malformedReq.Header.Set("X-Forwarded-For", "9.9.9.9, not-an-ip, 130.176.1.5")
	if got := ClientIPWithProxyConfig(malformedReq, ProxyTrustConfig{
		Enabled:      true,
		TrustedHops:  2,
		TrustedCIDRs: vpcCIDRs,
	}); got != "130.176.1.5" {
		t.Fatalf("malformed XFF expected safe stop at 130.176.1.5, got %q", got)
	}

	// 6. RFC 7239 Forwarded header fallback (AWS HTTP API omits X-Forwarded-For) with IPv4:port & quoted IPv6
	fwdReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	fwdReq.RemoteAddr = "10.0.1.25:443"
	fwdReq.Header.Set("Forwarded", `for=1.2.3.4, for=_hidden, for="198.51.100.77:54321";proto=https, for=130.176.1.5;host=example.vercel.app`)
	if got := ClientIPWithProxyConfig(fwdReq, ProxyTrustConfig{
		Enabled:      true,
		TrustedHops:  2,
		TrustedCIDRs: vpcCIDRs,
	}); got != "198.51.100.77" {
		t.Fatalf("Forwarded fallback expected 198.51.100.77 (stopping before _hidden), got %q", got)
	}

	fwdV6Req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	fwdV6Req.RemoteAddr = "10.0.1.25:443"
	fwdV6Req.Header.Set("Forwarded", `for="[2001:db8::42]:443", for=130.176.1.5`)
	if got := ClientIPWithProxyConfig(fwdV6Req, ProxyTrustConfig{
		Enabled:      true,
		TrustedHops:  2,
		TrustedCIDRs: vpcCIDRs,
	}); got != "2001:db8::42" {
		t.Fatalf("Forwarded IPv6 expected 2001:db8::42, got %q", got)
	}

	// 7. Disabled proxy trust ignores Forwarded header too
	fwdDisabled := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	fwdDisabled.RemoteAddr = "192.0.2.88:5555"
	fwdDisabled.Header.Set("Forwarded", `for=198.51.100.77`)
	if got := ClientIP(fwdDisabled, false); got != "192.0.2.88" {
		t.Fatalf("disabled trust must ignore Forwarded, got %q", got)
	}

	// 8. Multiple X-Forwarded-For header lines (duplicate headers must not ignore rightmost proxy lines)
	multiXFF := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	multiXFF.RemoteAddr = "10.0.1.25:443"
	multiXFF.Header.Add("X-Forwarded-For", "1.1.1.1, 8.8.8.8")
	multiXFF.Header.Add("X-Forwarded-For", "198.51.100.90, 130.176.1.5")
	if got := ClientIPWithProxyConfig(multiXFF, ProxyTrustConfig{
		Enabled:      true,
		TrustedHops:  2,
		TrustedCIDRs: vpcCIDRs,
	}); got != "198.51.100.90" {
		t.Fatalf("multiple XFF lines expected 198.51.100.90 (ignoring spoofed line 1), got %q", got)
	}

	// 9. Multiple Forwarded header lines (duplicate headers across hops)
	multiFwd := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	multiFwd.RemoteAddr = "10.0.1.25:443"
	multiFwd.Header.Add("Forwarded", "for=1.1.1.1, for=8.8.8.8")
	multiFwd.Header.Add("Forwarded", `for="198.51.100.91:443";proto=https`)
	multiFwd.Header.Add("Forwarded", "for=130.176.1.5")
	if got := ClientIPWithProxyConfig(multiFwd, ProxyTrustConfig{
		Enabled:      true,
		TrustedHops:  2,
		TrustedCIDRs: vpcCIDRs,
	}); got != "198.51.100.91" {
		t.Fatalf("multiple Forwarded lines expected 198.51.100.91, got %q", got)
	}

	// 10. Malformed brackets, invalid ports, bracketed IPv4, duplicate for=, and unclosed brackets halt safely
	malformedFwdCases := []struct {
		name      string
		headerVal string
		want      string
	}{
		{"trailing_junk_after_bracket", `for=1.1.1.1, for="[2001:db8::1]junk", for=130.176.1.5`, "130.176.1.5"},
		{"invalid_port_overflow", `for=1.1.1.1, for="[2001:db8::1]:99999", for=130.176.1.5`, "130.176.1.5"},
		{"invalid_port_alpha", `for=1.1.1.1, for="[2001:db8::1]:abc", for=130.176.1.5`, "130.176.1.5"},
		{"port_zero_rejected", `for=1.1.1.1, for="198.51.100.5:0", for=130.176.1.5`, "130.176.1.5"},
		{"bracketed_ipv4_rejected", `for=1.1.1.1, for="[198.51.100.5]:443", for=130.176.1.5`, "130.176.1.5"},
		{"unclosed_bracket", `for=1.1.1.1, for="[2001:db8::1", for=130.176.1.5`, "130.176.1.5"},
		{"duplicate_for_param", `for=1.1.1.1, for=2.2.2.2;for=198.51.100.5, for=130.176.1.5`, "130.176.1.5"},
	}
	for _, tc := range malformedFwdCases {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		req.RemoteAddr = "10.0.1.25:443"
		req.Header.Set("Forwarded", tc.headerVal)
		got := ClientIPWithProxyConfig(req, ProxyTrustConfig{
			Enabled:      true,
			TrustedHops:  2,
			TrustedCIDRs: vpcCIDRs,
		})
		if got != tc.want {
			t.Fatalf("%s: expected safe stop at %q, got %q", tc.name, tc.want, got)
		}
	}

	// 11. Bare IPv6 in Forwarded brackets without port succeeds cleanly
	bareV6Bracket := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	bareV6Bracket.RemoteAddr = "10.0.1.25:443"
	bareV6Bracket.Header.Set("Forwarded", `for="[2001:db8::99]", for=130.176.1.5`)
	if got := ClientIPWithProxyConfig(bareV6Bracket, ProxyTrustConfig{
		Enabled:      true,
		TrustedHops:  2,
		TrustedCIDRs: vpcCIDRs,
	}); got != "2001:db8::99" {
		t.Fatalf("bracketed IPv6 without port expected 2001:db8::99, got %q", got)
	}
}
