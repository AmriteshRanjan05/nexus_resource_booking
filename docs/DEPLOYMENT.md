# Deployment Guide — Nexus

## 1. Local Development (Planned for Phase 5+)
- Docker Compose will run MySQL 8 (InnoDB) with persistent volume and healthcheck.
- Go backend runs via `go run ./cmd/api` with `DB_DSN` in `backend/.env` (never committed).
- Frontend runs via `npm run dev` (`vite`).

## 2. Production / AWS Reference Architecture (Planned for Phase 9)
- **Compute:** Statically compiled Go binary container on AWS ECS Fargate / EC2 behind ALB. Because locking is enforced in MySQL (`SELECT ... FOR UPDATE`), multiple Go API replicas remain concurrency-safe.
- **Database:** Amazon RDS for MySQL (InnoDB, UTC timezone, Multi-AZ in production).
- **Frontend:** Vite static bundle on S3 + CloudFront.
- **Note:** No AWS resources have been provisioned or deployed yet; do not claim live deployment until verified.
