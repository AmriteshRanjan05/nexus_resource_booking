# Learning Notes & Interview Guide — Nexus

This document explains the Golang, concurrency, and MySQL transactional engineering concepts implemented in Nexus (Phases 5–6) so every design decision is interview-defensible.

---

## 1. Go Fundamentals, `net/http`, and `context.Context`
- **Problem solved:** Building a fast, modular HTTP server without unnecessary framework magic.
- **Underlying concept:** Go `1.22+` `http.ServeMux` supports HTTP method + path parameter routing (`"POST /api/v1/bookings"`, `r.PathValue("id")`), while `context.Context` propagates request cancellation/deadlines down to `db.BeginTx(ctx, ...)` and `tx.QueryRowContext(ctx, ...)`.
- **Why chosen:** Zero hidden middleware behavior, small binary, explicit error handling (`errors.Is` / `errors.As`), and clean `http.Handler` composition (`WithMiddleware`).
- **Failure scenario:** Ignoring `r.Context()` in DB calls causes orphaned queries when a client disconnects; forgetting `defer rows.Close()` leaks MySQL connections from the pool.

## 2. Goroutines, `go test -race`, vs. Database Race Conditions
- **Problem solved:** Distinguishing in-memory data races in Go from logical race conditions in MySQL.
- **Underlying concept:** `go test -race` instruments memory accesses inside the Go process to catch unsynchronized shared variable reads/writes across goroutines. A double-booking race condition can occur even with *zero* Go memory races if two requests run `SELECT` -> `INSERT` in separate DB connections concurrently.
- **How we test both:** `TestConcurrentOverlappingBookingsRealMySQL` runs under `go test -race`, launching 20 simultaneous HTTP goroutines synchronized behind `close(startGate)` against real Docker MySQL 8.4 (`nexus_test`).

## 3. Why `SELECT ... FOR UPDATE` on `resources` Beats `sync.Mutex`
- **Problem solved:** Preventing overlapping bookings when multiple requests arrive simultaneously — even across multiple API server instances.
- **Why `sync.Mutex` alone fails:** A Go `sync.Mutex` only locks memory inside one OS process. If you scale to 2 Go containers behind a load balancer, both processes acquire their own local mutexes and double-book the resource.
- **Why parent-row locking on `resources` beats locking `bookings` rows directly:** When a resource has zero bookings in a requested window, `SELECT ... FROM bookings ... FOR UPDATE` acquires InnoDB gap/next-key locks; two transactions can both hold gap locks and then deadlock (`Error 1213`) when trying to insert. Locking the parent `resources` row (`SELECT ... FROM resources WHERE id = ? FOR UPDATE`) serializes writes *for that specific resource* cleanly without blocking unrelated resources.
- **Interview question:** *"If 100 users book 100 different rooms at the exact same millisecond, does `SELECT ... FOR UPDATE` on `resources` slow them down?"*
  - **Answer:** No — InnoDB acquires row-level exclusive (`X`) locks per `resource.id`, so different resources execute in parallel while only competing requests for the *same* `resource.id` serialize.

## 4. MySQL Isolation Levels & Deadlock Defense
- **Underlying concept:** InnoDB's default `REPEATABLE READ` uses snapshot reads for plain `SELECT`, meaning two concurrent transactions would read the same pre-existing snapshot and both miss each other's uncommitted insert. `SELECT ... FOR UPDATE` performs a *locking current read*, forcing the second transaction to wait until the first commits or rolls back.
- **Consistent lock ordering:** Both `Create` and `Cancel` lock `resources` before `bookings` so cancellations and creations never form a lock cycle (`A -> B` vs `B -> A`). `Create` also includes bounded retry on MySQL `Error 1213`.

## 5. Half-Open Interval Overlap Math `[start_at, end_at)`
- **Formula:** `existing.start_at < requested.end_at AND existing.end_at > requested.start_at`.
- **Why half-open:** Treating intervals as `[start, end)` allows back-to-back bookings `[10:00, 11:00)` and `[11:00, 12:00)` without conflict (`10:00 < 12:00` is true, `11:00 > 11:00` is false -> no overlap), while catching every partial, enclosing, enclosed, and identical overlap.
- **Timezone normalization:** All timestamps parse as RFC3339, store in UTC `DATETIME(3)` (`loc=UTC`), and map to the resource's IANA `timezone` (`time.LoadLocation`) when checking `resource_availability_windows`.

## 6. Idempotency Keys & ACID Rollbacks
- **Idempotency:** Sending `Idempotency-Key` enforces `UNIQUE (user_id, idempotency_key)` checked inside the booking transaction. Retries with matching `request_hash` return the existing booking (`200 OK`) instead of failing with a self-conflict (`409`); reusing a key with different parameters returns `409 IDEMPOTENCY_CONFLICT`.
- **Failure rollback:** Verified in `TestBookingRollbackOnMidTransactionFailure` by injecting a fault after `INSERT INTO bookings` & `booking_audit_logs` — confirming `tx.Rollback()` leaves `0` orphan rows in MySQL.
