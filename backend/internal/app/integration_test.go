package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/auth"
	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/database"
	"github.com/google/uuid"
)

func testDSN() string {
	if v := os.Getenv("TEST_DB_DSN"); v != "" {
		return v
	}
	return "nexus:nexus_dev_password@tcp(127.0.0.1:3307)/nexus_test?parseTime=true&loc=UTC&multiStatements=true"
}

func setupIntegrationServer(t *testing.T) (*sql.DB, *httptest.Server) {
	t.Helper()
	ctx := context.Background()
	db, err := database.OpenMySQL(ctx, testDSN())
	if err != nil {
		t.Fatalf("open mysql: %v", err)
	}
	if err := database.RunMigrations(ctx, db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	resetDB(t, db)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewRouter(db, "http://localhost:5174", "test", 24, logger)
	srv := httptest.NewServer(handler)
	t.Cleanup(func() {
		srv.Close()
		_ = db.Close()
	})
	return db, srv
}

func resetDB(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, stmt := range []string{
		"DELETE FROM booking_audit_logs",
		"DELETE FROM bookings",
		"DELETE FROM resource_availability_windows",
		"DELETE FROM resources",
		"DELETE FROM sessions",
		"DELETE FROM users",
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("resetDB %s: %v", stmt, err)
		}
	}
}

func newCookieClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar: %v", err)
	}
	return &http.Client{Jar: jar, Timeout: 10 * time.Second}
}

