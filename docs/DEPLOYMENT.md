# Deployment & Production Readiness Guide — Nexus

> **Deployment Status Note:** Nexus has been verified locally (Go 1.27 `net/http` + Docker MySQL 8.4 + React/Vite) and packaged into multi-stage Docker images. **No paid AWS resources have been provisioned or deployed**; the AWS section below is a production reference architecture ready for deployment after account approval.

---

## 1. Production Configuration Review

| Setting / Component | Development | Production Requirement | Source Reference |
|---|---|---|---|
| `APP_ENV` | `development` | `production` (enables `Secure` flag on `nexus_session`, requires HTTPS `CORS_ORIGIN` and `DB_SSL_MODE=verify_full`) | `backend/internal/config/config.go` |
| `DB_DSN` | `127.0.0.1:3307/nexus` | RDS MySQL endpoint with `parseTime=true&loc=UTC&multiStatements=true` (`skip-verify` explicitly rejected) | `backend/internal/database/tls.go`, `mysql.go` |
| `DB_SSL_MODE` / `DB_SSL_CA_PATH` | `disabled` | `verify_full` using `/etc/ssl/certs/rds-global-bundle.pem` (`RegisterMySQLTLSConfig("rds", ...)`, CA + hostname verification) | `backend/internal/database/tls.go`, `backend/certs/rds-global-bundle.pem` |
| `CORS_ORIGIN` | `http://localhost:5174` | Exact HTTPS origin(s), comma-separated; wildcards and `http://` rejected in production | `backend/internal/config/config.go`, `httpapi/middleware.go` |
| Logging | `log/slog` JSON handler | JSON stdout (`slog.NewJSONHandler`) -> CloudWatch Logs | `backend/cmd/api/main.go` |
| Proxy & Rate Limit | `TRUST_PROXY=false`, `TRUST_PROXY_HOPS=0`, `MemoryRateLimiter` | Set **`TRUST_PROXY=true`**, **`TRUST_PROXY_HOPS=1`** (ALB -> ECS) or **`2`** (CloudFront -> ALB -> ECS), and **`TRUSTED_PROXY_CIDRS`** (e.g. VPC CIDR `10.0.0.0/16`) so right-to-left XFF resolution rejects spoofed headers; swap `RateLimiterStore` with Redis for multi-task limits | `backend/internal/httpapi/ratelimit.go`, `config/config.go` |
| CSRF & Media Type | Same-origin localhost | Same-origin CloudFront (`VITE_API_BASE_URL=/api/v1`) or same-registrable-domain subdomains (`Sec-Fetch-Site` rejects `cross-site`) | `backend/internal/httpapi/middleware.go` |
| Migration Lock | `GET_LOCK` (`15s` timeout) | `RunMigrationsWithLock` runs DDL on a single dedicated `*sql.Conn` with `GET_LOCK` / `RELEASE_LOCK` cleanup | `backend/internal/database/mysql.go` |
| Demo Seed Guard | Allowed when `APP_ENV=development` | Refused in `APP_ENV=production` unless `ALLOW_DEMO_SEED=true` and `SEED_DEMO_PASSWORD` >= 12 chars | `backend/internal/database/seed.go` |
| Timezone Data | Host macOS `/usr/share/zoneinfo` | Alpine `tzdata` package installed in runtime image for `time.LoadLocation()` | `backend/Dockerfile` |
| Security Headers | Middleware defaults | `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `Content-Security-Policy` | `backend/internal/httpapi/middleware.go` |
| Health Check | `GET /api/v1/health` | Runs `db.PingContext(ctx)` against MySQL; ALB check every 30s | `backend/internal/app/router.go`, `backend/Dockerfile` |
| Graceful Shutdown | `SIGINT` / `SIGTERM` | `srv.Shutdown(5s)` drains active HTTP booking transactions before `db.Close()` | `backend/cmd/api/main.go` |

### Secret Hygiene Checklist
- `.gitignore` ignores `.env`, built Go binaries, `node_modules/`, and Vite `dist/`.
- `backend/.env.example` and `frontend/.env.example` contain placeholders only.
- `sessions.token_hash` stores SHA-256 hashes (never raw session tokens in DB logs or responses).

---

## 2. Docker Packaging & Evaluation

Nexus includes hardened multi-stage containers:
- [`backend/Dockerfile`](../backend/Dockerfile): `golang:1.27-alpine` compiles static `CGO_ENABLED=0` Linux binaries (`nexus-api` and `nexus-seed`); `alpine:3.21` runtime installs `ca-certificates` and **`tzdata`** (essential for `time.LoadLocation()` across non-UTC resource timezones), runs as non-root `nexus`, and enables a `/api/v1/health` `HEALTHCHECK`.
- [`frontend/Dockerfile`](../frontend/Dockerfile): `node:22-alpine` compiles the Vite bundle and serves it from `nginx:1.27-alpine` with SPA fallback routing and long-lived immutable asset headers.

### Build & Run Locally
```bash
docker build -t nexus-backend:latest ./backend
docker build --build-arg VITE_API_BASE_URL=http://localhost:8080/api/v1 -t nexus-frontend:latest ./frontend
```

**Why Docker adds value:** Compiles a tiny deterministic Linux Go binary (~20–30 MB final image) with explicit `tzdata` support so timezone math behaves identically locally, in CI, and on AWS.

---

## 3. AWS Reference Architecture (Unprovisioned Blueprint)

```text
Concurrent Clients (HTTPS)
   │
   ├──▶ Amazon CloudFront + S3 (Private Bucket, OAC)
   │       └─ Serves static React/Vite bundle (`frontend/dist`)
   │
   └──▶ Application Load Balancer (HTTPS via ACM)
           └─ Health Check: GET /api/v1/health (200 OK)
           ▼
        AWS ECS Fargate (Private Subnets, 2+ Go API Tasks)
           ├─ Image: ECR `nexus-backend` (Port 8080)
           ├─ Multi-Instance Concurrency Safety:
           │   Mutual exclusion uses InnoDB `SELECT ... FOR UPDATE` in MySQL,
           │   NOT in-memory Go mutexes — scaling to N tasks stays conflict-safe!
           └─ Secrets: AWS Secrets Manager (`DB_DSN`) + CloudWatch Logs (`slog` JSON)
           ▼
        Amazon RDS for MySQL 8.x (InnoDB, UTC Parameter Group, Multi-AZ)
           ├─ `resources` parent-row X-locks serialize per-resource booking writes
           └─ Automated backups + KMS encryption + SG locked to ECS SG
