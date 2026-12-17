# Resume Evidence — Nexus

Strict honesty policy: Only move items to **Implemented**, **Tested**, or **Verified Measurable Results** after code exists and tests/commands have actually run.

## 1. Planned Features (Phase 8)
- Live browser E2E inspection against running Go backend + MySQL 8.4, architecture diagram SVG, and real screenshots

## 2. Implemented Features (Phases 5–7)
- Go `1.27.5` (`net/http` `ServeMux`, `database/sql`, `go-sql-driver/mysql`, `log/slog`) backend with embedded SQL migrations (`0001_bootstrap.up.sql`, `0002_core_tables.up.sql`) and idempotent demo seed (`cmd/seed`)
- Bcrypt + `HttpOnly` `SameSite=Lax` cookie sessions (`sessions` table) and `admin` / `member` RBAC middleware
- Resource management & timezone-aware weekly availability windows (`GET/POST/PATCH /api/v1/resources`, `GET /api/v1/resources/{id}/availability`)
- Concurrency-safe transactional booking engine (`internal/bookings/service.go`): `BEGIN` -> `SELECT ... FROM resources WHERE id = ? FOR UPDATE` -> `Idempotency-Key` SHA-256 request-hash check -> active & availability check -> half-open UTC overlap query (`start_at < ? AND end_at > ?`) -> atomic `bookings` + `booking_audit_logs` insert -> `COMMIT`, plus consistent-lock-order cancellation and deadlock retry (`Error 1213`)
- OpenAPI 3.1 YAML specification (`GET /api/docs.yaml`)
- React 19 + TypeScript + Tailwind CSS v4 frontend (`frontend/src/`) wired to `/api/v1` (`LoginPage`, `RegisterPage`, `DashboardPage`, `ResourcesPage`, `ResourceDetailPage` UTC hourly slot grid + `Idempotency-Key` + `409 Conflict` slot refresh UX, `BookingsPage`, `BookingDetailPage` audit timeline & cancellation, `AdminResourcesPage` CRUD & RBAC)

## 3. Tested Features (Phases 6–7)
- `TestConcurrentOverlappingBookingsRealMySQL` (`go test -p 1 -race -v ./...` against live Docker MySQL 8.4 `nexus_test`)
- `TestAuthResourcesBookingsAndIdempotency` (RBAC, boundary math, adjacent slots, overlap `409`, idempotent replay `200` / mismatch `409`, cancellation re-booking, inactive resource rejection)
- `TestBookingRollbackOnMidTransactionFailure` (ACID rollback leaving 0 partial rows), `TestIntervalsOverlap` (`8/8` cases), `TestFitsAvailabilityWindows` (UTC & `America/New_York`)
- Frontend Vitest + React Testing Library suite (`5/5` tests in `src/tests/App.test.tsx`) verifying auth flow, `409 BOOKING_CONFLICT` UX + `Idempotency-Key`, cancellation/audit UI, and admin RBAC guard

## 4. Verified Measurable Results (Phases 6–7)
- Real-MySQL parallel concurrency test (`20` simultaneous goroutines requesting overlapping `[14:00, 15:00)` on the same resource): **`201 Created = 1`**, **`409 Conflict = 19`**, confirmed MySQL row count = `1` (`13.38s`, `-race` enabled).
- Non-overlapping parallel batch (`10` simultaneous goroutines requesting disjoint 30-minute slots): `10/10` succeeded (`201 Created`).
- Full Go `-race` test suite: `internal/app` (`17.447s`) and `internal/bookings` (`1.393s`) passed with `0` race detector warnings.
- Frontend verification: `eslint .`, `prettier --check`, `tsc --noEmit`, `vitest run` (`5/5` passed in `1.09s`), and `vite build` (`169ms`, `323.66 kB` bundle) all passed with 0 errors.

## 5. Safe Resume Claims Today
- Final resume bullets will be verified in Phases 8 & 10 after completing the React frontend and browser validation; the Go + MySQL `SELECT ... FOR UPDATE` concurrency engine and `-race` integration tests are already implemented and verified.
