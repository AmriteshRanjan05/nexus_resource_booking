package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func SeedDemo(ctx context.Context, db *sql.DB) error {
	isProd := strings.EqualFold(strings.TrimSpace(os.Getenv("APP_ENV")), "production")
	if isProd && strings.TrimSpace(os.Getenv("ALLOW_DEMO_SEED")) != "true" {
		return fmt.Errorf("refusing to seed demo credentials in production without ALLOW_DEMO_SEED=true")
	}

	demoPass := strings.TrimSpace(os.Getenv("SEED_DEMO_PASSWORD"))
	if isProd && len(demoPass) < 12 {
		return fmt.Errorf("SEED_DEMO_PASSWORD (>= 12 chars) must be explicitly set when seeding in production")
	}
	if demoPass == "" {
		demoPass = "ChangeMe-123!"
	}
	hashBytes, err := bcrypt.GenerateFromPassword([]byte(demoPass), 10)
	if err != nil {
		return err
	}
	hash := string(hashBytes)
	now := time.Now().UTC()

	users := []struct {
		email string
		name  string
		role  string
	}{
		{"admin@nexus.dev", "Amritesh Admin", "admin"},
		{"member@nexus.dev", "Priya Member", "member"},
		{"alex@nexus.dev", "Alex Researcher", "member"},
	}

	userIDs := make(map[string]string)
	for _, u := range users {
		var existingID string
		err := db.QueryRowContext(ctx, `SELECT id FROM users WHERE email = ?`, u.email).Scan(&existingID)
		if err == sql.ErrNoRows {
			id := uuid.NewString()
			_, err = db.ExecContext(ctx,
				`INSERT INTO users (id, email, name, password_hash, role, created_at, updated_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?)`,
				id, u.email, u.name, hash, u.role, now, now,
			)
			if err != nil {
				return err
			}
			existingID = id
		} else if err != nil {
			return err
		}
		userIDs[u.email] = existingID
	}

	adminID := userIDs["admin@nexus.dev"]
	memberID := userIDs["member@nexus.dev"]

	seedResources := []struct {
		name     string
		category string
		desc     string
		location string
		capacity int
	}{
		{"Conference Room Atlas", "Meeting Room", "12-seat executive room with 4K display and whiteboard", "Floor 3 · North Wing", 12},
		{"Distributed Systems Lab Bench", "Laboratory", "4-node hardware cluster for benchmarking and fault tests", "Lab Block B · Room 204", 4},
		{"EV Fleet Van #4", "Vehicle", "Electric cargo & field operations vehicle", "Basement Parking Bay 12", 2},
		{"4K Cinema Camera Kit", "Equipment", "Mirrorless cinema body, 24-70mm lens, tripod, wireless audio", "Media Locker C2", 1},
	}

	resourceIDs := make(map[string]string)
	for _, r := range seedResources {
		var existingID string
		err := db.QueryRowContext(ctx, `SELECT id FROM resources WHERE name = ?`, r.name).Scan(&existingID)
		if err == sql.ErrNoRows {
			id := uuid.NewString()
			_, err = db.ExecContext(ctx,
				`INSERT INTO resources (id, name, category, description, location, capacity, timezone, is_active, created_by, created_at, updated_at)
				 VALUES (?, ?, ?, ?, ?, ?, 'UTC', TRUE, ?, ?, ?)`,
				id, r.name, r.category, r.desc, r.location, r.capacity, adminID, now, now,
			)
			if err != nil {
				return err
			}
			for day := 0; day <= 6; day++ {
				_, err = db.ExecContext(ctx,
					`INSERT INTO resource_availability_windows (id, resource_id, day_of_week, start_minute, end_minute)
					 VALUES (?, ?, ?, ?, ?)`,
					uuid.NewString(), id, day, 6*60, 22*60,
				)
				if err != nil {
					return err
				}
			}
			existingID = id
		} else if err != nil {
			return err
		}
		resourceIDs[r.name] = existingID
	}

	var bookingCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM bookings`).Scan(&bookingCount); err != nil {
		return err
	}
	if bookingCount == 0 {
		tomorrow := now.AddDate(0, 0, 1).Truncate(24 * time.Hour)
		s1 := tomorrow.Add(10 * time.Hour)
		e1 := tomorrow.Add(11 * time.Hour)
		b1 := uuid.NewString()

		_, err = db.ExecContext(ctx,
			`INSERT INTO bookings (id, resource_id, user_id, title, notes, start_at, end_at, status, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, 'confirmed', ?, ?)`,
			b1, resourceIDs["Conference Room Atlas"], memberID, "Architecture Design Review", "Q1 scalability planning", s1, e1, now, now,
		)
		if err != nil {
			return err
		}
		details, _ := json.Marshal(map[string]string{"title": "Architecture Design Review"})
		_, err = db.ExecContext(ctx,
			`INSERT INTO booking_audit_logs (id, booking_id, actor_id, action, details, created_at)
			 VALUES (?, ?, ?, 'CONFIRMED', ?, ?)`,
			uuid.NewString(), b1, memberID, string(details), now,
		)
		if err != nil {
			return err
		}
	}

	return nil
}
