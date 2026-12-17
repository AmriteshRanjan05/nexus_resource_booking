# Security & Threat Model — Nexus

## 1. Authentication, Sessions & Extensible Rate Limiting
- **Password storage:** `golang.org/x/crypto/bcrypt` (cost `10`). Never stored or logged in plaintext.
- **Session transport:** Cryptographically random 256-bit tokens (`crypto/rand`) stored as SHA-256 hashes in `sessions.token_hash`, delivered in `HttpOnly`, `SameSite=Lax`, `Secure` (when `APP_ENV=production`) cookies.
- **Rate limiting (`backend/internal/httpapi/ratelimit.go` + `internal/auth/handler.go`):**
  - `RateLimiterStore` interface decouples rate-limit storage from auth handlers so a shared **Redis-backed store** can replace the default store cleanly later.
  - `MemoryRateLimiter` provides a thread-safe (`sync.Mutex`) sliding window with periodic background eviction (`CleanupExpired` / `StartCleanup`).
  - `POST /api/v1/auth/register`: per-IP limit (`30` req / 15m default).
  - `POST /api/v1/auth/login`: per-IP limit (`60` req / 15m) + per-account limit (`10` req / 15m keyed by `SHA-256("auth:login:acct:" + normalizedEmail)`). Buckets expire cleanly after 15 minutes (no permanent lockouts), never store raw email addresses in keys or logs, and increment identically for existing and non-existent emails to prevent account enumeration (`429 RATE_LIMITED`).
  - **Single-instance limitation:** `MemoryRateLimiter` enforces per-instance limits only; scaling Nexus beyond 1 API container behind an ALB requires a Redis `RateLimiterStore`.
- **Trusted Proxy (`TRUST_PROXY`):** Defaults to `false`, using `r.RemoteAddr` and ignoring forged `X-Forwarded-For` headers unless explicitly enabled behind an AWS ALB (`TRUST_PROXY=true`).

## 2. CSRF & Content-Type Threat Model
- **Primary controls:** `HttpOnly` + `SameSite=Lax` cookies + strict `CORS_ORIGIN`.
- **Origin & Fetch Metadata middleware (`backend/internal/httpapi/middleware.go`):**
  - On unsafe methods (`POST`, `PATCH`, `PUT`, `DELETE`): rejects `Sec-Fetch-Site: cross-site`, mismatched `Origin` (or `Referer` origin fallback) against `CORS_ORIGIN`, and `Sec-Fetch-Site: same-site` requests carrying `nexus_session` without a valid matching `Origin` -> **`403 CSRF_FORBIDDEN`**.
  - **Missing-Origin behavior:** Direct non-browser API clients (`curl`, Go HTTP tests) omit `Origin`/`Sec-Fetch-Site` and remain supported.
  - **Content-Type check (`DecodeJSON` in `response.go`):** Enforces `Content-Type: application/json` (`415 UNSUPPORTED_MEDIA_TYPE`) on every JSON-body endpoint while leaving bodyless endpoints (`/auth/logout`, `/bookings/{id}/cancel`) functional.

## 3. SQL Injection & Authorization Controls
- All MySQL queries use parameterized placeholders (`?`) via `database/sql`.
- Resource search (`resources.Service.List`) escapes LIKE wildcards using **`ESCAPE '!'`** (`!`, `%`, `_` -> `!!`, `!%`, `!_`) so literal `%` and `_` match literally regardless of MySQL `NO_BACKSLASH_ESCAPES` SQL mode.
- Booking details and cancellation enforce `ownerID == actor.ID || actor.Role == "admin"` inside `bookings.Service`.

## 4. Dependency Vulnerability Status
- **Go backend:** `govulncheck ./...` reported **`No vulnerabilities found.`** across Go `1.27.5` stdlib and module dependencies (`go-sql-driver/mysql v1.11.0`, `google/uuid v1.6.0`, `golang.org/x/crypto v0.62.0`).
- **Frontend:** `npm audit` reported **`0` vulnerabilities**.
