# Resume Evidence — Nexus

Strict honesty policy: Only move items to **Implemented**, **Tested**, or **Verified Measurable Results** after code exists and tests/commands have actually run.

## 1. Planned Features
- None remaining in Nexus core implementation (AWS/production deployment architecture covered in Phase 9).

## 2. Implemented Features (Phases 5–8)
- Go `1.27.5` (`net/http` `ServeMux`, `database/sql`, `go-sql-driver/mysql`, `log/slog`) backend with embedded SQL migrations (`0001_bootstrap.up.sql`, `0002_core_tables.up.sql`) and idempotent demo seed (`cmd/seed`)
- Bcrypt + `HttpOnly` `SameSite=Lax` cookie sessions (`sessions` table), `admin` / `member` RBAC middleware, extensible `httpapi.RateLimiterStore` auth rate limiting (per-IP & SHA-256-hashed email), `TRUST_PROXY` control, and `Origin`/`Sec-Fetch-Site` + `Content-Type: application/json` CSRF guards
- Resource management with `LIKE ... ESCAPE '!'` wildcard-escaped search & timezone-aware weekly availability windows (`GET/POST/PATCH /api/v1/resources`, `GET /api/v1/resources/{id}/availability`)
- Concurrency-safe transactional booking engine (`internal/bookings/service.go`): `BEGIN` -> `SELECT ... FROM resources WHERE id = ? FOR UPDATE` -> `Idempotency-Key` SHA-256 request-hash check -> active & availability check -> half-open UTC overlap query (`start_at < ? AND end_at > ?`) -> atomic `bookings` + `booking_audit_logs` insert -> `COMMIT`, plus consistent-lock-order cancellation and deadlock retry (`Error 1213`)
- OpenAPI 3.1 YAML specification (`GET /api/docs.yaml`)
- React 19 + TypeScript + Tailwind CSS v4 frontend (`frontend/src/`) wired to `/api/v1` (`LoginPage`, `RegisterPage`, `DashboardPage`, `ResourcesPage`, `ResourceDetailPage` UTC hourly slot grid + `Idempotency-Key` + `409 Conflict` slot refresh UX, `BookingsPage` with responsive mobile card + desktop table layouts, `BookingDetailPage` audit timeline & cancellation, `AdminResourcesPage` CRUD & RBAC)
- Architecture diagram (`assets/architecture.svg`), verified live screenshots (`assets/dashboard.png`, `assets/resource-booking.png`), and updated `README.md`

## 3. Tested Features (Phases 6–8)
- `TestConcurrentOverlappingBookingsRealMySQL` (`go test -count=1 -p 1 -race -v ./...` against live Docker MySQL 8.4 `nexus_test`)
- `TestAuthResourcesBookingsAndIdempotency` (RBAC, boundary math, adjacent slots, overlap `409`, idempotent replay `200` / mismatch `409`, cancellation re-booking, inactive resource rejection)
- `TestBookingRollbackOnMidTransactionFailure` (ACID rollback leaving 0 partial rows), `TestIntervalsOverlap` (`8/8` cases), `TestFitsAvailabilityWindows` (UTC & `America/New_York`)
- `TestLifecycleAvailabilityDashboardAndRollbackRealMySQL` (availability lookup, scoped booking list, dashboard summary, double-cancel `409`, admin cancel, and zero-row conflict rollback verification)
- Frontend Vitest + React Testing Library suite (`5/5` tests in `src/tests/App.test.tsx`)
- `TestAuthRateLimitingIPAndHashedAccountHTTP`, `TestCSRFOriginContentTypeAndLikeEscaping`, and `internal/httpapi` unit/concurrency limiter tests (`TestMemoryRateLimiterWindowAndExpiration`, `TestMemoryRateLimiterConcurrentRequests`, `TestClientIPTrustProxyBehavior`), plus `govulncheck ./...` (`0` vulnerabilities)
- Automated Playwright Chromium E2E + `@axe-core/playwright` accessibility suite (`1/1` passed in `5.4s` against Go `:8080` + Vite preview `:5174` + MySQL `:3307` with `0` mocked APIs), verifying admin resource creation, availability slots, booking creation, live `409` conflict rejection, cancellation & audit persistence, non-admin `403`, auth `429 RATE_LIMITED`, and zero serious/critical accessibility violations.
- Phase 13A cloud-readiness hardening (`TestConfigureDSNWithRDSBundleAndRejectsInsecureModes`, `TestRegisteredTLSConfigEnforcesCAAndHostnameVerification`, real-MySQL `GET_LOCK`/`RELEASE_LOCK` contention & 6-goroutine race tests, `TestClientIPTrustProxyBehavior`, `TestConfigDevelopmentAndProductionValidation`, and relative `/api/v1` Vite build)
- Phase 13B-2 API abuse & HTTP security hardening (`TestClientIPTrustProxyBehavior` RFC 7239 `Forwarded` cases + `TestForwardedHeaderRateLimitAuthenticatedAbuseAndCSP` over `httptest.NewTLSServer`: authenticated per-user rate limits, `Secure`/`HttpOnly` production cookies, CSP headers, `10s` `ReadTimeout`/`15s` `WriteTimeout`, and `MaxOpenConns=15`)

