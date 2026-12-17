# Build Status — Nexus

## Current Phase
- **Current Phase:** Phase 11 — Security Audit and Hardening *(Complete)*
- **Exact Next Task:** Both repositories hardened and verified locally and on GitHub Actions; ready for optional approved AWS deployment.

## Git Status
- **Current Branch:** `main` (tracking `origin/main` at `https://github.com/AmriteshRanjan05/nexus_resource_booking.git`)
- **Last Successful Commit Before Docs Update:** `eced919` (`test: wait for cancellation refetch state inside waitFor`).

## Completed Tasks
- [x] Phase 0 & 5: Go `1.27.5` + Docker MySQL 8.4 (`3307`) + React/Vite/Tailwind + CI foundation.
- [x] Phase 6: Authored 6-table InnoDB schema migration (`0002_core_tables.up.sql`) and idempotent demo seed (`cmd/seed`).
- [x] Phase 6: Implemented bcrypt + `HttpOnly` DB session auth & `admin`/`member` RBAC (`internal/auth`).
- [x] Phase 6: Implemented resource CRUD, timezone-aware availability windows, and `/availability` endpoint (`internal/resources`).
- [x] Phase 6: Implemented transactional `SELECT ... FOR UPDATE` booking creation, half-open UTC overlap validation, `Idempotency-Key` replay/conflict handling, consistent-order cancellation, audit logs, and dashboard summary (`internal/bookings`).
- [x] Phase 6: Added OpenAPI 3.1 endpoint (`GET /api/docs.yaml`) and verified full `go test -p 1 -race -v ./...` against real MySQL 8.4 (`20` concurrent overlapping goroutines -> `1` winner, `19` `409 Conflict`).
- [x] Phase 7: Implemented full React 19 + TypeScript + Tailwind v4 frontend wired to Go `/api/v1` API (`LoginPage`, `RegisterPage`, `DashboardPage`, `ResourcesPage`, `ResourceDetailPage` with UTC hourly availability grid + `Idempotency-Key` + `409 BOOKING_CONFLICT` UX, `BookingsPage`, `BookingDetailPage` with audit timeline & cancellation, `AdminResourcesPage` with create/edit/toggle + RBAC guard) and verified Vitest + ESLint + TypeScript + Vite build.
- [x] Phase 8: Completed Nexus final validation — uncached `go test -count=1 -p 1 -race -v ./...` against live MySQL 8.4 (`20` goroutines: `1` `201 Created`, `19` `409 Conflict`), live browser E2E verification across desktop (`1280x800`) and mobile (`390x844`), fixed mobile table overflow on `/bookings` (`md:hidden` responsive cards) and `Alert` button stacking, created `assets/architecture.svg` + real screenshots (`assets/dashboard.png`, `assets/resource-booking.png`), security review, and finalized docs/README.
- [x] Phase 9: Added multi-stage `backend/Dockerfile` (`golang:1.27-alpine` -> `alpine:3.21` + `tzdata`), `frontend/Dockerfile` (`nginx:1.27-alpine`), `frontend/nginx.conf`, and `.dockerignore` files; verified `docker build` for both images; updated CI with `docker` build verification job; wrote comprehensive AWS reference architecture, Kubernetes vs. ECS Fargate evaluation, and `docs/DEMO_SCRIPT.md`.
- [x] Phase 10: Final security, DB design, uncached Go `-race` concurrency verification (`internal/app` `18.711s` with `20` goroutines: `1` `201 Created`, `19` `409 Conflict`; `internal/bookings` `1.209s`; frontend `5/5` tests `2.49s`), GitHub metadata (`AmriteshRanjan05/nexus_resource_booking`), and resume evidence audit completed.
- [x] CI Verification: Fixed async refetch assertion race in `frontend/src/tests/App.test.tsx`; verified remote GitHub Actions run [`50088571576`](https://github.com/AmriteshRanjan05/nexus_resource_booking/actions/runs/50088571576) succeeded across all jobs (`frontend` `21s`, `docker` `37s`, `backend` `40s`).
- [x] Phase 11: Implemented extensible `httpapi.RateLimiterStore` + thread-safe `MemoryRateLimiter` (per-IP & SHA-256-hashed-email auth throttling with background expiration cleanup), `TRUST_PROXY=false` safe default, `Origin`/`Sec-Fetch-Site` CSRF + JSON `Content-Type` enforcement, SQL `LIKE ... ESCAPE '!'` wildcard escaping, threat model (`docs/SECURITY.md`), and security integration tests (`internal/httpapi` + `internal/app`).

## Incomplete Tasks
- None (Phases 0–10 complete).

## Known Bugs / Blockers
- None in Go backend tests (`go vet`, `go build`, `go test -p 1 -race -v ./...`, `govulncheck ./...` all clean with `0` Go vulnerabilities; frontend `npm audit` shows `0` vulnerabilities).
- **Phase 11 Security Status (`docs/SECURITY.md`):**
  - Implemented & verified: `RateLimiterStore` / `MemoryRateLimiter`, `TRUST_PROXY=false` default, `Origin`/`Sec-Fetch-Site` + `Content-Type: application/json` guards, `LIKE ... ESCAPE '!'`, and `govulncheck ./...` clean (`internal/app` `22.428s`, `internal/bookings` `1.821s`, `internal/httpapi` `1.437s`, all passing under `-race`).
  - Remaining / Deferred: `MemoryRateLimiter` is single-instance only (swap `RateLimiterStore` for Redis when scaling across replicas).

## Tests Executed & Actual Results
- `go test -p 1 -race -v ./...` (against Docker `mysql:8.4` `nexus_test`):
  - `internal/app`: `PASS` (`17.447s`) — `TestAuthResourcesBookingsAndIdempotency` (`2.59s`), `TestConcurrentOverlappingBookingsRealMySQL` (`13.38s`, `20` goroutines: `201 Created=1, 409 Conflict=19`; plus `10/10` non-overlapping concurrent bookings `201`).
  - `internal/bookings`: `PASS` (`1.393s`) — `TestIntervalsOverlap` (`8/8`), `TestFitsAvailabilityWindows`, `TestBookingRollbackOnMidTransactionFailure`.
- `go vet ./...`, `go build ./...`, and consecutive `go run ./cmd/seed` runs: all exited 0.
- Frontend checks (`npm run format:check`, `npm run lint`, `npm run typecheck`, `npm test`, `npm run build`):
  - `eslint .`: `0` errors, `0` warnings.
  - `tsc --noEmit`: `0` errors.
  - `vitest run`: `5/5` passed in `src/tests/App.test.tsx` (`1.18s` after `waitFor` fix) covering login redirect & dashboard hydration, `409 BOOKING_CONFLICT` alert + `Idempotency-Key` header + slot refresh, booking detail audit timeline & cancellation, admin resource creation, and non-admin RBAC denial.
  - `vite build`: succeeded (`164ms`, built client bundle `324.67 kB`).
- Remote GitHub Actions CI ([`50088571576`](https://github.com/AmriteshRanjan05/nexus_resource_booking/actions/runs/50088571576)): `success` across `frontend` (`21s`), `docker` (`37s` multi-stage backend & frontend image builds), and `backend` (`40s` `go vet`, `go build`, and real-MySQL `go test -p 1 -race -v ./...`).

## Latest Architecture Decisions
- `internal/app/router.go` houses top-level route wiring (avoiding `httpapi <-> auth` import cycle), `-p 1` runs test packages sequentially against shared `nexus_test`, and both `Create` and `Cancel` lock `resources` before `bookings` to prevent deadlocks.
- Frontend uses `buttonClasses()` styling directly on `<Link>` elements (never nesting `<button>` inside `<a>`), `refreshKey`-driven async `useEffect` loaders (complying with React 19 `react-hooks/set-state-in-effect`), per-attempt `Idempotency-Key` headers on booking POSTs, and explicit `409` conflict recovery with one-click availability refresh.
