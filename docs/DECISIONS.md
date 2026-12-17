# Architectural Decisions — Nexus

## ADR-001: Go Standard Library `net/http` + `database/sql` (No Heavy Framework / ORM)
- **Context:** Nexus highlights Go fundamentals, explicit SQL transactions, and `SELECT ... FOR UPDATE` locking.
- **Decision:** Use Go `1.22+` `net/http` `ServeMux` with method/path routing and `database/sql` + `go-sql-driver/mysql`.
- **Trade-offs:** Zero magic, explicit SQL and transaction boundaries, small binary, easy interview walkthrough; requires writing small JSON encode/decode and middleware helpers directly.

## ADR-002: Parent-Row `SELECT ... FOR UPDATE` on `resources`
- **Context:** Concurrent `POST /api/v1/bookings` requests on the same resource can both see "no overlapping booking" and both insert unless serialized.
- **Decision:** Lock the target `resources` row with `SELECT ... FROM resources WHERE id = ? FOR UPDATE` inside `BEGIN ... COMMIT` before checking availability, idempotency, and overlap.
- **Trade-offs:** Prevents InnoDB gap-lock deadlocks on empty ranges and scales across multiple Go API instances (unlike in-memory Go mutexes); serializes writes per `resource_id`, which is ideal because bookings for different resources remain parallel.

## ADR-003: Half-Open UTC Intervals `[start_at, end_at)`
- **Context:** Timezone mismatches and inclusive boundary ambiguity (`11:00` end vs `11:00` start) cause subtle scheduling bugs.
- **Decision:** Require RFC3339 timestamps at API boundary, normalize to UTC `DATETIME(3)` in MySQL (`parseTime=true&loc=UTC`), and evaluate overlap as `existing.start_at < requested.end_at AND existing.end_at > requested.start_at`.
- **Trade-offs:** Clean adjacent slots (`10:00–11:00`, `11:00–12:00`); frontend handles local timezone display formatting.

## ADR-004: Idempotency Key on Booking Creation
- **Context:** Network retries or double-clicks can resend the same `POST /api/v1/bookings` request.
- **Decision:** Support `Idempotency-Key` header scoped per `(user_id, idempotency_key)` checked inside the booking transaction.
- **Trade-offs:** Prevents duplicate bookings and false self-conflicts on retry; requires validating payload hash matches the original request.

## ADR-005: GitHub Repository Naming Alignment
- **Context:** Master prompt proposed `nexus-resource-booking`, while GitHub (`AmriteshRanjan05`) already had `nexus_resource_booking`. User confirmed continuing with existing repositories.
- **Decision:** Keep local directory as `nexus-resource-booking/` and push to `https://github.com/AmriteshRanjan05/nexus_resource_booking.git`.

## ADR-006: Isolated Docker MySQL Port (`3307`) for Local Development
- **Context:** FlowForge's Docker MySQL runs on `localhost:3306`.
- **Decision:** Map Nexus's Docker `mysql:8.4` container (`nexus-mysql`) to `localhost:3307` so both platforms can run simultaneously without port conflicts.

## ADR-007: Embedded Versioned SQL Migration Runner (`embed.FS`)
- **Context:** Need reproducible SQL migrations without adding heavy CLI runtime dependencies.
- **Decision:** Embed `backend/migrations/*.up.sql` via Go's `embed.FS` and track applied migrations in `schema_migrations` inside `internal/database/mysql.go` (using `multiStatements=true` in DSN).
- **Trade-offs:** Zero external migration binary required at startup or in Docker/CI; forward-only `.up.sql` execution in MVP keeps startup deterministic.