## 4. Verified Measurable Results (Phases 6–13B-2)
- Uncached real-MySQL parallel concurrency test (`go test -count=1 -p 1 -race -v ./...` — `20` simultaneous goroutines requesting overlapping `[14:00, 15:00)` on the same resource): **`201 Created = 1`**, **`409 Conflict = 19`**, confirmed MySQL row count = `1` (`13.46s`, `-race` enabled).
- Non-overlapping parallel batch (`10` simultaneous goroutines requesting disjoint 30-minute slots): `10/10` succeeded (`201 Created`).
- Full Go `-race` test run (Phase 13B-2B uncached): `internal/app` (`28.455s`), `internal/bookings` (`1.503s`), `internal/config` (`1.434s`), `internal/database` (`2.510s`), and `internal/httpapi` (`1.336s`, including multi-header & bracketed IPv6/port tests) passed with `0` race warnings, alongside `govulncheck ./...` (`0` vulnerabilities).
- Frontend verification: `eslint .`, `tsc --noEmit`, `vitest run` (`5/5` passed in `1.15s`), and `vite build` (`187ms`) passed with `0` errors.
- Playwright + Axe E2E: `1/1` Chromium suite passed (`8.1s`) end-to-end against real MySQL 8.4; `trivy fs` reported `0` Go/npm vulns and `0` `backend/Dockerfile` misconfigs (`trivy image nexus-backend:phase13b2b` on `alpine:3.23.8` showed `0` Go binary CVEs and `3 HIGH` on `busybox 1.37.0-r31` `CVE-2026-38754`).
- GitHub Actions CI (`main` merge `8f912c9`, run [`50157619583`](https://github.com/AmriteshRanjan05/nexus_resource_booking/actions/runs/50157619583)): `backend` (`1m15s` with `-race` + coverage), `frontend` (`27s`), `e2e` (`1m27s`, Playwright + Axe), and `docker` (`48s`, RDS CA + relative API build) all **`success`**.

## 5. Safe Resume Claims (Verified in Nexus)
- Built a concurrency-safe Resource Booking & Scheduling platform in **Go (`net/http`, `database/sql`)**, **MySQL 8.4 (InnoDB)**, and **React/TypeScript**, using `SELECT ... FOR UPDATE` parent-row locking and half-open UTC interval overlap checks (`start_at < req.end AND end_at > req.start`).
- Verified concurrency correctness under `go test -race` against live MySQL: `20` parallel overlapping booking requests deterministically resolved to `1` confirmed reservation and `19` `409 Conflict` responses, while preserving idempotent retries (`Idempotency-Key`) and ACID audit rollbacks.
