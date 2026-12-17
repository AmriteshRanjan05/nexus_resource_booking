package app

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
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
