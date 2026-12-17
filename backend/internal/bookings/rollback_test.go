package bookings

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/auth"
	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/database"
	"github.com/google/uuid"
)

func testMySQLDSN() string {
	if v := os.Getenv("TEST_DB_DSN"); v != "" {
		return v
	}
	return "nexus:nexus_dev_password@tcp(127.0.0.1:3307)/nexus_test?parseTime=true&loc=UTC&multiStatements=true"
}

func TestBookingRollbackOnMidTransactionFailure(t *testing.T) {
	ctx := context.Background()
	db, err := database.OpenMySQL(ctx, testMySQLDSN())
	if err != nil {
		t.Fatalf("open mysql: %v", err)
	}
	defer db.Close()

	if err := database.RunMigrations(ctx, db); err != nil {
		t.Fatalf("migrations: %v", err)
	}

	// Clean core tables
	for _, q := range []string{
		"DELETE FROM booking_audit_logs",
		"DELETE FROM bookings",
		"DELETE FROM resource_availability_windows",
		"DELETE FROM resources",
		"DELETE FROM sessions",
		"DELETE FROM users",
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("cleanup %s: %v", q, err)
		}
	}

	userID := uuid.NewString()
	resID := uuid.NewString()
	now := time.Now().UTC()
	if _, err := db.ExecContext(ctx,
		`INSERT INTO users (id, email, name, password_hash, role, created_at, updated_at) VALUES (?, 'rollback@test.dev', 'Rollback User', 'hash', 'admin', ?, ?)`,
		userID, now, now,
	); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO resources (id, name, category, description, location, capacity, timezone, is_active, created_by, created_at, updated_at)
		 VALUES (?, 'Lab Rig', 'Lab', '', 'Room 1', 1, 'UTC', TRUE, ?, ?, ?)`,
		resID, userID, now, now,
	); err != nil {
		t.Fatalf("insert resource: %v", err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO resource_availability_windows (id, resource_id, day_of_week, start_minute, end_minute)
		 VALUES (?, ?, 1, 0, 1440)`,
		uuid.NewString(), resID,
	); err != nil {
		t.Fatalf("insert window: %v", err)
	}

	svc := NewService(db)
	simulatedErr := errors.New("simulated database fault before commit")
	svc.afterInsertHook = func(_ context.Context, _ *sql.Tx) error {
		return simulatedErr
	}

	_, _, err = svc.Create(ctx, auth.AuthUser{ID: userID, Name: "Rollback User", Role: "admin"}, CreateBookingInput{
		ResourceID: resID,
		Title:      "Should Rollback",
		StartAt:    "2026-12-21T10:00:00Z",
		EndAt:      "2026-12-21T11:00:00Z",
	}, "rollback-key")
	if !errors.Is(err, simulatedErr) {
		t.Fatalf("expected simulated error, got %v", err)
	}

	var bookingsCount, auditCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM bookings`).Scan(&bookingsCount); err != nil {
		t.Fatalf("count bookings: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM booking_audit_logs`).Scan(&auditCount); err != nil {
		t.Fatalf("count audit: %v", err)
	}
	if bookingsCount != 0 || auditCount != 0 {
		t.Fatalf("expected full rollback (0 rows), got bookings=%d audit=%d", bookingsCount, auditCount)
	}
}