func doJSON(t *testing.T, client *http.Client, method, url string, payload any, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("http do %s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, respBytes
}

func createAdminAndLogin(t *testing.T, db *sql.DB, baseURL string) *http.Client {
	t.Helper()
	hash, err := auth.HashPassword("AdminPass123!")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	now := time.Now().UTC()
	_, err = db.Exec(
		`INSERT INTO users (id, email, name, password_hash, role, created_at, updated_at)
		 VALUES (?, 'admin@nexus.test', 'Admin User', ?, 'admin', ?, ?)`,
		uuid.NewString(), hash, now, now,
	)
	if err != nil {
		t.Fatalf("insert admin: %v", err)
	}

	client := newCookieClient(t)
	resp, body := doJSON(t, client, http.MethodPost, baseURL+"/api/v1/auth/login", map[string]string{
		"email":    "admin@nexus.test",
		"password": "AdminPass123!",
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin login status = %d (%s)", resp.StatusCode, string(body))
	}
	return client
}

func registerAndLoginMember(t *testing.T, baseURL, email, name string) *http.Client {
	t.Helper()
	client := newCookieClient(t)
	resp, body := doJSON(t, client, http.MethodPost, baseURL+"/api/v1/auth/register", map[string]string{
		"email":    email,
		"name":     name,
		"password": "MemberPass123!",
	}, nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("member register %s status = %d (%s)", email, resp.StatusCode, string(body))
	}
	return client
}

func TestAuthResourcesBookingsAndIdempotency(t *testing.T) {
	db, srv := setupIntegrationServer(t)
	adminClient := createAdminAndLogin(t, db, srv.URL)
	memberAClient := registerAndLoginMember(t, srv.URL, "a@nexus.test", "Member A")
	memberBClient := registerAndLoginMember(t, srv.URL, "b@nexus.test", "Member B")

	// Member cannot create resources (403)
	resForbidden, _ := doJSON(t, memberAClient, http.MethodPost, srv.URL+"/api/v1/resources", map[string]any{
		"name":     "Unauthorized Room",
		"category": "Meeting Room",
	}, nil)
	if resForbidden.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for member resource create, got %d", resForbidden.StatusCode)
	}

	// Admin creates an active resource available Mondays 08:00..18:00 UTC
	resCreated, body := doJSON(t, adminClient, http.MethodPost, srv.URL+"/api/v1/resources", map[string]any{
		"name":     "Lab Node Cluster",
		"category": "Laboratory",
		"location": "Room 301",
		"capacity": 4,
		"timezone": "UTC",
		"availabilityWindows": []map[string]int{
			{"dayOfWeek": 1, "startMinute": 480, "endMinute": 1080},
		},
	}, nil)
	if resCreated.StatusCode != http.StatusCreated {
		t.Fatalf("create resource status = %d (%s)", resCreated.StatusCode, string(body))
	}
	var resResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(body, &resResp)
	resourceID := resResp.Data.ID

	// Invalid interval startAt >= endAt -> 400
	badInterval, _ := doJSON(t, memberAClient, http.MethodPost, srv.URL+"/api/v1/bookings", map[string]string{
		"resourceId": resourceID,
		"title":      "Reversed Time",
		"startAt":    "2026-12-21T11:00:00Z",
		"endAt":      "2026-12-21T10:00:00Z",
	}, nil)
	if badInterval.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for reversed interval, got %d", badInterval.StatusCode)
	}

	// Outside availability window -> 409 OUTSIDE_AVAILABILITY
	outsideResp, _ := doJSON(t, memberAClient, http.MethodPost, srv.URL+"/api/v1/bookings", map[string]string{
		"resourceId": resourceID,
		"title":      "Too Early",
		"startAt":    "2026-12-21T06:00:00Z",
		"endAt":      "2026-12-21T07:00:00Z",
	}, nil)
	if outsideResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 outside availability, got %d", outsideResp.StatusCode)
	}

	// Book [10:00, 11:00) with Idempotency-Key -> 201 Created
	book1Resp, book1Body := doJSON(t, memberAClient, http.MethodPost, srv.URL+"/api/v1/bookings", map[string]string{
		"resourceId": resourceID,
		"title":      "Benchmark Run 1",
		"startAt":    "2026-12-21T10:00:00Z",
		"endAt":      "2026-12-21T11:00:00Z",
	}, map[string]string{"Idempotency-Key": "key-run-1"})
	if book1Resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for first booking, got %d (%s)", book1Resp.StatusCode, string(book1Body))
	}
	var b1Parsed struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(book1Body, &b1Parsed)
	booking1ID := b1Parsed.Data.ID

	// Idempotent replay with same key + same payload -> 200 OK with same ID
	replayResp, replayBody := doJSON(t, memberAClient, http.MethodPost, srv.URL+"/api/v1/bookings", map[string]string{
		"resourceId": resourceID,
		"title":      "Benchmark Run 1",
		"startAt":    "2026-12-21T10:00:00Z",
		"endAt":      "2026-12-21T11:00:00Z",
	}, map[string]string{"Idempotency-Key": "key-run-1"})
	if replayResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on idempotent replay, got %d (%s)", replayResp.StatusCode, string(replayBody))
	}
	var replayParsed struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(replayBody, &replayParsed)
	if replayParsed.Data.ID != booking1ID {
		t.Fatalf("idempotent replay ID mismatch: got %s want %s", replayParsed.Data.ID, booking1ID)
	}

	// Reusing Idempotency-Key with different payload -> 409 IDEMPOTENCY_CONFLICT
	idempConflict, _ := doJSON(t, memberAClient, http.MethodPost, srv.URL+"/api/v1/bookings", map[string]string{
		"resourceId": resourceID,
		"title":      "Different Payload",
		"startAt":    "2026-12-21T12:00:00Z",
		"endAt":      "2026-12-21T13:00:00Z",
	}, map[string]string{"Idempotency-Key": "key-run-1"})
	if idempConflict.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on idempotency mismatch, got %d", idempConflict.StatusCode)
	}

	// Adjacent non-overlapping [11:00, 12:00) -> 201 Created
	adjResp, adjBody := doJSON(t, memberBClient, http.MethodPost, srv.URL+"/api/v1/bookings", map[string]string{
		"resourceId": resourceID,
		"title":      "Adjacent Slot",
		"startAt":    "2026-12-21T11:00:00Z",
		"endAt":      "2026-12-21T12:00:00Z",
	}, nil)
	if adjResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for adjacent slot, got %d (%s)", adjResp.StatusCode, string(adjBody))
	}

	// Overlapping [10:30, 11:30) -> 409 BOOKING_CONFLICT
	overlapResp, _ := doJSON(t, memberBClient, http.MethodPost, srv.URL+"/api/v1/bookings", map[string]string{
		"resourceId": resourceID,
		"title":      "Overlapping Attempt",
		"startAt":    "2026-12-21T10:30:00Z",
		"endAt":      "2026-12-21T11:30:00Z",
	}, nil)
	if overlapResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 for overlapping booking, got %d", overlapResp.StatusCode)
	}

	// Member B cannot read or cancel Member A's booking (403)
	getForbidden, _ := doJSON(t, memberBClient, http.MethodGet, srv.URL+"/api/v1/bookings/"+booking1ID, nil, nil)
	if getForbidden.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 reading another user's booking, got %d", getForbidden.StatusCode)
	}
	cancelForbidden, _ := doJSON(t, memberBClient, http.MethodPost, srv.URL+"/api/v1/bookings/"+booking1ID+"/cancel", nil, nil)
	if cancelForbidden.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 cancelling another user's booking, got %d", cancelForbidden.StatusCode)
	}

	// Member A cancels booking1 -> frees [10:00, 11:00)
	cancelOK, _ := doJSON(t, memberAClient, http.MethodPost, srv.URL+"/api/v1/bookings/"+booking1ID+"/cancel", nil, nil)
	if cancelOK.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 cancelling own booking, got %d", cancelOK.StatusCode)
	}

	// Member B can now reserve [10:00, 11:00)
	rebookOK, rebookBody := doJSON(t, memberBClient, http.MethodPost, srv.URL+"/api/v1/bookings", map[string]string{
		"resourceId": resourceID,
		"title":      "Reclaimed Slot",
		"startAt":    "2026-12-21T10:00:00Z",
		"endAt":      "2026-12-21T11:00:00Z",
	}, nil)
	if rebookOK.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 rebooking cancelled slot, got %d (%s)", rebookOK.StatusCode, string(rebookBody))
	}

	// Deactivate resource -> new bookings rejected 409
	deactResp, _ := doJSON(t, adminClient, http.MethodPatch, srv.URL+"/api/v1/resources/"+resourceID, map[string]any{
		"isActive": false,
	}, nil)
	if deactResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 deactivating resource, got %d", deactResp.StatusCode)
	}
	inactiveBook, _ := doJSON(t, memberAClient, http.MethodPost, srv.URL+"/api/v1/bookings", map[string]string{
		"resourceId": resourceID,
		"title":      "Blocked By Inactive",
		"startAt":    "2026-12-21T15:00:00Z",
		"endAt":      "2026-12-21T16:00:00Z",
	}, nil)
	if inactiveBook.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 booking inactive resource, got %d", inactiveBook.StatusCode)
	}
}