```

### Multi-Replica Concurrency Note for Interviews
Because Nexus acquires row-level `FOR UPDATE` locks inside MySQL (`internal/bookings/service.go`) and checks `Idempotency-Key` in `bookings`, horizontally scaling the Go API behind an ALB from `1` container to `10` containers does **not** re-introduce double-booking races — unlike an in-process `sync.Mutex`.

---

## 4. Kubernetes Evaluation — Does EKS Add Value Here?

**Assessment: No — Kubernetes (Amazon EKS) is intentionally NOT recommended at Nexus's current scale.**

| Criterion | Nexus Reality | ECS Fargate Fit | Kubernetes (EKS) Overhead |
|---|---|---|---|
| Workload Shape | 1 stateless Go binary + 1 RDS MySQL + S3/CloudFront | Zero cluster management; fast rolling deploys & ALB health checks | Control plane fee (`~$73/mo`), kube-proxy/CNI tuning, Ingress controller ops |
| Concurrency Control | Handled inside MySQL InnoDB (`SELECT ... FOR UPDATE`) | Any container count behaves identically behind ALB | Kubernetes provides zero extra transactional safety over Fargate |
| Team & Interview Signal | Honest engineering judgment over resume-driven complexity | Clean, cost-aware AWS architecture | Adding K8s YAML just for buzzwords increases failure surface without benefit |

**When to revisit Kubernetes:** Only if Nexus expands into a distributed suite of independently scaled services (e.g., notification workers, external calendar-sync consumers, multi-region sharded schedulers) or requires custom Kubernetes operators / multi-cloud portability.

---

## 5. CI/CD Pipeline

[`.github/workflows/ci.yml`](../.github/workflows/ci.yml) runs on every push/PR to `main`:
1. **`backend` job:** Provisions MySQL 8.4 service container -> `go vet ./...` -> `go build ./...` -> `go test -p 1 -race -v ./...` (executes real-MySQL `TestConcurrentOverlappingBookingsRealMySQL` with `-race` enabled).
2. **`frontend` job:** `npm ci` -> `lint`, `format:check`, `typecheck`, `test`, `build`.
3. **`docker` job:** Verifies multi-stage `backend/Dockerfile` and `frontend/Dockerfile` build cleanly.
