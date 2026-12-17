# Learning Notes & Interview Guide — Nexus

This document captures Golang, concurrency, MySQL locking, and distributed-system concepts learned while building Nexus.

## Core Topics Planned for Deep Study During Phases 5–8
1. **Go Fundamentals & `net/http`:** Interfaces (`http.Handler`), middleware chaining, `context.Context` cancellation/timeouts passed down to `ExecContext`/`QueryContext`, error wrapping (`errors.Is`/`errors.As`).
2. **Goroutines & Races vs Database Concurrency:** Why `go test -race` detects in-memory data races, while DB double-booking is a *logical race condition* between transactions across connections/processes.
3. **In-Memory `sync.Mutex` vs `SELECT ... FOR UPDATE`:** Why a single-process mutex breaks under horizontal scaling (2+ API replicas) and crashes, whereas InnoDB row locks protect the shared source of truth.
4. **MySQL Isolation Levels & Gap Locks:** How `REPEATABLE READ` vs `READ COMMITTED` behave, why parent-row `SELECT ... FOR UPDATE` on `resources` prevents empty-range gap-lock deadlocks on `bookings`.
5. **Interval Overlap Predicate:** Mathematical proof of `existing.start < requested.end AND existing.end > requested.start` for half-open intervals `[start, end)`.
6. **Idempotency Keys:** Handling client retries safely under network timeouts without double-booking or confusing the user with a self-conflict.

*(Detailed concept explanations, failure scenarios, and interview Q&A will be populated during Phases 5–8.)*