func TestConcurrentOverlappingBookingsRealMySQL(t *testing.T) {
	db, srv := setupIntegrationServer(t)
	adminClient := createAdminAndLogin(t, db, srv.URL)

	// Create resource open Mondays 08:00..20:00 UTC
	resResp, resBody := doJSON(t, adminClient, http.MethodPost, srv.URL+"/api/v1/resources", map[string]any{
		"name":     "Concurrency Stress Room",
		"category": "Meeting Room",
		"timezone": "UTC",
		"availabilityWindows": []map[string]int{
			{"dayOfWeek": 1, "startMinute": 480, "endMinute": 1200},
		},
	}, nil)
	if resResp.StatusCode != http.StatusCreated {
		t.Fatalf("create resource: %d (%s)", resResp.StatusCode, string(resBody))
	}
	var parsed struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(resBody, &parsed)
	resourceID := parsed.Data.ID

	const racers = 20
	clients := make([]*http.Client, racers)
	for i := 0; i < racers; i++ {
		clients[i] = registerAndLoginMember(
			t,
			srv.URL,
			fmt.Sprintf("racer-%d@nexus.test", i),
			fmt.Sprintf("Racer %d", i),
		)
	}

	// Phase A: 20 simultaneous goroutines compete for overlapping [14:00, 15:00)
	startGate := make(chan struct{})
	var wg sync.WaitGroup
	statuses := make([]int, racers)

	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startGate
			resp, _ := doJSON(t, clients[idx], http.MethodPost, srv.URL+"/api/v1/bookings", map[string]string{
				"resourceId": resourceID,
				"title":      fmt.Sprintf("Concurrent Request %d", idx),
				"startAt":    "2026-12-21T14:00:00Z",
				"endAt":      "2026-12-21T15:00:00Z",
			}, nil)
			statuses[idx] = resp.StatusCode
		}(i)
	}

	close(startGate)
	wg.Wait()

	createdCount := 0
	conflictCount := 0
	for _, code := range statuses {
		switch code {
		case http.StatusCreated:
			createdCount++
		case http.StatusConflict:
			conflictCount++
		default:
			t.Fatalf("unexpected HTTP status during concurrency test: %d", code)
		}
	}

	t.Logf("Overlapping concurrency result (%d goroutines): 201 Created=%d, 409 Conflict=%d", racers, createdCount, conflictCount)

	if createdCount != 1 || conflictCount != racers-1 {
		t.Fatalf("expected exactly 1 created and %d conflicts, got created=%d conflicts=%d", racers-1, createdCount, conflictCount)
	}

	var dbActiveCount int
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM bookings WHERE resource_id = ? AND status = 'confirmed'`,
		resourceID,
	).Scan(&dbActiveCount); err != nil {
		t.Fatalf("query db count: %v", err)
	}
	if dbActiveCount != 1 {
		t.Fatalf("expected 1 confirmed row in MySQL, got %d", dbActiveCount)
	}

	// Phase B: 10 simultaneous goroutines booking 10 non-overlapping 30-min slots (08:00..13:00) all succeed
	const nonOverlapCount = 10
	gate2 := make(chan struct{})
	var wg2 sync.WaitGroup
	statuses2 := make([]int, nonOverlapCount)

	for i := 0; i < nonOverlapCount; i++ {
		wg2.Add(1)
		go func(idx int) {
			defer wg2.Done()
			slotStart := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC).Add(time.Duration(idx*30) * time.Minute)
			slotEnd := slotStart.Add(30 * time.Minute)
			<-gate2
			resp, _ := doJSON(t, clients[idx], http.MethodPost, srv.URL+"/api/v1/bookings", map[string]string{
				"resourceId": resourceID,
				"title":      fmt.Sprintf("Non-Overlapping %d", idx),
				"startAt":    slotStart.Format(time.RFC3339),
				"endAt":      slotEnd.Format(time.RFC3339),
			}, nil)
			statuses2[idx] = resp.StatusCode
		}(i)
	}

	close(gate2)
	wg2.Wait()

	for i, code := range statuses2 {
		if code != http.StatusCreated {
			t.Fatalf("non-overlapping request %d expected 201, got %d", i, code)
		}
	}

	if err := db.QueryRow(
		`SELECT COUNT(*) FROM bookings WHERE resource_id = ? AND status = 'confirmed'`,
		resourceID,
	).Scan(&dbActiveCount); err != nil {
		t.Fatalf("query db count after non-overlapping batch: %v", err)
	}
	if dbActiveCount != 1+nonOverlapCount {
		t.Fatalf("expected %d total confirmed rows in MySQL, got %d", 1+nonOverlapCount, dbActiveCount)
	}
}

func TestLifecycleAvailabilityDashboardAndRollbackRealMySQL(t *testing.T) {
	db, srv := setupIntegrationServer(t)
	adminClient := createAdminAndLogin(t, db, srv.URL)
	memberClient := registerAndLoginMember(t, srv.URL, "lifecycle-member@nexus.test", "Lifecycle Member")
	otherMemberClient := registerAndLoginMember(t, srv.URL, "lifecycle-other@nexus.test", "Other Member")

	// Auth /me verification
	meResp, meBody := doJSON(t, memberClient, http.MethodGet, srv.URL+"/api/v1/auth/me", nil, nil)
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /auth/me status = %d (%s)", meResp.StatusCode, string(meBody))
	}

	// Admin creates a resource open Mondays 08:00..18:00 UTC
	resResp, resBody := doJSON(t, adminClient, http.MethodPost, srv.URL+"/api/v1/resources", map[string]any{
		"name":     "Audit Room B",
		"category": "Meeting Room",
		"timezone": "UTC",
		"availabilityWindows": []map[string]int{
			{"dayOfWeek": 1, "startMinute": 480, "endMinute": 1080},
		},
	}, nil)
	if resResp.StatusCode != http.StatusCreated {
		t.Fatalf("create resource status = %d (%s)", resResp.StatusCode, string(resBody))
	}
	var resParsed struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(resBody, &resParsed)
	resourceID := resParsed.Data.ID

	// GET resource detail + availability window lookup
	getRes, _ := doJSON(t, memberClient, http.MethodGet, srv.URL+"/api/v1/resources/"+resourceID, nil, nil)
	if getRes.StatusCode != http.StatusOK {
		t.Fatalf("GET /resources/{id} status = %d", getRes.StatusCode)
	}
	availResp, availBody := doJSON(t, memberClient, http.MethodGet, srv.URL+"/api/v1/resources/"+resourceID+"/availability?from=2026-12-21T00:00:00Z&to=2026-12-22T00:00:00Z", nil, nil)
	if availResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /resources/{id}/availability status = %d (%s)", availResp.StatusCode, string(availBody))
	}

	// Member creates a valid booking -> 201 Created
	bookResp, bookBody := doJSON(t, memberClient, http.MethodPost, srv.URL+"/api/v1/bookings", map[string]string{
		"resourceId": resourceID,
		"title":      "Architecture Sync",
		"startAt":    "2026-12-21T09:00:00Z",
		"endAt":      "2026-12-21T10:00:00Z",
	}, nil)
	if bookResp.StatusCode != http.StatusCreated {
		t.Fatalf("create booking status = %d (%s)", bookResp.StatusCode, string(bookBody))
	}
	var bookParsed struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(bookBody, &bookParsed)
	bookingID := bookParsed.Data.ID

	// Failed overlapping booking rolls back cleanly: 0 extra bookings and 0 extra audit rows
	conflictResp, _ := doJSON(t, otherMemberClient, http.MethodPost, srv.URL+"/api/v1/bookings", map[string]string{
		"resourceId": resourceID,
		"title":      "Rollback Trigger",
		"startAt":    "2026-12-21T09:30:00Z",
		"endAt":      "2026-12-21T10:30:00Z",
	}, nil)
	if conflictResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 conflict, got %d", conflictResp.StatusCode)
	}
	var totalBookings, totalAuditRows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM bookings WHERE resource_id = ?`, resourceID).Scan(&totalBookings); err != nil {
		t.Fatalf("count bookings: %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM booking_audit_logs WHERE booking_id = ?`, bookingID).Scan(&totalAuditRows); err != nil {
		t.Fatalf("count audit events: %v", err)
	}
	if totalBookings != 1 || totalAuditRows != 1 {
		t.Fatalf("rollback invariant failed: bookings=%d auditEvents=%d", totalBookings, totalAuditRows)
	}

	// List bookings scoped for member vs otherMember + dashboard summary
	listMemberResp, listMemberBody := doJSON(t, memberClient, http.MethodGet, srv.URL+"/api/v1/bookings?page=1&limit=10", nil, nil)
	if listMemberResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /bookings (member) status = %d (%s)", listMemberResp.StatusCode, string(listMemberBody))
	}
	var listParsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(listMemberBody, &listParsed)
	if len(listParsed.Data) != 1 || listParsed.Data[0].ID != bookingID {
		t.Fatalf("member should see own booking %s, got %+v", bookingID, listParsed.Data)
	}

	listOtherResp, listOtherBody := doJSON(t, otherMemberClient, http.MethodGet, srv.URL+"/api/v1/bookings?page=1&limit=10", nil, nil)
	if listOtherResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /bookings (other) status = %d", listOtherResp.StatusCode)
	}
	var otherParsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(listOtherBody, &otherParsed)
	if len(otherParsed.Data) != 0 {
		t.Fatalf("other member should not see member's bookings, got %+v", otherParsed.Data)
	}

	dashResp, dashBody := doJSON(t, adminClient, http.MethodGet, srv.URL+"/api/v1/dashboard/summary", nil, nil)
	if dashResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /dashboard/summary status = %d (%s)", dashResp.StatusCode, string(dashBody))
	}

	// Admin cancels member's booking (200), then repeat cancel fails with 409 ALREADY_CANCELLED
	adminCancel, adminCancelBody := doJSON(t, adminClient, http.MethodPost, srv.URL+"/api/v1/bookings/"+bookingID+"/cancel", nil, nil)
	if adminCancel.StatusCode != http.StatusOK {
		t.Fatalf("admin cancel status = %d (%s)", adminCancel.StatusCode, string(adminCancelBody))
	}
	doubleCancel, _ := doJSON(t, adminClient, http.MethodPost, srv.URL+"/api/v1/bookings/"+bookingID+"/cancel", nil, nil)
	if doubleCancel.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on double cancel, got %d", doubleCancel.StatusCode)
	}

	var cancelAuditRows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM booking_audit_logs WHERE booking_id = ?`, bookingID).Scan(&cancelAuditRows); err != nil {
		t.Fatalf("count audit events after cancel: %v", err)
	}
	if cancelAuditRows != 2 {
		t.Fatalf("expected 2 audit events (created + cancelled), got %d", cancelAuditRows)
	}
}
