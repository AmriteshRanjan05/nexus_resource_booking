# Nexus — Universal Resource Booking and Scheduling Platform

Nexus is an industry-agnostic resource scheduling and reservation platform built with **Go (`net/http`, `database/sql`)**, **MySQL 8.4 (InnoDB)**, **React 19**, **TypeScript**, and **Tailwind CSS** — engineered around deterministic concurrency control (`SELECT ... FOR UPDATE` row locking inside ACID transactions) to prevent double-booking under parallel load.

![Nexus Architecture](assets/architecture.svg)

## Why Nexus Matters

Shared resources — conference rooms, university lab equipment, studio gear, vehicles, sports courts, and consultation slots — fail under naive "check availability in app code, then insert" logic when concurrent requests collide. Nexus solves this inside MySQL InnoDB:

1. Start an ACID transaction (`*sql.Tx`).
2. Acquire an exclusive row lock on the parent resource: `SELECT ... FROM resources WHERE id = ? FOR UPDATE`.
3. Validate `Idempotency-Key` (`UNIQUE (user_id, idempotency_key)` + SHA-256 request hash) so safe retries return `200 OK` and payload mismatches return `409 IDEMPOTENCY_CONFLICT`.
4. Verify the resource is active and `[start_at, end_at)` fits configured IANA-timezone availability windows.
5. Check half-open UTC interval overlap (`existing.start_at < requested.end_at AND existing.end_at > requested.start_at`) against non-cancelled bookings.
6. Insert the reservation + audit log row and `COMMIT` (or roll back cleanly and return `409 Conflict`).

Parent-row locking serializes competing writes *per resource* while keeping bookings across different resources parallel and eliminating InnoDB gap-lock deadlocks on empty date ranges.

## Verified Engineering Metrics

- **Parallel Concurrency Stress Test (`go test -count=1 -p 1 -race -v ./...` against live MySQL 8.4 `nexus_test`):**
  - `20` simultaneous HTTP goroutines attempting overlapping `[14:00, 15:00)` reservations on the same resource -> **`1` winner (`201 Created`)**, **`19` rejected (`409 Conflict`)**, **`1` confirmed row persisted** in MySQL (`13.50s`).
  - `10` simultaneous goroutines booking non-overlapping 30-minute intervals -> **`10/10` (`201 Created`)**.
  - Mid-transaction failure simulation (`TestBookingRollbackOnMidTransactionFailure`) -> clean rollback with **`0` orphan rows** across `bookings` and `booking_audit_logs`.
- **Frontend Verification (`vitest`, `eslint`, `tsc`, `vite build`):**
  - `5/5` component integration tests passing, `0` lint/type errors, responsive mobile & desktop layouts verified in a live browser against the Go API and MySQL.

## Screenshots

### Scheduling Dashboard (Live MySQL Aggregates)
![Nexus Dashboard](assets/dashboard.png)

### Availability Calendar & `409 Conflict` UX
![Nexus Availability Grid and 409 Conflict UX](assets/resource-booking.png)

## Tech Stack

- **Backend:** Go `1.27` (`net/http` ServeMux, `database/sql`, `go-sql-driver/mysql`, `log/slog`, `golang.org/x/crypto/bcrypt`), embedded SQL migrations (`embed.FS`), OpenAPI 3.1 YAML (`GET /api/docs.yaml`).
- **Database:** MySQL `8.4` InnoDB (`parseTime=true&loc=UTC`, explicit indexes, FK & CHECK constraints).
- **Frontend:** React `19`, TypeScript, Vite `8`, Tailwind CSS `v4`, React Router, Lucide icons, Vitest + React Testing Library.

## Local Setup

### 1. Start MySQL 8.4 (Port `3307`)

```bash
docker compose up -d --wait
```

Starts `nexus-mysql` on `localhost:3307` and initializes both `nexus` and `nexus_test`.

### 2. Configure, Seed & Run Go Backend

```bash
cd backend
cp .env.example .env
go run ./cmd/seed
go run ./cmd/api
```

- Health check: `GET http://localhost:8080/api/v1/health`
- OpenAPI YAML: `GET http://localhost:8080/api/docs.yaml`

Seeded local accounts (password: `ChangeMe-123!`):
- `admin@nexus.dev` (`admin` role)
- `member@nexus.dev` (`member` role)
- `alex@nexus.dev` (`member` role)

### 3. Run the React Frontend

```bash
cd frontend
cp .env.example .env
npm install
npm run dev
```

Open `http://localhost:5174`.

## Verification Commands

### Backend (Go + Real MySQL `-race` Tests & Coverage)
```bash
cd backend
go vet ./...
go build ./...
go test -count=1 -p 1 -race -coverpkg=./internal/... -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
```

### Frontend & Playwright E2E + Axe Accessibility
```bash
cd frontend
npm run lint
npm run format:check
npm run typecheck
npm run test:coverage
npm run build

# Real Chromium E2E + @axe-core/playwright against Go API (:8080), Vite preview (:5174), and MySQL (:3307)
npx playwright install chromium   # once locally
npm run test:e2e
```
Note: Ensure MySQL is running and seeded (`go -C ../backend run ./cmd/seed`) and `npm run build` is up to date before running `npm run test:e2e`; GitHub Actions runs `backend`, `frontend`, `e2e`, and `docker` jobs automatically on every push to `main`.

## Documentation

- [Project Brief](docs/PROJECT_BRIEF.md)
- [Architecture & Concurrency Design](docs/ARCHITECTURE.md)
- [Architectural Decisions (ADRs)](docs/DECISIONS.md)
- [Database Schema](docs/DATABASE_SCHEMA.md)
- [API Specification](docs/API_SPECIFICATION.md)
- [Test Plan & Execution Log](docs/TEST_PLAN.md)
- [Build Status](docs/BUILD_STATUS.md)
- [Learning Notes & Interview Guide](docs/LEARNING_NOTES.md)
- [Resume Evidence](docs/RESUME_EVIDENCE.md)
- [Deployment Guide](docs/DEPLOYMENT.md)
- [Security & Threat Model](docs/SECURITY.md)
- [Interview Demo Script](docs/DEMO_SCRIPT.md)
