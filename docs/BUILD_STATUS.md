# Build Status — Nexus

## Current Phase
- **Current Phase:** Phase 6 — Nexus Backend and Database *(Complete)*
- **Exact Next Task:** Begin **Phase 7 — Nexus Frontend** (build Login/Register, Dashboard, Resource Listing, Resource Details, Availability Calendar/Slots, Booking Creation with `Idempotency-Key` & `409 Conflict` UX, My Reservations, Booking Detail/Cancellation, and Admin Resource Management + Vitest tests).

## Git Status
- **Current Branch:** `main` (tracking `origin/main` at `https://github.com/AmriteshRanjan05/nexus_resource_booking.git`)
- **Last Successful Commit Before Phase 6 Commit:** `8832773` (`chore: initialize Nexus Go backend, MySQL Docker, React frontend, and CI`).

## Completed Tasks
- [x] Phase 0 & 5: Go `1.27.5` + Docker MySQL 8.4 (`3307`) + React/Vite/Tailwind + CI foundation.
- [x] Phase 6: Authored 6-table InnoDB schema migration (`0002_core_tables.up.sql`) and idempotent demo seed (`cmd/seed`).
- [x] Phase 6: Implemented bcrypt + `HttpOnly` DB session auth & `admin`/`member` RBAC (`internal/auth`).
- [x] Phase 6: Implemented resource CRUD, timezone-aware availability windows, and `/availability` endpoint (`internal/resources`).
- [x] Phase 6: Implemented transactional `SELECT ... FOR UPDATE` booking creation, half-open UTC overlap validation, `Idempotency-Key` replay/conflict handling, consistent-order cancellation, audit logs, and dashboard summary (`internal/bookings`).
- [x] Phase 6: Added OpenAPI 3.1 endpoint (`GET /api/docs.yaml`) and verified full `go test -p 1 -race -v ./...` against real MySQL 8.4 (`20` concurrent overlapping goroutines -> `1` winner, `19` `409 Conflict`).

## Incomplete Tasks
- [ ] Phase 7: Full React frontend wired to Go `/api/v1` API + frontend tests.
- [ ] Phase 8: Final validation, browser inspection, real screenshots, README/concurrency polish, GitHub push.

## Known Bugs / Blockers
- None in Go backend (`go vet`, `go build`, `go test -p 1 -race -v ./...` all pass).

## Tests Executed & Actual Results
- `go test -p 1 -race -v ./...` (against Docker `mysql:8.4` `nexus_test`):
  - `internal/app`: `PASS` (`17.447s`) — `TestAuthResourcesBookingsAndIdempotency` (`2.59s`), `TestConcurrentOverlappingBookingsRealMySQL` (`13.38s`, `20` goroutines: `201 Created=1, 409 Conflict=19`; plus `10/10` non-overlapping concurrent bookings `201`).
  - `internal/bookings`: `PASS` (`1.393s`) — `TestIntervalsOverlap` (`8/8`), `TestFitsAvailabilityWindows`, `TestBookingRollbackOnMidTransactionFailure`.
- `go vet ./...`, `go build ./...`, and consecutive `go run ./cmd/seed` runs: all exited 0.

## Latest Architecture Decisions
- `internal/app/router.go` houses top-level route wiring (avoiding `httpapi <-> auth` import cycle), `-p 1` runs test packages sequentially against shared `nexus_test`, and both `Create` and `Cancel` lock `resources` before `bookings` to prevent deadlocks.
