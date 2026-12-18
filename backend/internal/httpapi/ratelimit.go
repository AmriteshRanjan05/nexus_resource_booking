package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ProxyTrustConfig governs trusted reverse-proxy client IP extraction.
// TrustedHops is the total number of trusted proxy hops along the request path:
// - 0 / Enabled=false: trust nothing; return remote socket peer IP.
// - 1: single reverse proxy (ALB -> ECS), where RemoteAddr is ALB and XFF rightmost is client.
// - 2: two reverse proxies (CloudFront -> ALB -> ECS), where RemoteAddr is ALB and XFF rightmost is CloudFront.
// TrustedCIDRs restricts which proxy IPs are permitted to supply forwarded hops; when non-empty,
// RemoteAddr must belong to TrustedCIDRs or X-Forwarded-For is ignored completely.
type ProxyTrustConfig struct {
	Enabled      bool
	TrustedHops  int
	TrustedCIDRs []netip.Prefix
}

func ParseTrustedProxyCIDRs(raw string) ([]netip.Prefix, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var prefixes []netip.Prefix
	for _, part := range strings.Split(raw, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(trimmed)
		if err != nil {
			return nil, fmt.Errorf("invalid TRUSTED_PROXY_CIDRS entry %q: %w", trimmed, err)
		}
		prefixes = append(prefixes, prefix)
	}
	return prefixes, nil
}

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

func parseRemoteHostIP(remoteAddr string) (netip.Addr, string) {
	raw := strings.TrimSpace(remoteAddr)
	if raw == "" {
		return netip.Addr{}, "unknown"
	}
	host, _, err := net.SplitHostPort(raw)
	if err != nil {
		host = raw
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return netip.Addr{}, "unknown"
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, host
	}
	return addr, addr.String()
}

func ipInPrefixes(addr netip.Addr, prefixes []netip.Prefix) bool {
	if !addr.IsValid() {
		return false
	}
	unmapped := addr.Unmap()
	for _, p := range prefixes {
		if p.Contains(unmapped) {
			return true
		}
	}
	return false
}

// ClientIPWithProxyConfig resolves the first untrusted client IP by walking X-Forwarded-For
// (or RFC 7239 Forwarded when X-Forwarded-For is omitted, such as AWS API Gateway HTTP API)
// right-to-left along the configured trusted proxy chain.
//
// Security properties:
//   - When proxy trust is disabled, X-Forwarded-For and Forwarded are ignored and RemoteAddr is returned.
//   - When TrustedCIDRs is set and RemoteAddr is not inside TrustedCIDRs, forwarded headers are ignored.
//   - Neither the leftmost nor rightmost forwarded entry is blindly trusted: trailing entries
//     belonging to TrustedCIDRs and up to (TrustedHops - 1) additional forwarded hops are peeled from
//     right-to-left (since RemoteAddr counts as proxy hop #1). Malformed or obfuscated entries halt
//     traversal immediately to prevent attacker-controlled left-hand entries from overriding rate-limit keys.
func ClientIPWithProxyConfig(r *http.Request, cfg ProxyTrustConfig) string {
	remoteAddr, fallback := parseRemoteHostIP(r.RemoteAddr)
	if !cfg.Enabled || (cfg.TrustedHops <= 0 && len(cfg.TrustedCIDRs) == 0) {
		return fallback
	}
	if len(cfg.TrustedCIDRs) > 0 && !ipInPrefixes(remoteAddr, cfg.TrustedCIDRs) {
		return fallback
	}

	if xffValues := r.Header.Values("X-Forwarded-For"); len(xffValues) > 0 {
		if xffHeader := strings.TrimSpace(strings.Join(xffValues, ",")); xffHeader != "" {
			rawParts := strings.Split(xffHeader, ",")
			return peelProxyChainRightToLeft(rawParts, fallback, cfg, parseProxyEntryIP)
		}
	}

	if fwdValues := r.Header.Values("Forwarded"); len(fwdValues) > 0 {
		if forwardedHeader := strings.TrimSpace(strings.Join(fwdValues, ",")); forwardedHeader != "" {
			rawElements := strings.Split(forwardedHeader, ",")
			return peelProxyChainRightToLeft(rawElements, fallback, cfg, parseForwardedElementIP)
		}
	}

	return fallback
}

