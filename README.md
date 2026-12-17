# Nexus — Universal Resource Booking and Scheduling Platform

Nexus is an industry-agnostic resource booking and scheduling platform built with **React**, **TypeScript**, **Tailwind CSS**, **Go (`net/http`, `database/sql`)**, and **MySQL 8.4 (InnoDB)** — engineered around deterministic concurrency control (`SELECT ... FOR UPDATE` row locking inside ACID transactions).

> **Current Build Status:** Phase 7 Complete (Go Backend, MySQL InnoDB Schema & Migrations, `SELECT ... FOR UPDATE` Concurrency Engine, Real-MySQL `-race` Tests, and Full React + TypeScript Frontend with UTC Availability Grid & `409 Conflict` UX). Phase 8 final browser QA and architecture polish next. See [docs/BUILD_STATUS.md](docs/BUILD_STATUS.md) and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Prerequisites

- Go 1.27+ (tested locally on `go1.27.5 darwin/arm64`)
- Node.js 22+ (tested locally on Node `v25.2.1`, npm `11.6.2`)
- Docker Desktop (for MySQL 8.4)

## Local Setup

### 1. Start MySQL 8.4 (Port `3307`)

```bash
docker compose up -d --wait
```

This starts `nexus-mysql` on `localhost:3307` and initializes `nexus` and `nexus_test` databases.

### 2. Run the Go Backend

```bash
cd backend
cp .env.example .env
go run ./cmd/seed
go run ./cmd/api
```

- Health check: `GET http://localhost:8080/api/v1/health`
- OpenAPI YAML: `GET http://localhost:8080/api/docs.yaml`

Seeded local development accounts (password: `ChangeMe-123!`):
- `admin@nexus.dev` (`admin` role)
- `member@nexus.dev` (`member` role)
- `alex@nexus.dev` (`member` role)

### 3. Run the Frontend

Open a second terminal:

```bash
cd frontend
cp .env.example .env
npm install
npm run dev
```

Frontend runs on `http://localhost:5174`.

## Verification Commands

### Backend
```bash
cd backend
go vet ./...
go build ./...
go test -p 1 -race -v ./...
```

### Frontend
```bash
cd frontend
npm run lint
npm run format:check
npm run typecheck
npm test
npm run build
```

## Documentation

- [Project Brief](docs/PROJECT_BRIEF.md)
- [Architecture & Concurrency Design](docs/ARCHITECTURE.md)
- [Architectural Decisions](docs/DECISIONS.md)
- [Database Schema](docs/DATABASE_SCHEMA.md)
- [API Specification](docs/API_SPECIFICATION.md)
- [Test Plan](docs/TEST_PLAN.md)
- [Build Status](docs/BUILD_STATUS.md)
- [Learning Notes](docs/LEARNING_NOTES.md)
- [Resume Evidence](docs/RESUME_EVIDENCE.md)
- [Deployment Guide](docs/DEPLOYMENT.md)
