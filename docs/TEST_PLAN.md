# Test Plan — Nexus

## 1. Test Environments
- **Go Unit Tests:** Interval overlap helper, availability-window validation, timezone normalization, error mapping (`go test ./...`).
- **Go Real-MySQL Integration & Concurrency Tests:** Executed against real MySQL (`nexus_test`) with `go test -race ./...`.
- **Frontend Tests:** Vitest + React Testing Library verifying booking form, slot picker, and `409 Conflict` error presentation.

## 2. Required Test Scenarios
1. **Auth & RBAC:** Member blocked from `POST /resources` / `PATCH /resources/{id}` (`403`); Member blocked from reading/cancelling another user's booking (`403`).
2. **Validation:** `start_at >= end_at` rejected (`400`/`422`), deactivated resource rejected, outside availability window rejected.
3. **Interval Boundaries:**
   - Adjacent bookings `[10:00, 11:00)` and `[11:00, 12:00)` BOTH succeed.
   - Exact duplicate, partial overlap, and enclosed intervals rejected (`409`).
   - Cancelled booking interval CAN be booked again by a subsequent request.
4. **Idempotency:** Retrying `POST /bookings` with same `Idempotency-Key` and payload returns original booking without duplicate row or `409`. Different payload with same key fails cleanly.
5. **CRITICAL CONCURRENCY TEST (Real MySQL + Goroutines):**
   - Launch `N = 20` concurrent goroutines gated behind a `sync.WaitGroup`/channel barrier attempting `POST /bookings` for overlapping intervals on the same resource.
   - Assert exact count: **1** request returns `201 Created`, **19** return `409 Conflict`, and MySQL contains **1** active row for that slot.
   - Launch concurrent requests across **different** resources and non-overlapping slots to verify parallelism works without false blocking.
6. **Database Failure & Rollback:** Simulated/forced DB error mid-transaction rolls back cleanly with zero partial booking or orphan audit row.

## 3. Execution Log
- **Phase 5 (2026-12-17):**
  - Backend (`go test -race -v ./...` against Docker `mysql:8.4` `nexus_test` on port `3307`): `TestHealthAndNotFoundWithRealMySQL` passed (`2/2` subtests in `1.209s`), verifying embedded SQL migration execution (`0001_bootstrap.up.sql`), `GET /api/v1/health` (`database: "up"`), and structured `404` JSON.
  - Go `go vet ./...` and `go build ./...` passed; live `go run ./cmd/api` served `GET /api/v1/health` `200 OK` in `1ms`.
- **Phase 6 (2026-12-17):**
  - Command: `go test -p 1 -race -v ./...` against real Docker `mysql:8.4` (`nexus_test` on port `3307`):
    - `internal/app`: `PASS` (`17.447s`)
      - `TestAuthResourcesBookingsAndIdempotency`: `PASS` (`2.59s`) — member `403` on resource creation, admin resource CRUD, `start >= end` (`400`), outside availability (`409`), booking creation (`201`), idempotent replay (`200` returning same booking ID), idempotency payload mismatch (`409`), adjacent slots `[10:00, 11:00)` + `[11:00, 12:00)` both `201`, overlap `[10:30, 11:30)` rejected `409`, cross-user read/cancel `403`, cancellation freeing slot for rebooking, inactive resource rejection `409`.
      - `TestConcurrentOverlappingBookingsRealMySQL`: `PASS` (`13.38s`) — `20` simultaneous goroutines on overlapping `[14:00, 15:00)` yielded **`201 Created=1, 409 Conflict=19`** and `1` confirmed row in MySQL; `10` simultaneous goroutines on non-overlapping 30-min slots (`08:00..13:00`) all succeeded (`10/10` `201 Created`).
    - `internal/bookings`: `PASS` (`1.393s`)
      - `TestIntervalsOverlap` (`8/8` boundary subtests), `TestFitsAvailabilityWindows` (UTC & `America/New_York`), `TestBookingRollbackOnMidTransactionFailure` (`0` rows left in `bookings` and `booking_audit_logs` after mid-tx fault).
  - `go vet ./...` and `go build ./...` passed; consecutive `go run ./cmd/seed` runs succeeded idempotently.
- **Phase 7 (2026-12-17):**
  - Frontend (`npm test` in `frontend/`): `5/5` passed (`src/tests/App.test.tsx`, `1.09s`) with mocked `fetch`:
    - Unauthenticated `/dashboard` redirect -> demo quick-fill login -> live dashboard summary render.
    - `ResourceDetailPage` booking POST sends `Idempotency-Key`, surfaces `409 BOOKING_CONFLICT` ("Time Slot Conflict (409)"), and triggers `Refresh Slots` availability reload.
    - `BookingDetailPage` renders UTC/local window, audit trail, and `POST /bookings/:id/cancel` update.
    - `AdminResourcesPage` supports resource creation for admins and blocks `member` role access.
  - `npm run lint`, `npm run format:check`, `npm run typecheck`, and `npm run build` (`169ms`) all passed with 0 errors.
- **Phase 8 (2026-12-17):**
  - **Uncached Real-MySQL Concurrency (`go test -count=1 -p 1 -race -v ./...`):**
    - `internal/app`: `PASS` (`17.207s`) — `TestAuthResourcesBookingsAndIdempotency` (`2.55s`), `TestConcurrentOverlappingBookingsRealMySQL` (`13.50s`, `20` goroutines: `201 Created=1, 409 Conflict=19`).
    - `internal/bookings`: `PASS` (`1.186s`) — `TestIntervalsOverlap` (`8/8`), `TestFitsAvailabilityWindows`, `TestBookingRollbackOnMidTransactionFailure` (`0.03s`).
  - **Live Browser QA (`http://localhost:5174` against Go `:8080` + MySQL `:3307`):**
    - Verified Login, Dashboard metrics, Resources list, UTC Hourly Slots, Booking confirmation, live `409 Time Slot Conflict` rejection + `Refresh Slots`, Bookings list, Booking detail audit trail + cancellation, Admin Resources, and `390x844` responsive mobile drawer/cards (after fixing `/bookings` mobile table overflow with `md:hidden` stacked cards). Zero console/asset errors.
- **Phase 12 (2026-12-18):**
  - **Expanded Go Real-MySQL Lifecycle & Rollback Integration (`TestLifecycleAvailabilityDashboardAndRollbackRealMySQL`):** verified `/auth/me`, `/resources/{id}`, `/resources/{id}/availability`, member-scoped `/bookings`, `/dashboard/summary`, conflict rollback leaving `0` extra `bookings`/`booking_audit_logs` rows, admin cancel (`200`) + repeat cancel (`409 ALREADY_CANCELLED`).
  - **Go Coverage (`go test -count=1 -p 1 -race -coverpkg=./internal/...`):** `total: (statements) 64.9%` across `./internal/...` (`internal/app` `24.743s`, `internal/bookings` `1.585s`, `internal/httpapi` `1.393s`, preserving the 20-goroutine concurrency test).
  - **Frontend Unit/Component Coverage (`npm run test:coverage`):** `5/5` passed (`1.47s`) -> `57.79%` Statements / `49.61%` Branches / `52.63%` Functions / `58.51%` Lines.
  - **Playwright E2E + Axe Accessibility (`npm run test:e2e` against Go `:8080` + Vite preview `:5174` + MySQL `:3307`):** `1/1` suite passed (`5.4s`), executing all 10 user flows (including live `409` conflict + Refresh Slots, non-admin `403`, auth `429 RATE_LIMITED`) with `0` mocked APIs and `0` serious/critical `axe-core` violations (after adding `<main>` landmarks on `/login` & `/register`).
