# Build Status — Nexus

## Current Phase
- **Current Phase:** Phase 12 — Integration Testing, Playwright E2E & Quality Engineering *(Complete)*
- **Exact Next Task:** Ready for Phase 13 / optional approved AWS cloud deployment.

## Git Status
- **Current Branch:** `main` (tracking `origin/main` at `https://github.com/AmriteshRanjan05/nexus_resource_booking.git`)
- **Last Successful Commit Before Phase 12:** `2a4ac90` (`Phase 11 security remediation`).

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
- [x] Phase 12: Added `TestLifecycleAvailabilityDashboardAndRollbackRealMySQL` covering `/auth/me`, `/resources/{id}`, `/availability`, scoped `/bookings`, `/dashboard/summary`, double-cancel `409`, admin cancel, and zero-row rollback; generated Go cross-package `-race` coverage (`64.9%` of `./internal/...` statements) and frontend `@vitest/coverage-v8` baseline (`57.79%` statements / `58.51%` lines); built Playwright + `@axe-core/playwright` real-stack E2E suite (`frontend/e2e/nexus.spec.ts`), added `<main>` landmarks to `/login` & `/register`, and wired `e2e` + coverage into `.github/workflows/ci.yml`.

## Incomplete Tasks
- None (Phases 0–10 complete).

## Known Bugs / Blockers
- None in Go backend tests (`go vet`, `go build`, `go test -p 1 -race -v ./...`, `govulncheck ./...` all clean with `0` Go vulnerabilities; frontend `npm audit` shows `0` vulnerabilities).
- **Phase 11 Security Status (`docs/SECURITY.md`):**
  - Implemented & verified: `RateLimiterStore` / `MemoryRateLimiter`, `TRUST_PROXY=false` default, `Origin`/`Sec-Fetch-Site` + `Content-Type: application/json` guards, `LIKE ... ESCAPE '!'`, and `govulncheck ./...` clean (`internal/app` `22.428s`, `internal/bookings` `1.821s`, `internal/httpapi` `1.437s`, all passing under `-race`).
  - Remaining / Deferred: `MemoryRateLimiter` is single-instance only (swap `RateLimiterStore` for Redis when scaling across replicas).

## Tests Executed & Actual Results
- `go test -count=1 -p 1 -race -coverpkg=./internal/... -coverprofile=... ./...` (real Docker `mysql:8.4` `nexus_test`):
  - `internal/app` (`24.743s`), `internal/bookings` (`1.585s`), `internal/httpapi` (`1.393s`): all passed with `0` race warnings; `total: (statements) 64.9%` across `./internal/...` (preserving `TestConcurrentOverlappingBookingsRealMySQL` `20` goroutines -> `1` `201 Created`, `19` `409 Conflict`).
- Frontend checks (`npm run format:check`, `npm run lint`, `npm run typecheck`, `npm run test:coverage`, `npm run build`):
  - `vitest run --coverage`: `5/5` passed in `src/tests/App.test.tsx` (`1.47s`); `@vitest/coverage-v8` baseline `57.79%` Statements / `49.61%` Branches / `52.63%` Functions / `58.51%` Lines; `vite build` (`189ms`).
- Playwright E2E + Axe (`npm run test:e2e`, real Go API `:8080` + Vite preview `:5174` + Docker MySQL `:3307`): `1/1` suite passed (`5.4s`) covering login, admin resource create, availability lookup, booking, `409` conflict + Refresh Slots, detail/cancel/audit persistence, non-admin `403`, `429 RATE_LIMITED`, and `0` serious/critical `@axe-core/playwright` violations.
- Remote GitHub Actions CI ([`50088571576`](https://github.com/AmriteshRanjan05/nexus_resource_booking/actions/runs/50088571576)): Phase 10/11 green; Phase 12 CI run pending push verification.

## Latest Architecture Decisions
- `internal/app/router.go` houses top-level route wiring (avoiding `httpapi <-> auth` import cycle), `-p 1` runs test packages sequentially against shared `nexus_test`, and both `Create` and `Cancel` lock `resources` before `bookings` to prevent deadlocks.
- Frontend uses `buttonClasses()` styling directly on `<Link>` elements (never nesting `<button>` inside `<a>`), `refreshKey`-driven async `useEffect` loaders (complying with React 19 `react-hooks/set-state-in-effect`), per-attempt `Idempotency-Key` headers on booking POSTs, and explicit `409` conflict recovery with one-click availability refresh.
