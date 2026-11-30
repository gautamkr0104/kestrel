# Database Schema Decisions

Kestrel uses **PostgreSQL 16** as the durable source of truth for jobs, workflows, workers, queues, schedules, execution history, and security audit logs.

## Key Design Choices

1. **PostgreSQL `FOR UPDATE SKIP LOCKED` for Job Claiming**:
   - Eliminates thundering-herd lock contention across concurrent workers.
   - Index `idx_jobs_claimable(queue_name, status, priority DESC, scheduled_at ASC) WHERE status IN ('pending', 'retrying')` keeps claim queries fast even with millions of historical completed rows.
2. **Partial Unique Index for Idempotency**:
   - `idx_jobs_idempotency_key ON jobs(idempotency_key) WHERE idempotency_key IS NOT NULL` enforces uniqueness only when an idempotency key is provided.
3. **Separate `execution_attempts` and `job_events` Tables**:
   - Preserves per-attempt logs, worker assignment, timing, and errors across retries without bloating the hot `jobs` row.
4. **Hashed API Keys**:
   - `api_keys` stores only the SHA-256 hash (`key_hash`) and an 8–16 char `key_prefix` for display. Raw keys are returned once at creation time.
5. **Embedded Versioned Migrations**:
   - SQL migrations in `backend/migrations/` are embedded into the Go binaries via `//go:embed *.sql` and applied transactionally on startup with `schema_migrations` tracking.
