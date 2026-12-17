# API Specification Overview — Nexus

Base URL: `/api/v1` (OpenAPI 3.1 documented in `backend/docs/openapi.yaml`).

## Conventions
- **Auth:** `HttpOnly` session cookie (`nexus_session`).
- **Timestamps:** ISO-8601 / RFC3339 in UTC (e.g. `2026-12-20T10:00:00Z`).
- **Error Response:** `{ "error": { "code": "BOOKING_CONFLICT", "message": "...", "requestId": "..." } }`

## Endpoints

### Health & OpenAPI
- `GET /api/v1/health` — Verifies Go server uptime and MySQL `PingContext`.
- `GET /api/docs.yaml` — Serves OpenAPI 3.1 YAML specification.

### Authentication
- `POST /auth/register` — Register member account (`admin` role reserved for seed/admin).
- `POST /auth/login` — Authenticate and set `HttpOnly` session cookie.
- `POST /auth/logout` — Revoke session and clear cookie.
- `GET /auth/me` — Current authenticated user profile & role.

### Resources
- `GET /resources` — Search & paginate resources (`category`, `activeOnly`, `search`, `page`, `limit`).
- `POST /resources` — Create resource + availability windows (`admin` only).
- `GET /resources/{id}` — Resource details & availability windows.
- `PATCH /resources/{id}` — Update details, availability windows, or `is_active` (`admin` only).
- `GET /resources/{id}/availability?from=...&to=...` — Return availability windows and booked intervals (active bookings only; cancelled excluded).

### Bookings (Concurrency-Critical)
- `POST /bookings` — Create reservation inside MySQL transaction (`SELECT ... FOR UPDATE` on resource). Supports `Idempotency-Key` header. Returns `201 Created` on win or `409 Conflict` on overlap/inactive resource.
- `GET /bookings` — List bookings (`mine=true` for current user, or all for `admin`; filters: `status`, `resourceId`, `from`, `to`, `page`, `limit`).
- `GET /bookings/{id}` — Booking details + audit history (owner or `admin`).
- `POST /bookings/{id}/cancel` — Transactional cancellation (`owner` or `admin`), updates status to `cancelled` and logs `CANCELLED` audit event.
- `GET /dashboard/summary` — Real MySQL counts (active resources, upcoming reservations, user/org totals, recent cancellations/bookings).
