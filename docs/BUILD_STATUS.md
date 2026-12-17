# Build Status — Nexus

## Current Phase
- **Current Phase:** Phase 7 — Nexus Frontend *(Complete)*
- **Exact Next Task:** Begin **Phase 8 — Nexus Final Validation** (end-to-end tests against live Go API + MySQL, live browser inspection, real screenshots, README/concurrency diagram polish, security review, and verified GitHub push).

## Git Status
- **Current Branch:** `main` (tracking `origin/main` at `https://github.com/AmriteshRanjan05/nexus_resource_booking.git`)
- **Last Successful Commit Before Phase 7 Commit:** `37792f6` (`feat: implement Nexus Go backend, locking, and concurrency tests`).

## Completed Tasks
- [x] Phase 0 & 5: Go `1.27.5` + Docker MySQL 8.4 (`3307`) + React/Vite/Tailwind + CI foundation.
- [x] Phase 6: Authored 6-table InnoDB schema migration (`0002_core_tables.up.sql`) and idempotent demo seed (`cmd/seed`).
- [x] Phase 6: Implemented bcrypt + `HttpOnly` DB session auth & `admin`/`member` RBAC (`internal/auth`).
- [x] Phase 6: Implemented resource CRUD, timezone-aware availability windows, and `/availability` endpoint (`internal/resources`).
- [x] Phase 6: Implemented transactional `SELECT ... FOR UPDATE` booking creation, half-open UTC overlap validation, `Idempotency-Key` replay/conflict handling, consistent-order cancellation, audit logs, and dashboard summary (`internal/bookings`).
- [x] Phase 6: Added OpenAPI 3.1 endpoint (`GET /api/docs.yaml`) and verified full `go test -p 1 -race -v ./...` against real MySQL 8.4 (`20` concurrent overlapping goroutines -> `1` winner, `19` `409 Conflict`).
- [x] Phase 7: Implemented full React 19 + TypeScript + Tailwind v4 frontend wired to Go `/api/v1` API (`LoginPage`, `RegisterPage`, `DashboardPage`, `ResourcesPage`, `ResourceDetailPage` with UTC hourly availability grid + `Idempotency-Key` + `409 BOOKING_CONFLICT` UX, `BookingsPage`, `BookingDetailPage` with audit timeline & cancellation, `AdminResourcesPage` with create/edit/toggle + RBAC guard) and verified Vitest + ESLint + TypeScript + Vite build.

## Incomplete Tasks
- [ ] Phase 8: Final validation, live browser inspection against Go backend + MySQL, real screenshots, architecture diagram, README/concurrency polish, GitHub push.

## Known Bugs / Blockers
- None in Go backend (`go vet`, `go build`, `go test -p 1 -race -v ./...` all pass).

## Tests Executed & Actual Results
- `go test -p 1 -race -v ./...` (against Docker `mysql:8.4` `nexus_test`):
  - `internal/app`: `PASS` (`17.447s`) — `TestAuthResourcesBookingsAndIdempotency` (`2.59s`), `TestConcurrentOverlappingBookingsRealMySQL` (`13.38s`, `20` goroutines: `201 Created=1, 409 Conflict=19`; plus `10/10` non-overlapping concurrent bookings `201`).
  - `internal/bookings`: `PASS` (`1.393s`) — `TestIntervalsOverlap` (`8/8`), `TestFitsAvailabilityWindows`, `TestBookingRollbackOnMidTransactionFailure`.
- `go vet ./...`, `go build ./...`, and consecutive `go run ./cmd/seed` runs: all exited 0.
- Frontend checks (`npm run format:check`, `npm run lint`, `npm run typecheck`, `npm test`, `npm run build`):
  - `eslint .`: `0` errors, `0` warnings.
  - `tsc --noEmit`: `0` errors.
  - `vitest run`: `5/5` passed in `src/tests/App.test.tsx` (`1.09s`) covering login redirect & dashboard hydration, `409 BOOKING_CONFLICT` alert + `Idempotency-Key` header + slot refresh, booking detail audit timeline & cancellation, admin resource creation, and non-admin RBAC denial.
  - `vite build`: succeeded (`169ms`, built client bundle `323.66 kB`).

## Latest Architecture Decisions
- `internal/app/router.go` houses top-level route wiring (avoiding `httpapi <-> auth` import cycle), `-p 1` runs test packages sequentially against shared `nexus_test`, and both `Create` and `Cancel` lock `resources` before `bookings` to prevent deadlocks.
- Frontend uses `buttonClasses()` styling directly on `<Link>` elements (never nesting `<button>` inside `<a>`), `refreshKey`-driven async `useEffect` loaders (complying with React 19 `react-hooks/set-state-in-effect`), per-attempt `Idempotency-Key` headers on booking POSTs, and explicit `409` conflict recovery with one-click availability refresh.
