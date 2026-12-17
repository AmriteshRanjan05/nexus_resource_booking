# Interview Demonstration Script — Nexus

Use this 3-minute walkthrough during backend/system-design interviews to prove Nexus prevents double-booking under true concurrency.

## 0. Pre-Demo Startup (~30 seconds)
```bash
cd nexus-resource-booking
docker compose up -d --wait
cd backend && go run ./cmd/seed && go run ./cmd/api
# New terminal:
cd frontend && npm run dev
```

## 1. Live Availability & `409 Conflict` Recovery Demo (60s)
1. Open `http://localhost:5174`, click **Demo Admin** (`admin@nexus.dev` / `ChangeMe-123!`), and sign in to view live MySQL counts on **Dashboard**.
2. Open **Resources -> Conference Room Atlas**, select date `2026-12-18` (where `10:00 - 11:00 UTC` is already booked), and attempt to reserve `10:00 - 11:00 UTC`.
3. Show the immediate **`Time Slot Conflict (409)`** warning and click **Refresh Slots** to reload live booked intervals; then select an adjacent slot (`11:00 - 12:00 UTC`) to demonstrate half-open interval math `[start, end)` succeeds.

## 2. Live 20-Goroutine Race Proof Against Real MySQL (60s)
```bash
cd backend
go test -count=1 -p 1 -race -v ./internal/app -run TestConcurrentOverlappingBookingsRealMySQL
```
Explain while it runs:
- Launches **20 simultaneous goroutines** behind a channel barrier (`close(startGate)`), all calling `POST /api/v1/bookings` for `[14:00, 15:00)` on the same resource.
- MySQL InnoDB locks the parent `resources` row (`SELECT ... FROM resources WHERE id = ? FOR UPDATE`), serializing writes per resource without InnoDB gap-lock deadlocks or single-instance `sync.Mutex` limits.
- Expected printed output: `Overlapping concurrency result (20 goroutines): 201 Created=1, 409 Conflict=19`, plus `10/10` parallel non-overlapping slots accepted.