## ADR-008: Extensible RateLimiterStore, Origin/Fetch-Metadata CSRF & `LIKE ... ESCAPE '!'`
- **Context:** Auth endpoints needed IP + account-aware throttling without storing raw emails or coupling permanently to in-memory state, cookie auth needed sibling-subdomain/Fetch-Metadata CSRF defense without rewriting cookies to JWTs, and resource search needed literal `%`/`_` matching.
- **Decision:** Define `httpapi.RateLimiterStore` backed by `MemoryRateLimiter` (single-instance sliding window + cleanup ticker), gate `X-Forwarded-For` behind `TRUST_PROXY=false` default, validate `Origin`/`Sec-Fetch-Site` + `Content-Type: application/json` on JSON endpoints, and escape `%`/`_`/`!` via `ESCAPE '!'`.
- **Trade-offs:** `MemoryRateLimiter` is single-instance only (replace `RateLimiterStore` with Redis when scaling replicas horizontally); `ESCAPE '!'` operates identically regardless of MySQL `NO_BACKSLASH_ESCAPES`.

## ADR-009: Cross-Package Go Coverage (`-coverpkg=./internal/...`) & Playwright + Axe E2E
- **Context:** Standard per-package `go test -coverprofile` underreports coverage when integration tests live in `internal/app` and exercise handlers/services in `internal/auth`, `internal/resources`, `internal/bookings`, and `internal/httpapi`; additionally, Vitest mocked `fetch` tests do not exercise real cookie serialization or `409`/`429` flows against live MySQL.
- **Decision:** Measure backend statement coverage using `-coverpkg=./internal/...` (`64.9%` baseline), keep real MySQL concurrency + rollback integration tests under `go test -p 1 -race`, and execute Playwright + `@axe-core/playwright` tests serially against `cmd/api`, Vite preview, and seeded MySQL 8.4 in both local verification and `.github/workflows/ci.yml`.
- **Trade-offs:** Serial E2E execution (`workers: 1`) prevents shared-table contention and auth rate-limiter interference across parallel browser contexts while giving deterministic full-stack and accessibility verification.

## ADR-010: Registered RDS TLS Config, Dedicated-Connection `GET_LOCK`, and Right-to-Left Trusted Proxy Chain
- **Context:** Cloud audit identified three ECS/RDS blockers: (1) Alpine system trust store lacks Amazon RDS private root CAs, (2) multi-replica boot could race `RunMigrations` without a lock, and (3) `ClientIP` picked leftmost `X-Forwarded-For` which attackers can spoof unless right-to-left hop + CIDR boundaries are validated.
- **Decision:** Register named `"rds"` TLS 1.2+ config loading `certs/rds-global-bundle.pem` (`tls.Config` verifying CA + server hostname, rejecting `skip-verify`), acquire `GET_LOCK` and run `RELEASE_LOCK` via `defer` on a single dedicated `*sql.Conn`, and resolve viewer IPs in `ClientIPWithProxyConfig` by verifying `RemoteAddr` against `TrustedCIDRs` and peeling `TrustedHops - 1` right-hand proxy entries while stopping on malformed entries.
- **Trade-offs:** Live handshake against an actual AWS RDS endpoint cannot run until RDS is provisioned; local tests verify TLS CA/hostname enforcement using an ephemeral TLS server and real MySQL lock contention/release against Docker MySQL 8.4.

## ADR-012 — Phase 13B-2: RFC 7239 Forwarded Parsing, Authenticated Endpoint Rate Limits & DB/Server Bounds
- **Context:** Behind Vercel + AWS API Gateway HTTP API (`VPC Link`), HTTP API translates `X-Forwarded-For` into RFC 7239 `Forwarded`, and authenticated booking/resource/dashboard routes needed per-user throttling to protect `SELECT ... FOR UPDATE` row locks and shared `db.t4g.micro` connection headroom.
- **Decision:** Added bounded right-to-left RFC 7239 `Forwarded` parsing inside `ClientIPWithProxyConfig` when `X-Forwarded-For` is absent; added `APIRateLimitConfig` per-user limits across all authenticated routes sharing `RateLimiterStore`; tightened default auth limits (`25` register / `40` login per 15m); tuned RDS pool bounds (`MaxOpenConns=15`, `MaxIdleConns=8`); and explicitly added `ReadTimeout: 10s` via `NewHTTPServer`.
- **Trade-offs:** `MemoryRateLimiter` remains single-instance (`desired_count <= 1` until shared Redis `RateLimiterStore`), and `alpine:3.21.10` base image CVEs (`busybox`) require a base image bump before production ECR push.
