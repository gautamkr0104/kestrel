-- Kestrel Distributed Workflow Orchestration Platform
-- Migration 001: Initial PostgreSQL Schema

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- 1. Users
CREATE TABLE users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         TEXT NOT NULL UNIQUE,
    name          TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL DEFAULT 'developer' CHECK (role IN ('admin', 'developer', 'viewer')),
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. API Keys (stored as SHA-256 hash; raw key shown once on creation)
CREATE TABLE api_keys (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    key_prefix   TEXT NOT NULL,
    key_hash     TEXT NOT NULL UNIQUE,
    scopes       TEXT[] NOT NULL DEFAULT ARRAY['jobs:read', 'jobs:write', 'workflows:read', 'workflows:write'],
    last_used_at TIMESTAMPTZ,
    expires_at   TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_api_keys_user_id ON api_keys(user_id);
CREATE INDEX idx_api_keys_hash ON api_keys(key_hash) WHERE revoked_at IS NULL;

-- 3. Queues
CREATE TABLE queues (
    name            TEXT PRIMARY KEY,
    description     TEXT NOT NULL DEFAULT '',
    priority_weight INT NOT NULL DEFAULT 10 CHECK (priority_weight >= 1 AND priority_weight <= 100),
    max_concurrency INT NOT NULL DEFAULT 50 CHECK (max_concurrency >= 1),
    paused          BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO queues (name, description, priority_weight, max_concurrency) VALUES
    ('critical', 'High-priority latency-sensitive jobs', 100, 100),
    ('default',  'Standard background jobs and workflow steps', 50, 100),
    ('low',      'Bulk and non-urgent background processing', 10, 50)
ON CONFLICT (name) DO NOTHING;

-- 4. Workers
CREATE TABLE workers (
    id                TEXT PRIMARY KEY,
    hostname          TEXT NOT NULL,
    queues            TEXT[] NOT NULL DEFAULT ARRAY['default'],
    concurrency       INT NOT NULL DEFAULT 8,
    active_jobs       INT NOT NULL DEFAULT 0,
    status            TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'draining', 'offline')),
    version           TEXT NOT NULL DEFAULT '1.0.0',
    metadata          JSONB NOT NULL DEFAULT '{}'::jsonb,
    last_heartbeat_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    registered_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_workers_status_heartbeat ON workers(status, last_heartbeat_at);

-- 5. Workflows (DAG definitions + execution instances)
CREATE TABLE workflows (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name           TEXT NOT NULL,
    description    TEXT NOT NULL DEFAULT '',
    status         TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'completed', 'failed', 'cancelled')),
    definition     JSONB NOT NULL DEFAULT '{}'::jsonb,
    context        JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by     UUID REFERENCES users(id) ON DELETE SET NULL,
    started_at     TIMESTAMPTZ,
    completed_at   TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_workflows_status_created ON workflows(status, created_at DESC);
CREATE INDEX idx_workflows_created_by ON workflows(created_by);

-- 6. Workflow Steps (DAG nodes with explicit dependency keys)
CREATE TABLE workflow_steps (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workflow_id  UUID NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
    step_key     TEXT NOT NULL,
    name         TEXT NOT NULL,
    job_type     TEXT NOT NULL,
    queue_name   TEXT NOT NULL DEFAULT 'default' REFERENCES queues(name),
    payload      JSONB NOT NULL DEFAULT '{}'::jsonb,
    depends_on   TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    max_retries  INT NOT NULL DEFAULT 3,
    timeout_sec  INT NOT NULL DEFAULT 300,
    status       TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'queued', 'running', 'completed', 'failed', 'skipped', 'cancelled')),
    job_id       UUID,
    output       JSONB,
    error        TEXT,
    started_at   TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workflow_id, step_key)
);
CREATE INDEX idx_workflow_steps_workflow_status ON workflow_steps(workflow_id, status);

