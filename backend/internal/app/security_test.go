package app

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/auth"
	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/database"
	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/httpapi"
)

func TestAuthRateLimitingIPAndHashedAccountHTTP(t *testing.T) {
	ctx := t.Context()
	db, err := database.OpenMySQL(ctx, testDSN())
	if err != nil {
		t.Fatalf("open mysql: %v", err)
	}
	if err := database.RunMigrations(ctx, db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	resetDB(t, db)

	current := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	store := httpapi.NewMemoryRateLimiter(func() time.Time { return current })

	rlCfg := auth.AuthRateLimitConfig{
		Store:           store,
		TrustProxy:      true,
		Window:          15 * time.Minute,
		RegisterIPMax:   2,
		LoginIPMax:      5,
		LoginAccountMax: 2,
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewRouterWithOptions(db, RouterOptions{
		CorsOrigin:      "http://localhost:5174",
		AppEnv:          "test",
		SessionTTLHours: 24,
		Logger:          logger,
		TrustProxy:      true,
		AuthRateLimit:   &rlCfg,
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(func() {
		srv.Close()
		_ = db.Close()
	})

	client := newCookieClient(t)

	// 1. Register IP rate limit (2 allowed, 3rd returns 429 RATE_LIMITED)
	for i, email := range []string{"u1@nexus.test", "u2@nexus.test"} {
		resp, _ := doJSON(t, client, http.MethodPost, srv.URL+"/api/v1/auth/register", map[string]string{
			"email":    email,
			"name":     "User Test",
			"password": "StrongPass123!",
		}, map[string]string{"X-Forwarded-For": "198.51.100.10"})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("register %d expected 201, got %d", i+1, resp.StatusCode)
		}
	}
	blockedReg, _ := doJSON(t, client, http.MethodPost, srv.URL+"/api/v1/auth/register", map[string]string{
		"email":    "u3@nexus.test",
		"name":     "User Three",
		"password": "StrongPass123!",
	}, map[string]string{"X-Forwarded-For": "198.51.100.10"})
	if blockedReg.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 3rd register from same IP, got %d", blockedReg.StatusCode)
	}

	// 2. Per-account login protection across rotating IPs without account enumeration
	for _, target := range []string{"u1@nexus.test", "nonexistent@nexus.test"} {
		for attempt, ip := range []string{"203.0.113.1", "203.0.113.2"} {
			resp, _ := doJSON(t, client, http.MethodPost, srv.URL+"/api/v1/auth/login", map[string]string{
				"email":    target,
				"password": "WrongPassword!",
			}, map[string]string{"X-Forwarded-For": ip})
			if resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("login %s attempt %d expected 401, got %d", target, attempt+1, resp.StatusCode)
			}
		}
		lockedResp, _ := doJSON(t, client, http.MethodPost, srv.URL+"/api/v1/auth/login", map[string]string{
			"email":    target,
			"password": "WrongPassword!",
		}, map[string]string{"X-Forwarded-For": "203.0.113.3"})
		if lockedResp.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("expected 429 on 3rd login attempt for %s across rotating IPs, got %d", target, lockedResp.StatusCode)
		}
	}

	// 3. Unrelated legitimate user login succeeds cleanly
	okResp, _ := doJSON(t, client, http.MethodPost, srv.URL+"/api/v1/auth/login", map[string]string{
		"email":    "u2@nexus.test",
		"password": "StrongPass123!",
	}, map[string]string{"X-Forwarded-For": "203.0.113.4"})
	if okResp.StatusCode != http.StatusOK {
		t.Fatalf("expected legitimate user login 200, got %d", okResp.StatusCode)
	}

	// 4. Advancing clock restores u1 temporary window (no permanent lockout)
	current = current.Add(16 * time.Minute)
	recoveredResp, _ := doJSON(t, client, http.MethodPost, srv.URL+"/api/v1/auth/login", map[string]string{
		"email":    "u1@nexus.test",
		"password": "StrongPass123!",
	}, map[string]string{"X-Forwarded-For": "203.0.113.5"})
	if recoveredResp.StatusCode != http.StatusOK {
		t.Fatalf("expected temporary rate limit on u1 to expire after 16m, got %d", recoveredResp.StatusCode)
	}
}

