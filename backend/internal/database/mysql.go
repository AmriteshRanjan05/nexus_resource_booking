package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/AmriteshRanjan05/nexus_resource_booking/migrations"
	_ "github.com/go-sql-driver/mysql"
)

const (
	DefaultMigrationLockName    = "nexus_schema_migrations"
	DefaultMigrationLockTimeout = 15 * time.Second
)

var ErrMigrationLockTimeout = errors.New("timed out waiting for migration advisory lock")

func OpenMySQL(ctx context.Context, dsn string) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping mysql: %w", err)
	}

	return db, nil
}

func RunMigrations(ctx context.Context, db *sql.DB) error {
	return RunMigrationsWithLock(ctx, db, DefaultMigrationLockName, DefaultMigrationLockTimeout)
}

func RunMigrationsWithLock(ctx context.Context, db *sql.DB, lockName string, lockTimeout time.Duration) error {
	return runMigrationsWithLockAndHook(ctx, db, lockName, lockTimeout, nil)
}

func runMigrationsWithLockAndHook(
	ctx context.Context,
	db *sql.DB,
	lockName string,
	lockTimeout time.Duration,
	beforeMigrationApply func(ctx context.Context, conn *sql.Conn) error,
) error {
	if strings.TrimSpace(lockName) == "" {
		return fmt.Errorf("migration lock name must not be empty")
	}
	if lockTimeout < 0 {
		return fmt.Errorf("migration lock timeout must be non-negative")
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire dedicated migration connection: %w", err)
	}
	defer conn.Close()

	timeoutSeconds := int(math.Ceil(lockTimeout.Seconds()))
	var acquired sql.NullInt64
	if err := conn.QueryRowContext(
		ctx,
		"SELECT GET_LOCK(?, ?)",
		lockName,
		timeoutSeconds,
	).Scan(&acquired); err != nil {
		return fmt.Errorf("acquire migration advisory lock %q: %w", lockName, err)
	}
	if !acquired.Valid || acquired.Int64 != 1 {
		return fmt.Errorf("%w: lock=%s timeout=%s", ErrMigrationLockTimeout, lockName, lockTimeout)
	}

	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var released sql.NullInt64
		_ = conn.QueryRowContext(releaseCtx, "SELECT RELEASE_LOCK(?)", lockName).Scan(&released)
	}()

	const createTableSQL = `
CREATE TABLE IF NOT EXISTS schema_migrations (
  version VARCHAR(255) PRIMARY KEY,
  applied_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`

	if _, err := conn.ExecContext(ctx, createTableSQL); err != nil {
		return fmt.Errorf("ensure schema_migrations table: %w", err)
	}

	if beforeMigrationApply != nil {
		if err := beforeMigrationApply(ctx, conn); err != nil {
			return err
		}
	}

	entries, err := fs.ReadDir(migrations.Files, ".")
	if err != nil {
		return fmt.Errorf("read embedded migrations: %w", err)
	}

	var upFiles []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".up.sql") {
			upFiles = append(upFiles, entry.Name())
		}
	}
	sort.Strings(upFiles)

	for _, name := range upFiles {
		var alreadyApplied int
		err := conn.QueryRowContext(
			ctx,
			"SELECT COUNT(*) FROM schema_migrations WHERE version = ?",
			name,
		).Scan(&alreadyApplied)
		if err != nil {
			return fmt.Errorf("check migration %s: %w", name, err)
		}
		if alreadyApplied > 0 {
			continue
		}

		sqlBytes, err := migrations.Files.ReadFile(name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}

		if _, err := conn.ExecContext(ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("execute migration %s: %w", name, err)
		}

		if _, err := conn.ExecContext(
			ctx,
			"INSERT INTO schema_migrations (version) VALUES (?)",
			name,
		); err != nil {
			return fmt.Errorf("record migration %s: %w", name, err)
		}
	}

	return nil
}
