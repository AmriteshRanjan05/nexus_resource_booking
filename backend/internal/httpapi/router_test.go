package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/database"
)

func testDSN() string {
	if v := os.Getenv("TEST_DB_DSN"); v != "" {
		return v
	}
	return "nexus:nexus_dev_password@tcp(127.0.0.1:3307)/nexus_test?parseTime=true&loc=UTC&multiStatements=true"
}

func TestHealthAndNotFoundWithRealMySQL(t *testing.T) {
	ctx := context.Background()
	db, err := database.OpenMySQL(ctx, testDSN())
	if err != nil {
		t.Fatalf("failed to connect to nexus_test MySQL: %v", err)
	}
	defer db.Close()

	if err := database.RunMigrations(ctx, db); err != nil {
		t.Fatalf("failed to run migrations: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewRouter(db, "http://localhost:5174", logger)

	t.Run("GET /api/v1/health returns 200 and database up", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("X-Request-ID") == "" {
			t.Fatalf("expected X-Request-ID header")
		}

		var body struct {
			Data struct {
				Status   string `json:"status"`
				Service  string `json:"service"`
				Database string `json:"database"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("invalid json: %v", err)
		}
		if body.Data.Status != "ok" || body.Data.Service != "nexus-api" || body.Data.Database != "up" {
			t.Fatalf("unexpected payload: %+v", body.Data)
		}
	})

	t.Run("unknown route returns structured 404 JSON", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/does-not-exist", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}

		var body struct {
			Error APIError `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("invalid json: %v", err)
		}
		if body.Error.Code != "NOT_FOUND" {
			t.Fatalf("expected NOT_FOUND, got %s", body.Error.Code)
		}
	})
}
