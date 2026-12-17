# Build Status — Nexus

## Current Phase
- **Current Phase:** Phase 13A — Cloud Deployment Readiness Fixes *(Merged into `main`)*
- **Exact Next Task:** Await explicit user instruction for Phase 13B AWS infrastructure provisioning (zero AWS resources provisioned yet).

## Git Status
- **Current Branch:** `main` (tracking `origin/main` at `https://github.com/AmriteshRanjan05/nexus_resource_booking.git`)
- **Last Successful Merge Commit:** `8f912c9` (`Merge pull request #1 from AmriteshRanjan05/feat/phase-13a-cloud-readiness`, PR #1 head `c0f2928`).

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
- [x] Phase 13A: Added official Amazon RDS global CA bundle (`backend/certs/rds-global-bundle.pem` -> `/etc/ssl/certs/rds-global-bundle.pem`), named TLS config `"rds"` (`internal/database/tls.go`) enforcing CA + hostname verification (rejecting `skip-verify`), dedicated-connection MySQL advisory migration lock (`GET_LOCK`/`RELEASE_LOCK` in `internal/database/mysql.go`), trusted proxy-chain XFF resolution (`ProxyTrustConfig`, `TRUST_PROXY_HOPS`, `TRUSTED_PROXY_CIDRS` in `internal/httpapi/ratelimit.go`), strict production config validation (`internal/config/config.go`), production demo-seed guard (`internal/database/seed.go`), and comma-separated CORS matching (`internal/httpapi/middleware.go`).

## Incomplete Tasks
- None (Phases 0–10 complete).

## Known Bugs / Blockers
- None in Go backend tests (`go vet`, `go build`, `go test -p 1 -race -v ./...`, `govulncheck ./...` all clean with `0` Go vulnerabilities; frontend `npm audit` shows `0` vulnerabilities).
- **Phase 11 Security Status (`docs/SECURITY.md`):**
  - Implemented & verified: `RateLimiterStore` / `MemoryRateLimiter`, `TRUST_PROXY=false` default, `Origin`/`Sec-Fetch-Site` + `Content-Type: application/json` guards, `LIKE ... ESCAPE '!'`, and `govulncheck ./...` clean (`internal/app` `22.428s`, `internal/bookings` `1.821s`, `internal/httpapi` `1.437s`, all passing under `-race`).
  - Remaining / Deferred: `MemoryRateLimiter` is single-instance only (swap `RateLimiterStore` for Redis when scaling across replicas).

## Tests Executed & Actual Results
- `go vet ./...`, `go build ./...`, and `go test -count=1 -p 1 -race -v ./...` (real Docker `mysql:8.4` `nexus_test`):
  - `internal/app` (`25.350s`), `internal/bookings` (`1.484s`), `internal/config` (`1.495s`), `internal/database` (`2.483s` — TLS CA/hostname handshake tests + real-MySQL `GET_LOCK`/`RELEASE_LOCK` contention, error-path release & 6-goroutine concurrency tests), `internal/httpapi` (`1.368s` — 5-case spoofed/Chain/malformed `ClientIPWithProxyConfig` tests): all passed cleanly under `-race`.
- Frontend checks (`npm run format:check`, `npm run lint`, `npm run typecheck`, `npm run test:coverage`, `npm run build`): `5/5` passed (`1.66s`, `57.79%` Stmts / `58.51%` Lines); `VITE_API_BASE_URL=/api/v1 npm run build` verified relative `/api/v1` output and zero embedded secrets.
- Playwright E2E + Axe (`npm run test:e2e`, real Go API `:8080` + Vite preview `:5174` + Docker MySQL `:3307`): `1/1` suite passed (`7.1s`).
- Docker builds: `nexus-backend:phase13a` (`35.5MB`, verified `/etc/ssl/certs/rds-global-bundle.pem` `114` certs) and `nexus-frontend:phase13a` (`76.4MB` with `VITE_API_BASE_URL=/api/v1`) built cleanly.
- Remote GitHub Actions CI ([`50157619583`](https://github.com/AmriteshRanjan05/nexus_resource_booking/actions/runs/50157619583) on `main` merge `8f912c9`): **`success`** across `e2e` (`1m27s`, `1 passed`), `backend` (`1m15s`, `-race` + coverage + RDS TLS/lock/proxy tests), `frontend` (`27s`), and `docker` (`48s`); pre-merge PR #1 CI ([`50156182171`](https://github.com/AmriteshRanjan05/nexus_resource_booking/actions/runs/50156182171)) also **`success`**.

## Latest Architecture Decisions
- `internal/app/router.go` houses top-level route wiring (avoiding `httpapi <-> auth` import cycle), `-p 1` runs test packages sequentially against shared `nexus_test`, and both `Create` and `Cancel` lock `resources` before `bookings` to prevent deadlocks.
- Frontend uses `buttonClasses()` styling directly on `<Link>` elements (never nesting `<button>` inside `<a>`), `refreshKey`-driven async `useEffect` loaders (complying with React 19 `react-hooks/set-state-in-effect`), per-attempt `Idempotency-Key` headers on booking POSTs, and explicit `409` conflict recovery with one-click availability refresh.
