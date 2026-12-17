# Architecture — Nexus

## 1. High-Level Architecture

```text
+-------------------------------------------------------------------+
|                     React + TypeScript + Vite                     |
|           (Availability Slots, Booking Form, Conflict UX)         |
+---------------------------------+---------------------------------+
                                  | HTTPS / JSON + HttpOnly Cookie + Idempotency-Key
                                  v
+-------------------------------------------------------------------+
|                  Go Backend (net/http ServeMux)                   |
|  Middleware: Security Headers, CORS, Request ID, slog, Auth/RBAC  |
|  ---------------------------------------------------------------  |
|  Handlers -> Services -> Repositories (database/sql)              |
|  Critical Booking Path:                                           |
|    Tx Begin -> SELECT resource FOR UPDATE -> Idempotency Check -> |
|    Availability Check -> Overlap Check -> Insert + Audit -> Commit|
+---------------------------------+---------------------------------+
                                  | go-sql-driver/mysql (UTC DSN)
                                  v
+-------------------------------------------------------------------+
|                      MySQL 8.x (InnoDB)                           |
|  Row-level exclusive locks on `resources.id` serialize same-      |
|  resource writes while allowing unrelated resources in parallel.  |
+-------------------------------------------------------------------+
```

## 2. Go Backend Structure (`backend/`)

```text
backend/
├── cmd/
│   ├── api/             # HTTP server entrypoint + graceful shutdown
│   └── migrate/         # Optional migration CLI / startup runner
├── internal/
│   ├── config/          # Typed env loading & validation
│   ├── database/        # MySQL pool setup, migration runner, tx helper
│   ├── httpapi/         # Router, middleware (auth, RBAC, logging, recovery, CORS)
│   ├── auth/            # Registration, login, Argon2/bcrypt, HttpOnly sessions
│   ├── resources/       # Resource CRUD, categories, availability windows, search
│   ├── bookings/        # Transactional booking creation, locking, overlap, cancel
│   └── audit/           # Booking audit history queries
├── migrations/          # Versioned *.up.sql / *.down.sql files
├── docs/                # openapi.yaml
├── go.mod
└── go.sum
```

## 3. Concurrency & Locking Architecture (Pre-Implementation Spec)
1. **Why `SELECT ... FOR UPDATE` on `resources` instead of only a Go `sync.Mutex`?**
   - An in-process `sync.Mutex` protects only a single Go server instance and fails if two backend replicas run behind a load balancer.
   - Locking the parent `resources` row in MySQL (`SELECT id, is_active, timezone FROM resources WHERE id = ? FOR UPDATE`) works across multiple Go instances, serializes writes *per resource* (Booking Resource A never blocks Booking Resource B), and relies on InnoDB gap-free parent-row locking rather than fragile gap locks on empty `bookings` ranges!
2. **Why does parent-row locking beat pure `SELECT ... FROM bookings ... FOR UPDATE`?**
   - When a resource has zero bookings for a time range, `SELECT ... FROM bookings WHERE ... FOR UPDATE` uses InnoDB gap/next-key locks that can still cause deadlocks when two concurrent transactions acquire shared/gap intentions and both attempt `INSERT`.
   - Acquiring an exclusive `X` lock on the existing `resources` row *first* forces strict serialization for that `resource_id`, completely preventing concurrent gap-lock insert deadlocks on `bookings`.
3. **Half-Open Interval Math `[start_at, end_at)`:**
   - Two intervals `[S1, E1)` and `[S2, E2)` overlap iff `S1 < E2 AND E1 > S2`.
   - Adjacent bookings `[10:00, 11:00)` and `[11:00, 12:00)` satisfy `10:00 < 12:00` (true) and `11:00 > 11:00` (false) -> **no overlap**, both succeed.
4. **Deadlock / Lock-Wait Handling:**
   - Keep transactions short (no external HTTP calls inside `tx`), order locks consistently, and map conflict/timeout errors cleanly (`409 Conflict` for overlap, `503`/`409` on transient lock error or optional bounded retry on MySQL error `1213`).
5. **Idempotency:**
   - Clients send `Idempotency-Key` header (UUID) on `POST /api/v1/bookings`. Inside the same transaction, `(user_id, idempotency_key)` is checked against `bookings`/`idempotency_keys`; retries return the original booking rather than duplicating or conflicting with itself.