func peelProxyChainRightToLeft(
	parts []string,
	fallback string,
	cfg ProxyTrustConfig,
	parseEntry func(string) (netip.Addr, bool),
) string {
	xffHopsToSkip := cfg.TrustedHops - 1
	if xffHopsToSkip < 0 {
		xffHopsToSkip = 0
	}

	candidate := fallback
	for i := len(parts) - 1; i >= 0; i-- {
		addr, ok := parseEntry(parts[i])
		if !ok {
			// Stop walking left on malformed/obfuscated entries so attacker-supplied left values are ignored.
			return candidate
		}
		unmapped := addr.Unmap()
		candidate = unmapped.String()

		if len(cfg.TrustedCIDRs) > 0 && ipInPrefixes(unmapped, cfg.TrustedCIDRs) {
			continue
		}
		if xffHopsToSkip > 0 {
			xffHopsToSkip--
			continue
		}
		return candidate
	}

	return candidate
}

func parseProxyEntryIP(raw string) (netip.Addr, bool) {
	entry := strings.TrimSpace(raw)
	if entry == "" {
		return netip.Addr{}, false
	}
	addr, err := netip.ParseAddr(entry)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr, true
}

func isValidOptionalPortSuffix(rest string) bool {
	if rest == "" {
		return true
	}
	if len(rest) < 2 || rest[0] != ':' || len(rest) > 6 {
		return false
	}
	portStr := rest[1:]
	for i := 0; i < len(portStr); i++ {
		if portStr[i] < '0' || portStr[i] > '9' {
			return false
		}
	}
	port, err := strconv.Atoi(portStr)
	return err == nil && port >= 1 && port <= 65535
}

func parseForwardedElementIP(element string) (netip.Addr, bool) {
	var parsed netip.Addr
	var seenFor bool

	for _, param := range strings.Split(element, ";") {
		idx := strings.IndexByte(param, '=')
		if idx == -1 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(param[:idx]))
		if key != "for" {
			continue
		}
		if seenFor {
			return netip.Addr{}, false
		}
		seenFor = true

		val := strings.TrimSpace(param[idx+1:])
		if len(val) >= 2 && val[0] == '"' && val[len(val)-1] == '"' {
			val = strings.TrimSpace(val[1 : len(val)-1])
		}
		if val == "" {
			return netip.Addr{}, false
		}

		if val[0] == '[' {
			closeIdx := strings.IndexByte(val, ']')
			if closeIdx <= 1 {
				return netip.Addr{}, false
			}
			inner := val[1:closeIdx]
			rest := val[closeIdx+1:]
			if !isValidOptionalPortSuffix(rest) {
				return netip.Addr{}, false
			}
			addr, err := netip.ParseAddr(inner)
			if err != nil || !addr.Is6() {
				return netip.Addr{}, false
			}
			parsed = addr
			continue
		}

		if ap, err := netip.ParseAddrPort(val); err == nil {
			if ap.Port() == 0 {
				return netip.Addr{}, false
			}
			parsed = ap.Addr()
			continue
		}

		addr, err := netip.ParseAddr(val)
		if err != nil {
			return netip.Addr{}, false
		}
		parsed = addr
	}

	if !seenFor {
		return netip.Addr{}, false
	}
	return parsed, true
}

// ClientIP preserves simple boolean helper usage with a single trusted proxy hop.
func ClientIP(r *http.Request, trustProxy bool) string {
	return ClientIPWithProxyConfig(r, ProxyTrustConfig{
		Enabled:     trustProxy,
		TrustedHops: 1,
	})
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
