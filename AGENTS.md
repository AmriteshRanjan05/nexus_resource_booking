# AGENTS.md — Nexus (`nexus-resource-booking`)

Permanent engineering and workflow instructions for every AI session working in this repository.

## 1. Repository Identity & Scope
- **Product:** Nexus — Universal Resource Booking and Scheduling Platform.
- **Repository boundary:** This directory is an independent Git repository (`main` branch). Never merge it with `flowforge-workflow-platform` or put both inside one Git repo.
- **Unrelated repo rule:** Never touch `/Users/amriteshranjan/Projects/sop-workflow-platform`.
- **Target domains:** Industry-agnostic shared resources (meeting rooms, university labs, equipment, vehicles, sports facilities, shared offices, appointments).

## 2. Session Resumption Protocol
Before writing or editing code in any session:
1. Read `../WORKSPACE_CONTEXT.md`
2. Read `../BUILD_ROADMAP.md`
3. Read this `AGENTS.md`
4. Read `docs/PROJECT_BRIEF.md`
5. Read `docs/BUILD_STATUS.md`
6. Read `docs/DECISIONS.md`
7. Check `git status` and `git log -n 10 --oneline`
8. Resume strictly from the exact next incomplete task in `docs/BUILD_STATUS.md`.

## 3. Technology Stack & Constraints
- **Frontend:** React, TypeScript, Vite, Tailwind CSS, React Router, Lucide icons, Vitest + React Testing Library.
- **Backend:** Go (`net/http` standard library router — Go 1.22+ method/path routing), `database/sql`, `github.com/go-sql-driver/mysql`, `log/slog`, `golang.org/x/crypto`. Pin Go version in `go.mod`.
- **Database:** MySQL 8.x (InnoDB).
- Avoid heavy web frameworks (Gin/Echo/Fiber) or ORMs (GORM) unless a concrete engineering need is documented in `docs/DECISIONS.md`. Using `database/sql` keeps transaction boundaries and `SELECT ... FOR UPDATE` locks explicit and interview-defensible.

## 4. Concurrency & Transaction Safety Rules (Critical)
- **Single locking strategy across all booking write paths:**
  1. `BEGIN` transaction on `*sql.Tx`
  2. `SELECT ... FROM resources WHERE id = ? FOR UPDATE` (locks the resource row in InnoDB)
  3. Validate idempotency key (if provided)
  4. Verify resource `is_active = TRUE` and requested `[start_at, end_at)` satisfies availability windows
  5. Check overlapping active bookings (`status IN ('pending', 'confirmed') AND start_at < ? AND end_at > ?`)
  6. Insert booking + audit record and `COMMIT` (or `Rollback` and return `409 Conflict`).
- Never rely on an application-level pre-check outside the transaction.
- Normalize all persisted datetimes to UTC (`DATETIME(3)` / `parseTime=true&loc=UTC` in DSN).
- Cancelled bookings (`status = 'cancelled'`) MUST NOT block availability.

## 5. Security & Error Rules
- Never commit `.env`, secrets, or credentials. Keep `.env.example` placeholder-only.
- Return consistent JSON error payloads without leaking internal SQL/stack traces.
- Enforce authentication and `admin` vs `member` authorization server-side.

## 6. Testing & Verification Rules
- Concurrency and overlap tests MUST execute against a real MySQL instance, with `go test -race ./...` enabled.
- Never claim tests passed without running them and recording actual output in `docs/BUILD_STATUS.md` and `docs/RESUME_EVIDENCE.md`.
