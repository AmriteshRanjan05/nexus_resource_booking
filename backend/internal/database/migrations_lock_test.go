package database

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"sync"
	"testing"
	"time"
)

func testMySQLDSN() string {
	if v := os.Getenv("TEST_DB_DSN"); v != "" {
		return v
	}
	return "nexus:nexus_dev_password@tcp(127.0.0.1:3307)/nexus_test?parseTime=true&loc=UTC&multiStatements=true"
}

func assertLockFree(t *testing.T, db *sql.DB, lockName string) {
	t.Helper()
	var isFree sql.NullInt64
	if err := db.QueryRow(`SELECT IS_FREE_LOCK(?)`, lockName).Scan(&isFree); err != nil {
		t.Fatalf("query IS_FREE_LOCK(%s): %v", lockName, err)
	}
	if !isFree.Valid || isFree.Int64 != 1 {
		t.Fatalf("expected advisory lock %q to be free (1), got %+v", lockName, isFree)
	}
}

func TestRunMigrationsWithLockContentionAndReleaseRealMySQL(t *testing.T) {
	ctx := context.Background()
	db, err := OpenMySQL(ctx, testMySQLDSN())
	if err != nil {
		t.Fatalf("open mysql: %v", err)
	}
	defer db.Close()

	const lockName = "nexus_test_lock_contention"

	// Hold advisory lock on an independent session connection.
	holderConn, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("holder conn: %v", err)
	}
	var got sql.NullInt64
	if err := holderConn.QueryRowContext(ctx, `SELECT GET_LOCK(?, 0)`, lockName).Scan(&got); err != nil || got.Int64 != 1 {
		_ = holderConn.Close()
		t.Fatalf("holder GET_LOCK failed: got=%+v err=%v", got, err)
	}

	// Competing migration attempt must time out cleanly with ErrMigrationLockTimeout.
	migErr := RunMigrationsWithLock(ctx, db, lockName, 1*time.Second)
	if !errors.Is(migErr, ErrMigrationLockTimeout) {
		_ = holderConn.Close()
		t.Fatalf("expected ErrMigrationLockTimeout while lock held, got %v", migErr)
	}

	// Release holder lock cleanly on the same connection.
	var rel sql.NullInt64
	if err := holderConn.QueryRowContext(ctx, `SELECT RELEASE_LOCK(?)`, lockName).Scan(&rel); err != nil || rel.Int64 != 1 {
		_ = holderConn.Close()
		t.Fatalf("holder RELEASE_LOCK failed: rel=%+v err=%v", rel, err)
	}
	_ = holderConn.Close()

	assertLockFree(t, db, lockName)

	// Once lock is released, RunMigrationsWithLock succeeds and releases lock afterward.
	if err := RunMigrationsWithLock(ctx, db, lockName, 5*time.Second); err != nil {
		t.Fatalf("RunMigrationsWithLock after release failed: %v", err)
	}
	assertLockFree(t, db, lockName)
}

func TestRunMigrationsWithLockReleasesOnErrorPathRealMySQL(t *testing.T) {
	ctx := context.Background()
	db, err := OpenMySQL(ctx, testMySQLDSN())
	if err != nil {
		t.Fatalf("open mysql: %v", err)
	}
	defer db.Close()

	const lockName = "nexus_test_lock_err_release"
	syntheticErr := errors.New("simulated migration fault")

	err = runMigrationsWithLockAndHook(ctx, db, lockName, 5*time.Second, func(context.Context, *sql.Conn) error {
		return syntheticErr
	})
	if !errors.Is(err, syntheticErr) {
		t.Fatalf("expected synthetic error, got %v", err)
	}

	assertLockFree(t, db, lockName)
}

func TestRunMigrationsConcurrentGoroutinesRealMySQL(t *testing.T) {
	ctx := context.Background()
	db, err := OpenMySQL(ctx, testMySQLDSN())
	if err != nil {
		t.Fatalf("open mysql: %v", err)
	}
	defer db.Close()

	const lockName = "nexus_test_lock_concurrent"
	const workers = 6

	startGate := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startGate
			errs[idx] = RunMigrationsWithLock(ctx, db, lockName, 10*time.Second)
		}(i)
	}

	close(startGate)
	wg.Wait()

	for i, runErr := range errs {
		if runErr != nil {
			t.Fatalf("concurrent migration worker %d failed: %v", i, runErr)
		}
	}

	assertLockFree(t, db, lockName)
}
