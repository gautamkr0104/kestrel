# Kestrel — Final Engineering Report

## 1. Implemented Features

- **Backend (Go 1.24)**:
  - **REST & WebSocket API (`cmd/api`)**: Versioned `/api/v1` endpoints for auth, API keys, jobs, workflows, workers, queues, schedules, audit logs, OpenAPI 3.0.3 (`/api/v1/openapi.json`), health/readiness (`/healthz`, `/readyz`), and Prometheus metrics (`/metrics`).
  - **Distributed Workers (`cmd/worker`)**: Independent worker processes with PostgreSQL `FOR UPDATE SKIP LOCKED` atomic job claiming, Redis Pub/Sub queue wakeups, concurrency semaphores, periodic heartbeats, per-job lease renewal, expired-lease crash recovery, exponential backoff with jitter, dead-letter queue transitions, and graceful shutdown.
  - **DAG Workflow Engine (`internal/workflow`)**: Topological cycle detection (Kahn's algorithm), automatic unblocking of dependent steps, parallel step dispatch, failure propagation, and partial workflow retry.
  - **Timezone-Aware Cron Scheduler (`cmd/scheduler`)**: Cron parsing with IANA timezones, Redis distributed locking + PostgreSQL row locking + deterministic idempotency keys to prevent duplicate triggers.
  - **Security**: Bcrypt password hashing, HS256 JWT tokens, SHA-256 hashed API keys (`ksl_live_...`), per-IP token-bucket rate limiting, CORS, and security audit logging.
- **Database (`backend/migrations/001_initial_schema.up.sql`)**:
  - Complete PostgreSQL schema with `users`, `api_keys`, `queues`, `workers`, `workflows`, `workflow_steps`, `jobs`, `schedules`, `execution_attempts`, `job_events`, and `audit_logs`.
- **Frontend (`frontend/`)**:
  - Next.js 15 App Router + TypeScript + Tailwind CSS + TanStack Query + Recharts dark-first developer dashboard with Overview, Jobs Explorer, Job Details, Workflow Builder, Workers, Queues, Scheduler, Observability, and Settings pages, plus live WebSocket cache invalidation.
- **Observability & DevOps**:
  - Multi-stage Dockerfiles, `docker-compose.yml` (Postgres 16, Redis 7, API, 2x Workers, Scheduler, Frontend, Prometheus, Grafana), pre-provisioned Grafana dashboard, `Makefile`, GitHub Actions CI, and k6 load test script.

## 2. Architecture Decisions

- **At-Least-Once Delivery + Idempotency**: PostgreSQL leases guarantee at-least-once delivery; `idempotency_key` unique partial indexes prevent duplicate job submission, workflow step dispatch, and cron triggers.
- **PostgreSQL as Source of Truth + Redis for Speed**: Redis handles low-latency Pub/Sub wakeups, WebSocket event fan-out, and advisory scheduler locks, while PostgreSQL guarantees transactional durability.

## 3. How to Run

```bash
cp .env.example .env
docker compose up --build
```

## 4. Verification & Environment Limitations

- **Verified on this host**:
  - Go backend compiled cleanly (`go vet ./...`, `go build ./...`).
  - Backend unit tests passed (`api`, `auth`, `domain`, `scheduler`, `worker`, `workflow`).
- **Environment limitations on this Windows host**:
  - Docker, PostgreSQL, Redis, `gcc` (for `-race` on Windows), and `k6` are not installed on this machine.
  - Consequently, `TestIntegrationJobIdempotencyAndConcurrentClaiming` skipped cleanly (`DATABASE_URL` / `REDIS_ADDR` unset), and live multi-container execution, Playwright E2E, and k6 load tests could not be executed locally. All of these are wired into `docker-compose.yml`, `Makefile`, and `.github/workflows/ci.yml`.
