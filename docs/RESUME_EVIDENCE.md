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
- Frontend Vitest + React Testing Library suite (`5/5` tests in `src/tests/App.test.tsx`)
- `TestAuthRateLimitingIPAndHashedAccountHTTP`, `TestCSRFOriginContentTypeAndLikeEscaping`, and `internal/httpapi` unit/concurrency limiter tests (`TestMemoryRateLimiterWindowAndExpiration`, `TestMemoryRateLimiterConcurrentRequests`, `TestClientIPTrustProxyBehavior`), plus `govulncheck ./...` (`0` vulnerabilities)
- Live end-to-end browser QA against Go `:8080` + Vite `:5174` + Docker MySQL `:3307`: Demo Admin login -> live dashboard -> UTC slot booking -> live `409 Time Slot Conflict` rejection -> `Refresh Slots` -> booking cancellation & audit timeline -> admin resource management -> `390x844` mobile layout check (zero console/network errors, zero overflow).

## 4. Verified Measurable Results (Phases 6–8)
- Uncached real-MySQL parallel concurrency test (`go test -count=1 -p 1 -race -v ./...` — `20` simultaneous goroutines requesting overlapping `[14:00, 15:00)` on the same resource): **`201 Created = 1`**, **`409 Conflict = 19`**, confirmed MySQL row count = `1` (`13.50s`, `-race` enabled).
- Non-overlapping parallel batch (`10` simultaneous goroutines requesting disjoint 30-minute slots): `10/10` succeeded (`201 Created`).
- Full Go `-race` test suite (Phase 11 uncached run): `internal/app` (`22.428s`), `internal/bookings` (`1.821s`), and `internal/httpapi` (`1.437s`) passed with `0` race detector warnings.
- Frontend verification: `eslint .`, `prettier --check`, `tsc --noEmit`, `vitest run` (`5/5` passed in `1.18s`), and `vite build` (`164ms`) all passed with `0` errors.
- Remote GitHub Actions CI ([`50088571576`](https://github.com/AmriteshRanjan05/nexus_resource_booking/actions/runs/50088571576)): `frontend` (`21s`), `docker` (`37s`), and `backend` (`40s` with real MySQL 8.4 & `-race`) all passed on `main`.

## 5. Safe Resume Claims (Verified in Nexus)
- Built a concurrency-safe Resource Booking & Scheduling platform in **Go (`net/http`, `database/sql`)**, **MySQL 8.4 (InnoDB)**, and **React/TypeScript**, using `SELECT ... FOR UPDATE` parent-row locking and half-open UTC interval overlap checks (`start_at < req.end AND end_at > req.start`).
- Verified concurrency correctness under `go test -race` against live MySQL: `20` parallel overlapping booking requests deterministically resolved to `1` confirmed reservation and `19` `409 Conflict` responses, while preserving idempotent retries (`Idempotency-Key`) and ACID audit rollbacks.
