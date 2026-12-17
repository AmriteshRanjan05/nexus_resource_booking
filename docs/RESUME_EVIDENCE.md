# Resume Evidence — Nexus

Strict honesty policy: Only move items to **Implemented**, **Tested**, or **Verified Measurable Results** after code exists and tests/commands have actually run.

## 1. Planned Features (Phases 7–8)
- Full React TypeScript frontend wired to Go backend (Login/Register, Dashboard, Resource Listings & Availability Calendar, Booking Form with Idempotency-Key & `409 Conflict` handling, My Reservations, Booking Details & Cancellation, Admin Resource Management)
- Live browser E2E inspection, architecture diagram, and real screenshots

## 2. Implemented Features (Phases 5–6)
- Go `1.27.5` (`net/http` `ServeMux`, `database/sql`, `go-sql-driver/mysql`, `log/slog`) backend with embedded SQL migrations (`0001_bootstrap.up.sql`, `0002_core_tables.up.sql`) and idempotent demo seed (`cmd/seed`)
- Bcrypt + `HttpOnly` `SameSite=Lax` cookie sessions (`sessions` table) and `admin` / `member` RBAC middleware
- Resource management & timezone-aware weekly availability windows (`GET/POST/PATCH /api/v1/resources`, `GET /api/v1/resources/{id}/availability`)
- Concurrency-safe transactional booking engine (`internal/bookings/service.go`): `BEGIN` -> `SELECT ... FROM resources WHERE id = ? FOR UPDATE` -> `Idempotency-Key` SHA-256 request-hash check -> active & availability check -> half-open UTC overlap query (`start_at < ? AND end_at > ?`) -> atomic `bookings` + `booking_audit_logs` insert -> `COMMIT`, plus consistent-lock-order cancellation and deadlock retry (`Error 1213`)
- OpenAPI 3.1 YAML specification (`GET /api/docs.yaml`)

## 3. Tested Features (Phase 6)
- `TestConcurrentOverlappingBookingsRealMySQL` (`go test -p 1 -race -v ./...` against live Docker MySQL 8.4 `nexus_test`)
- `TestAuthResourcesBookingsAndIdempotency` (RBAC, boundary math, adjacent slots, overlap `409`, idempotent replay `200` / mismatch `409`, cancellation re-booking, inactive resource rejection)
- `TestBookingRollbackOnMidTransactionFailure` (ACID rollback leaving 0 partial rows), `TestIntervalsOverlap` (`8/8` cases), `TestFitsAvailabilityWindows` (UTC & `America/New_York`)

## 4. Verified Measurable Results (Phase 6)
- Real-MySQL parallel concurrency test (`20` simultaneous goroutines requesting overlapping `[14:00, 15:00)` on the same resource): **`201 Created = 1`**, **`409 Conflict = 19`**, confirmed MySQL row count = `1` (`13.38s`, `-race` enabled).
- Non-overlapping parallel batch (`10` simultaneous goroutines requesting disjoint 30-minute slots): `10/10` succeeded (`201 Created`).
- Full Go `-race` test suite: `internal/app` (`17.447s`) and `internal/bookings` (`1.393s`) passed with `0` race detector warnings.

## 5. Safe Resume Claims Today
- Final resume bullets will be verified in Phases 8 & 10 after completing the React frontend and browser validation; the Go + MySQL `SELECT ... FOR UPDATE` concurrency engine and `-race` integration tests are already implemented and verified.
