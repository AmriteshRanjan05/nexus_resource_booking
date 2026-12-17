# Resume Evidence — Nexus

Strict honesty policy: Only move items to **Implemented**, **Tested**, or **Verified Measurable Results** after code exists and tests/commands have actually run.

## 1. Planned Features (Phases 6–8)
- User authentication & `admin` / `member` RBAC
- Resource management & availability windows
- Transactional booking engine using `SELECT ... FOR UPDATE` on `resources`, half-open UTC overlap validation, `Idempotency-Key` support, cancellation, and audit history
- Multi-goroutine real-MySQL concurrency race tests (`go test -race`) and full React frontend

## 2. Implemented Features (Phase 5)
- Independent Go `1.27.5` (`net/http`, `database/sql`, `slog`) + React 19 + TypeScript + Vite 8 + Tailwind CSS v4 repository scaffold
- Docker Compose MySQL 8.4 (`nexus` and `nexus_test` on port `3307`) + embedded SQL migration runner (`embed.FS` + `schema_migrations`)
- Security/CORS/request-ID/panic-recovery middleware, `/api/v1/health` DB ping endpoint, base React status shell, and GitHub Actions CI workflow

## 3. Tested Features (Phase 5)
- Go `go test -race` integration smoke test against real Docker MySQL 8.4 (`TestHealthAndNotFoundWithRealMySQL`, `2/2` subtests passed)
- Frontend Vitest shell tests (`2/2` passed) and production build (`161ms`)

## 4. Verified Measurable Results
- Backend: `go test -race -v ./...` passed (`1.209s`); `go vet` and `go build` passed.
- Frontend: `vitest run` (`2/2` passed in `953ms`), `eslint`, `prettier`, `tsc`, `vite build` passed; `0` npm audit vulnerabilities.

## 5. Safe Resume Claims Today
- **Too early for Nexus resume bullets yet.** Core concurrency-safe booking transactions and multi-goroutine MySQL race tests will be implemented and verified in Phase 6.