func TestCSRFOriginContentTypeAndLikeEscaping(t *testing.T) {
	db, srv := setupIntegrationServer(t)
	adminClient := createAdminAndLogin(t, db, srv.URL)

	// Seed two resources: one with literal "%" and "_" in name, one without.
	r1, _ := doJSON(t, adminClient, http.MethodPost, srv.URL+"/api/v1/resources", map[string]any{
		"name":     "100% Fiber_Bench",
		"category": "laboratory",
		"location": "Room 101",
		"capacity": 2,
	}, map[string]string{"Origin": "http://localhost:5174"})
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating resource with allowed Origin, got %d", r1.StatusCode)
	}
	r2, _ := doJSON(t, adminClient, http.MethodPost, srv.URL+"/api/v1/resources", map[string]any{
		"name":     "Standard Meeting Room",
		"category": "meeting-room",
		"location": "Room 202",
		"capacity": 8,
	}, nil)
	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating resource without Origin (CLI client), got %d", r2.StatusCode)
	}

	// 1. SQL LIKE wildcard escaping: search "100%" and "_" should match ONLY r1, not r2.
	searchPct, pctBody := doJSON(t, adminClient, http.MethodGet, srv.URL+"/api/v1/resources?search=100%25", nil, nil)
	if searchPct.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on search 100%%, got %d", searchPct.StatusCode)
	}
	var listParsed struct {
		Data []struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(pctBody, &listParsed); err != nil {
		t.Fatalf("unmarshal search: %v", err)
	}
	if len(listParsed.Data) != 1 || listParsed.Data[0].Name != "100% Fiber_Bench" {
		t.Fatalf("expected only '100%% Fiber_Bench' for literal %% search, got %+v", listParsed.Data)
	}

	searchUnder, underBody := doJSON(t, adminClient, http.MethodGet, srv.URL+"/api/v1/resources?search=_", nil, nil)
	if searchUnder.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on search _, got %d", searchUnder.StatusCode)
	}
	_ = json.Unmarshal(underBody, &listParsed)
	if len(listParsed.Data) != 1 || listParsed.Data[0].Name != "100% Fiber_Bench" {
		t.Fatalf("expected only '100%% Fiber_Bench' for literal _ search, got %+v", listParsed.Data)
	}

	// 2. CSRF checks: mismatched Origin and Sec-Fetch-Site: cross-site rejected with 403.
	badOriginResp, _ := doJSON(t, adminClient, http.MethodPost, srv.URL+"/api/v1/resources", map[string]any{
		"name":     "Evil Room",
		"category": "meeting-room",
	}, map[string]string{"Origin": "https://evil.example"})
	if badOriginResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for mismatched Origin, got %d", badOriginResp.StatusCode)
	}

	crossSiteResp, _ := doJSON(t, adminClient, http.MethodPost, srv.URL+"/api/v1/auth/logout", nil, map[string]string{
		"Sec-Fetch-Site": "cross-site",
	})
	if crossSiteResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Sec-Fetch-Site: cross-site, got %d", crossSiteResp.StatusCode)
	}

	sameSiteCookieNoOrigin, _ := doJSON(t, adminClient, http.MethodPost, srv.URL+"/api/v1/auth/logout", nil, map[string]string{
		"Sec-Fetch-Site": "same-site",
	})
	if sameSiteCookieNoOrigin.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Sec-Fetch-Site: same-site cookie request without Origin, got %d", sameSiteCookieNoOrigin.StatusCode)
	}

	// 3. Content-Type enforcement: text/plain JSON endpoint rejected with 415.
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/resources", bytes.NewReader([]byte(`{"name":"TextPlain","category":"lab"}`)))
	req.Header.Set("Content-Type", "text/plain")
	textResp, err := adminClient.Do(req)
	if err != nil {
		t.Fatalf("text/plain request err: %v", err)
	}
	_ = textResp.Body.Close()
	if textResp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415 for text/plain on JSON endpoint, got %d", textResp.StatusCode)
	}

	// 4. Bodyless logout succeeds without Content-Type: application/json when Origin is allowed.
	okLogout, _ := doJSON(t, adminClient, http.MethodPost, srv.URL+"/api/v1/auth/logout", nil, map[string]string{
		"Origin":         "http://localhost:5174",
		"Sec-Fetch-Site": "same-site",
	})
	if okLogout.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on allowed-origin logout without JSON body, got %d (%s)", okLogout.StatusCode, strings.TrimSpace(okLogout.Status))
	}
}