-- 7. Jobs
CREATE TABLE jobs (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    type              TEXT NOT NULL,
    queue_name        TEXT NOT NULL DEFAULT 'default' REFERENCES queues(name),
    payload           JSONB NOT NULL DEFAULT '{}'::jsonb,
    result            JSONB,
    status            TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'completed', 'failed', 'retrying', 'cancelled', 'dead_letter')),
    priority          INT NOT NULL DEFAULT 5 CHECK (priority >= 0 AND priority <= 100),
    idempotency_key   TEXT,
    workflow_id       UUID REFERENCES workflows(id) ON DELETE SET NULL,
    workflow_step_key TEXT,
    schedule_id       UUID,
    created_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    worker_id         TEXT REFERENCES workers(id) ON DELETE SET NULL,
    attempt           INT NOT NULL DEFAULT 0,
    max_retries       INT NOT NULL DEFAULT 3 CHECK (max_retries >= 0 AND max_retries <= 25),
    timeout_sec       INT NOT NULL DEFAULT 300 CHECK (timeout_sec >= 1),
    scheduled_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    next_retry_at     TIMESTAMPTZ,
    lease_expires_at  TIMESTAMPTZ,
    started_at        TIMESTAMPTZ,
    completed_at      TIMESTAMPTZ,
    duration_ms       BIGINT,
    last_error        TEXT,
    metadata          JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Unique partial index for idempotency keys
CREATE UNIQUE INDEX idx_jobs_idempotency_key ON jobs(idempotency_key) WHERE idempotency_key IS NOT NULL;
-- Index for worker claiming & priority ordering
CREATE INDEX idx_jobs_claimable ON jobs(queue_name, status, priority DESC, scheduled_at ASC)
    WHERE status IN ('pending', 'retrying');
-- Index for lease expiration recovery
CREATE INDEX idx_jobs_lease_recovery ON jobs(status, lease_expires_at)
    WHERE status = 'running';
-- Index for dashboard filtering & pagination
CREATE INDEX idx_jobs_status_created ON jobs(status, created_at DESC);
CREATE INDEX idx_jobs_workflow_id ON jobs(workflow_id) WHERE workflow_id IS NOT NULL;
CREATE INDEX idx_jobs_worker_id ON jobs(worker_id) WHERE worker_id IS NOT NULL;

-- 8. Schedules (Cron & one-shot timezone-aware schedules)
CREATE TABLE schedules (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name              TEXT NOT NULL UNIQUE,
    description       TEXT NOT NULL DEFAULT '',
    cron_expr         TEXT NOT NULL,
    timezone          TEXT NOT NULL DEFAULT 'UTC',
    job_type          TEXT NOT NULL,
    queue_name        TEXT NOT NULL DEFAULT 'default' REFERENCES queues(name),
    payload           JSONB NOT NULL DEFAULT '{}'::jsonb,
    priority          INT NOT NULL DEFAULT 5,
    max_retries       INT NOT NULL DEFAULT 3,
    timeout_sec       INT NOT NULL DEFAULT 300,
    enabled           BOOLEAN NOT NULL DEFAULT TRUE,
    last_run_at       TIMESTAMPTZ,
    next_run_at       TIMESTAMPTZ NOT NULL,
    last_job_id       UUID REFERENCES jobs(id) ON DELETE SET NULL,
    created_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_schedules_due ON schedules(enabled, next_run_at) WHERE enabled = TRUE;

-- 9. Execution Attempts (per-attempt audit trail, logs, errors, timing)
CREATE TABLE execution_attempts (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id      UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    attempt_num INT NOT NULL,
    worker_id   TEXT REFERENCES workers(id) ON DELETE SET NULL,
    status      TEXT NOT NULL CHECK (status IN ('running', 'completed', 'failed', 'timed_out', 'recovered')),
    logs        TEXT NOT NULL DEFAULT '',
    error       TEXT,
    output      JSONB,
    started_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ,
    duration_ms BIGINT,
    UNIQUE (job_id, attempt_num)
);
CREATE INDEX idx_execution_attempts_job_id ON execution_attempts(job_id, attempt_num ASC);

-- 10. Job Events (timeline of state transitions and system events)
CREATE TABLE job_events (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id     UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    event_type TEXT NOT NULL,
    old_status TEXT,
    new_status TEXT,
    message    TEXT NOT NULL DEFAULT '',
    metadata   JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_job_events_job_id ON job_events(job_id, created_at ASC);

-- 11. Audit Logs (security & administrative actions)
CREATE TABLE audit_logs (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    actor_type    TEXT NOT NULL DEFAULT 'user',
    action        TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id   TEXT NOT NULL,
    ip_address    TEXT NOT NULL DEFAULT '',
    details       JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_logs_created ON audit_logs(created_at DESC);
CREATE INDEX idx_audit_logs_actor ON audit_logs(actor_user_id, created_at DESC);
