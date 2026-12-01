# Kestrel — Distributed Workflow Orchestration Platform

[![Kestrel CI](https://github.com/gautamkr0104/kestrel/actions/workflows/ci.yml/badge.svg)](https://github.com/gautamkr0104/kestrel/actions/workflows/ci.yml)

**Kestrel** is a production-style distributed background job and DAG workflow orchestration platform built with **Go**, **PostgreSQL**, **Redis**, **Next.js**, **Prometheus**, and **Grafana**.

## Key Features

- **Distributed Worker Fleet**: Independent Go worker processes claiming jobs atomically via PostgreSQL `FOR UPDATE SKIP LOCKED`, with Redis Pub/Sub wakeups, heartbeats, concurrency semaphores, and graceful shutdown.
- **Reliability & Crash Recovery**: Lease-based job ownership with automatic lease renewal and stale-lease recovery when workers crash. **At-least-once delivery** paired with **idempotency keys** for safe retries.
- **Exponential Backoff & Dead-Letter Queue**: Configurable `max_retries`, bounded exponential backoff with jitter, failure reason tracking, and one-click job replay.
- **DAG Workflow Engine**: Multi-step workflows with topological cycle validation, parallel execution of unblocked steps, failure propagation, and partial workflow retry.
- **Timezone-Aware Cron Scheduler**: Recurring schedules evaluated in IANA timezones with Redis distributed locking + PostgreSQL row locking + deterministic idempotency keys to prevent duplicate triggers.
- **Real-Time Developer Dashboard**: Dark-first Next.js + TypeScript + Tailwind + TanStack Query + Recharts UI with live Gorilla WebSocket updates.
- **Observability & Security**: Prometheus `/metrics`, `/healthz`, `/readyz`, structured JSON logs, pre-provisioned Grafana dashboard, bcrypt password hashing, JWT + scoped `X-API-Key` auth, rate limiting, and audit logs.

## Quick Start

```bash
git clone https://github.com/gautamkr0104/kestrel kestrel
cd kestrel
cp .env.example .env
docker compose up --build
```

Once running:
- **Dashboard**: http://localhost:3000
- **API Server**: http://localhost:8080 (`GET /healthz`, `GET /api/v1/openapi.json`)
- **Prometheus**: http://localhost:9090
- **Grafana**: http://localhost:3001 (default credentials: `admin` / `kestrel_grafana_admin`)

## Project Structure

```text
kestrel/
├── backend/
│   ├── cmd/
│   │   ├── api/          # REST + WebSocket API server
│   │   ├── worker/       # Distributed worker process
│   │   └── scheduler/    # Timezone-aware cron scheduler
│   ├── internal/         # Domain, config, auth, queue, repository, worker, workflow, api, metrics
│   ├── migrations/       # Embedded PostgreSQL SQL migrations
│   └── tests/            # Integration & concurrency test suite
├── frontend/             # Next.js 15 App Router + TypeScript + Tailwind + Recharts
├── deployments/          # Dockerfiles, Prometheus, Grafana provisioning & dashboards
├── docs/                 # Architecture, database design, contributing, engineering report
├── scripts/              # k6 load test script
└── .github/workflows/    # GitHub Actions CI pipeline
```

## Documentation

- [Architecture & Delivery Guarantees](docs/ARCHITECTURE.md)
- [Database Schema Decisions](docs/DATABASE.md)
- [Contributing Guidelines](docs/CONTRIBUTING.md)
- [Engineering Report](docs/ENGINEERING_REPORT.md)

## Running Tests

```bash
# Backend unit tests
make test-backend

# Backend integration & concurrency tests (requires PostgreSQL + Redis)
DATABASE_URL=postgres://kestrel:kestrel_dev_password@localhost:5432/kestrel?sslmode=disable \
REDIS_ADDR=localhost:6379 \
make test-backend-race

# Frontend typecheck, unit tests, lint, and production build
make test-frontend
make lint-frontend
```
