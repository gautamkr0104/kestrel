# Kestrel Architecture

## System Overview

```mermaid
flowchart LR
    UI["Next.js Dashboard (WS + REST)"] -->|HTTP / WS| API["Kestrel API Server (Go / chi)"]
    API -->|SQL / Transactions| PG["PostgreSQL 16 (Source of Truth)"]
    API -->|Pub/Sub & Rate/Locks| RD["Redis 7"]
    W1["Worker Node 1"] -->|FOR UPDATE SKIP LOCKED| PG
    W2["Worker Node 2"] -->|FOR UPDATE SKIP LOCKED| PG
    W1 <-->|Notify / Events| RD
    W2 <-->|Notify / Events| RD
    SCH["Cron Scheduler"] -->|Claim Due Schedules| PG
    SCH -->|Distributed Lock + Notify| RD
    PROM["Prometheus"] -->|Scrape /metrics| API
    GRAF["Grafana"] -->|Query| PROM
```

## Delivery Guarantees: At-Least-Once Execution

Kestrel provides **at-least-once** job delivery, **not** exactly-once execution:

1. A worker atomically claims a job in PostgreSQL (`FOR UPDATE SKIP LOCKED`), increments `attempt`, sets `lease_expires_at = NOW() + lease_duration`, and inserts an `execution_attempts` record inside a single transaction.
2. While executing, the worker renews its lease every `lease_duration / 3`.
3. If a worker crashes (`SIGKILL` / network partition) before committing completion, its lease expires. Surviving workers' recovery loops transition the job back to `retrying` (or `dead_letter` if `attempt > max_retries`).
4. Because a worker could crash *after* performing an external side effect but *before* committing `completed` to PostgreSQL, the job may be executed again by another worker.

### Making Repeated Execution Safe via Idempotency

- **Submission Idempotency**: Clients pass `idempotency_key` when submitting jobs (`POST /api/v1/jobs`). A unique partial index in PostgreSQL ensures duplicate submissions return the original job (`200 OK`, `deduplicated: true`) without creating duplicate work.
- **Workflow & Schedule Idempotency**: Workflow steps use deterministic keys (`wf:<workflow_id>:step:<step_key>`) and scheduled triggers use `sched:<schedule_id>:<unix_timestamp>` so crashes during dispatch never enqueue duplicate jobs.
- **Handler Idempotency**: Job handlers should treat `job.id` / `idempotency_key` as an external idempotency token when calling downstream APIs.
