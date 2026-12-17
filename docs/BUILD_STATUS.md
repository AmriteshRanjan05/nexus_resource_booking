# Build Status — Nexus

## Current Phase
- **Current Phase:** Phase 13B-2 — Pre-Deployment Security Remediation *(On feature branch `feat/phase-13b2-security-remediation`; awaiting read-only review before merge)*
- **Exact Next Task:** Read-only review of `feat/phase-13b2-security-remediation`, approve merge/CI verification, and proceed with Phase 13B-2 AWS account preflight (zero AWS resources provisioned yet).

## Git Status
- **Current Branch:** `feat/phase-13b2-security-remediation` (branched from `main` `fcd7dd4`; `main` untouched)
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
- [x] Phase 13B-2 Security Remediation (`feat/phase-13b2-security-remediation`): Extended `ClientIPWithProxyConfig` with bounded right-to-left RFC 7239 `Forwarded` (`for=...`) parsing when `X-Forwarded-For` is omitted (`internal/httpapi/ratelimit.go`), added per-user endpoint-specific rate limits across all authenticated resource/booking/dashboard/auth routes (`internal/app/router.go` sharing `RateLimiterStore`), tightened default auth registration/login IP limits (`25`/`40` per `15m`), reduced RDS pool size (`MaxOpenConns=15`, `MaxIdleConns=8`), extracted `NewHTTPServer` with explicit `ReadTimeout: 10s` alongside `ReadHeaderTimeout: 5s` / `WriteTimeout: 15s` / `IdleTimeout: 60s`, and added automated TLS/CSP/`Forwarded`/API-abuse regression tests.

## Incomplete Tasks
- None (Phases 0–10 complete).

## Known Bugs / Blockers
- **Go & Dependency Vulnerability Scans:** `govulncheck ./...` (`0` vulnerabilities), `trivy fs` (`0` Go/npm vulnerabilities, `0` `backend/Dockerfile` misconfigurations, `0` secrets).
- **Trivy Image & Local Dockerfile Notes (Honest Unresolved Findings):**
  - `trivy image nexus-backend:phase13b2`: `nexus-api` and `nexus-seed` Go binaries have **`0` CVEs**. Base `alpine 3.21.10` (`WARN: OS version is no longer supported by distribution`) reports **`3 HIGH`** CVEs on `busybox` / `busybox-binsh` / `ssl_client` `1.37.0-r14` -> `1.37.0-r15` (`CVE-2026-140044`: BusyBox `httpd` doc root disclosure; BusyBox `httpd` is not used by Nexus; upgrade base Alpine image before production ECR push).
  - `trivy fs` flagged `DS-0002` (HIGH: root `USER` in `frontend/Dockerfile` `nginx:1.27-alpine`, used only for local Docker Compose; production frontend uses Vercel).
- **Phase 13B-2 Security Status (`docs/SECURITY.md`):**
  - Implemented & verified: IP + hashed-account auth throttling, authenticated per-user rate limits across all protected routes, bounded RFC 7239 `Forwarded` / `X-Forwarded-For` IP extraction, `Origin`/`Sec-Fetch-Site` + `Content-Type: application/json` guards, `LIKE ... ESCAPE '!'`, strict CSP, and `govulncheck ./...` clean.
  - Remaining / Deferred: `MemoryRateLimiter` is single-instance only (keep ECS `desired_count <= 1` until shared Redis `RateLimiterStore`); refresh Alpine base image (`3.21` -> `3.23+`) before production ECR push.

## Tests Executed & Actual Results
- `gofmt -l .` (clean), `go vet ./...`, `go build ./...`, `govulncheck ./...` (`No vulnerabilities found`), and uncached `go test -count=1 -p 1 -race ./...` (real Docker `mysql:8.4` `nexus_test`):
  - `internal/app` (`29.144s` — includes `20`-goroutine concurrency test + new `TestForwardedHeaderRateLimitAuthenticatedAbuseAndCSP` over HTTPS `NewTLSServer`), `internal/bookings` (`1.547s`), `internal/config` (`1.158s`), `internal/database` (`2.261s`), `internal/httpapi` (`1.130s`): all passed cleanly under `-race`.
- Frontend (`tsc --noEmit`, `eslint .`, `vitest run`, `vite build`): **`1` file, `5/5` passed (`1.21s`)**.
- Playwright E2E + Axe (`npm run test:e2e`): **`1/1` suite passed (`6.7s`)** against live Go API + Vite preview + MySQL 8.4.
- Trivy scans (`trivy 0.77.0`): `trivy fs` clean on Go/npm deps and `backend/Dockerfile`; `trivy image nexus-backend:phase13b2` showed `0` binary CVEs and `3 HIGH` on `alpine:3.21.10` `busybox` (`CVE-2026-140044`).

## Latest Architecture Decisions
- `internal/app/router.go` houses top-level route wiring (avoiding `httpapi <-> auth` import cycle), `-p 1` runs test packages sequentially against shared `nexus_test`, and both `Create` and `Cancel` lock `resources` before `bookings` to prevent deadlocks.
- Frontend uses `buttonClasses()` styling directly on `<Link>` elements (never nesting `<button>` inside `<a>`), `refreshKey`-driven async `useEffect` loaders (complying with React 19 `react-hooks/set-state-in-effect`), per-attempt `Idempotency-Key` headers on booking POSTs, and explicit `409` conflict recovery with one-click availability refresh.