func TestForwardedHeaderRateLimitAuthenticatedAbuseAndCSP(t *testing.T) {
	ctx := t.Context()
	db, err := database.OpenMySQL(ctx, testDSN())
	if err != nil {
		t.Fatalf("open mysql: %v", err)
	}
	if err := database.RunMigrations(ctx, db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	resetDB(t, db)

	cidrs, err := httpapi.ParseTrustedProxyCIDRs("127.0.0.1/32,::1/128")
	if err != nil {
		t.Fatalf("parse cidrs: %v", err)
	}

	store := httpapi.NewMemoryRateLimiter(nil)
	authCfg := auth.AuthRateLimitConfig{
		Store: store,
		ProxyTrust: httpapi.ProxyTrustConfig{
			Enabled:      true,
			TrustedHops:  2,
			TrustedCIDRs: cidrs,
		},
		Window:          15 * time.Minute,
		RegisterIPMax:   2,
		LoginIPMax:      10,
		LoginAccountMax: 10,
	}
	apiCfg := APIRateLimitConfig{
		Store:                 store,
		Window:                1 * time.Minute,
		BookingWriteMax:       2,
		ResourceAdminWriteMax: 5,
		ReadHeavyMax:          2,
		GeneralReadMax:        20,
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewRouterWithOptions(db, RouterOptions{
		CorsOrigin:      "https://nexus-app.vercel.app",
		AppEnv:          "production",
		SessionTTLHours: 24,
		Logger:          logger,
		TrustProxy:      true,
		AuthRateLimit:   &authCfg,
		APIRateLimit:    &apiCfg,
	})
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(func() {
		srv.Close()
		_ = db.Close()
	})

	// 1. Verify production security headers & CSP on health endpoint
	healthResp, err := srv.Client().Get(srv.URL + "/api/v1/health")
	if err != nil {
		t.Fatalf("health get err: %v", err)
	}
	_ = healthResp.Body.Close()
	if csp := healthResp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") {
		t.Fatalf("expected strict CSP header, got %q", csp)
	}
	if xfo := healthResp.Header.Get("X-Frame-Options"); xfo != "DENY" {
		t.Fatalf("expected X-Frame-Options DENY, got %q", xfo)
	}

	// 2. Verify NewHTTPServer bounded timeouts
	httpSrv := NewHTTPServer(":8080", handler)
	if httpSrv.ReadHeaderTimeout != 5*time.Second || httpSrv.ReadTimeout != 10*time.Second || httpSrv.WriteTimeout != 15*time.Second || httpSrv.IdleTimeout != 60*time.Second {
		t.Fatalf("unexpected server timeouts: %+v", httpSrv)
	}

	newTLSJarClient := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		c := srv.Client()
		c.Jar = jar
		c.Timeout = 10 * time.Second
		return c
	}

	// 3. RFC 7239 Forwarded header spoofing & rate limiting over HTTP
	clientA := newTLSJarClient()
	for i, spoof := range []string{"1.1.1.1", "8.8.8.8"} {
		resp, _ := doJSON(t, clientA, http.MethodPost, srv.URL+"/api/v1/auth/register", map[string]string{
			"email":    "fwduser" + string(rune('a'+i)) + "@nexus.test",
			"name":     "Forwarded User",
			"password": "StrongPass123!",
		}, map[string]string{
			"Forwarded": `for=` + spoof + `, for=unknown, for="198.51.100.55:443", for=203.0.113.8`,
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("register %d expected 201, got %d", i+1, resp.StatusCode)
		}
	}
	blockedReg, _ := doJSON(t, clientA, http.MethodPost, srv.URL+"/api/v1/auth/register", map[string]string{
		"email":    "fwdblocked@nexus.test",
		"name":     "Forwarded Blocked",
		"password": "StrongPass123!",
	}, map[string]string{
		"Forwarded": `for=9.9.9.9, for=unknown, for=198.51.100.55, for=203.0.113.8`,
	})
	if blockedReg.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 3rd register from same Forwarded IP, got %d", blockedReg.StatusCode)
	}

	// 4. Authenticated endpoint rate limits (dashboard heavy read + booking writes) with Secure cookie
	clientB := newTLSJarClient()
	regB, _ := doJSON(t, clientB, http.MethodPost, srv.URL+"/api/v1/auth/register", map[string]string{
		"email":    "apiuser@nexus.test",
		"name":     "API User",
		"password": "StrongPass123!",
	}, map[string]string{
		"Forwarded": `for=198.51.100.56, for=203.0.113.8`,
	})
	if regB.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for distinct Forwarded IP, got %d", regB.StatusCode)
	}
	var hasSecureSessionCookie bool
	for _, c := range regB.Cookies() {
		if c.Name == auth.SessionCookieName && c.Secure && c.HttpOnly {
			hasSecureSessionCookie = true
		}
	}
	if !hasSecureSessionCookie {
		t.Fatalf("expected production session cookie to carry Secure and HttpOnly attributes")
	}

	for i := 0; i < 2; i++ {
		r, _ := doJSON(t, clientB, http.MethodGet, srv.URL+"/api/v1/dashboard/summary", nil, nil)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("dashboard hit %d expected 200, got %d", i+1, r.StatusCode)
		}
	}
	dashBlocked, _ := doJSON(t, clientB, http.MethodGet, srv.URL+"/api/v1/dashboard/summary", nil, nil)
	if dashBlocked.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 3rd dashboard summary hit, got %d", dashBlocked.StatusCode)
	}

	for i := 0; i < 2; i++ {
		r, _ := doJSON(t, clientB, http.MethodPost, srv.URL+"/api/v1/bookings", map[string]any{
			"resourceId": "missing-resource-id",
			"title":      "Burst Attempt",
			"startAt":    "2027-01-10T10:00:00Z",
			"endAt":      "2027-01-10T11:00:00Z",
		}, map[string]string{"Origin": "https://nexus-app.vercel.app"})
		if r.StatusCode != http.StatusNotFound {
			t.Fatalf("booking write hit %d expected 404, got %d", i+1, r.StatusCode)
		}
	}
	bookingBlocked, _ := doJSON(t, clientB, http.MethodPost, srv.URL+"/api/v1/bookings", map[string]any{
		"resourceId": "missing-resource-id",
		"title":      "Throttled Attempt",
		"startAt":    "2027-01-10T10:00:00Z",
		"endAt":      "2027-01-10T11:00:00Z",
	}, map[string]string{"Origin": "https://nexus-app.vercel.app"})
	if bookingBlocked.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 3rd booking write attempt, got %d", bookingBlocked.StatusCode)
	}
}
