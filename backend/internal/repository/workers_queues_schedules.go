package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/kestrel-platform/kestrel/backend/internal/domain"
)

type WorkerRepo struct {
	db *DB
}

func NewWorkerRepo(db *DB) *WorkerRepo {
	return &WorkerRepo{db: db}
}

func (r *WorkerRepo) UpsertHeartbeat(ctx context.Context, w *domain.Worker) error {
	if len(w.Metadata) == 0 {
		w.Metadata = json.RawMessage(`{}`)
	}
	const q = `
		INSERT INTO workers (id, hostname, queues, concurrency, active_jobs, status, version, metadata, last_heartbeat_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		ON CONFLICT (id) DO UPDATE SET
			hostname = EXCLUDED.hostname,
			queues = EXCLUDED.queues,
			concurrency = EXCLUDED.concurrency,
			active_jobs = EXCLUDED.active_jobs,
			status = EXCLUDED.status,
			version = EXCLUDED.version,
			metadata = EXCLUDED.metadata,
			last_heartbeat_at = NOW(),
			updated_at = NOW()`
	_, err := r.db.Pool.Exec(ctx, q, w.ID, w.Hostname, w.Queues, w.Concurrency, w.ActiveJobs, string(w.Status), w.Version, w.Metadata)
	return err
}

func (r *WorkerRepo) MarkStaleOffline(ctx context.Context, threshold time.Duration) (int64, error) {
	cutoff := time.Now().UTC().Add(-threshold)
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE workers SET status = 'offline', active_jobs = 0, updated_at = NOW()
		WHERE status != 'offline' AND last_heartbeat_at < $1`, cutoff)
	return tag.RowsAffected(), err
}

func (r *WorkerRepo) List(ctx context.Context) ([]domain.Worker, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, hostname, queues, concurrency, active_jobs, status, version, metadata, last_heartbeat_at, registered_at, updated_at
		FROM workers ORDER BY status ASC, last_heartbeat_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.Worker, 0)
	for rows.Next() {
		var w domain.Worker
		if err := rows.Scan(&w.ID, &w.Hostname, &w.Queues, &w.Concurrency, &w.ActiveJobs, &w.Status, &w.Version, &w.Metadata, &w.LastHeartbeatAt, &w.RegisteredAt, &w.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

type QueueRepo struct {
	db *DB
}

func NewQueueRepo(db *DB) *QueueRepo {
	return &QueueRepo{db: db}
}

func (r *QueueRepo) ListWithStats(ctx context.Context) ([]domain.Queue, error) {
	const q = `
		SELECT
			q.name, q.description, q.priority_weight, q.max_concurrency, q.paused, q.created_at, q.updated_at,
			COALESCE(COUNT(j.id) FILTER (WHERE j.status IN ('pending', 'retrying')), 0) AS depth,
			COALESCE(COUNT(j.id) FILTER (WHERE j.status = 'running'), 0) AS running_count,
			COALESCE(COUNT(j.id) FILTER (WHERE j.status IN ('failed', 'dead_letter')), 0) AS failed_count
		FROM queues q
		LEFT JOIN jobs j ON j.queue_name = q.name
		GROUP BY q.name
		ORDER BY q.priority_weight DESC, q.name ASC`
	rows, err := r.db.Pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.Queue, 0)
	for rows.Next() {
		var item domain.Queue
		if err := rows.Scan(
			&item.Name, &item.Description, &item.PriorityWeight, &item.MaxConcurrency, &item.Paused, &item.CreatedAt, &item.UpdatedAt,
			&item.Depth, &item.RunningCount, &item.FailedCount,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *QueueRepo) Upsert(ctx context.Context, q *domain.Queue) (*domain.Queue, error) {
	const sql = `
		INSERT INTO queues (name, description, priority_weight, max_concurrency, paused)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (name) DO UPDATE SET
			description = EXCLUDED.description,
			priority_weight = EXCLUDED.priority_weight,
			max_concurrency = EXCLUDED.max_concurrency,
			paused = EXCLUDED.paused,
			updated_at = NOW()
		RETURNING name, description, priority_weight, max_concurrency, paused, created_at, updated_at`
	var out domain.Queue
	err := r.db.Pool.QueryRow(ctx, sql, q.Name, q.Description, q.PriorityWeight, q.MaxConcurrency, q.Paused).Scan(
		&out.Name, &out.Description, &out.PriorityWeight, &out.MaxConcurrency, &out.Paused, &out.CreatedAt, &out.UpdatedAt,
	)
	return &out, err
}

func (r *QueueRepo) SetPaused(ctx context.Context, name string, paused bool) error {
	tag, err := r.db.Pool.Exec(ctx, `UPDATE queues SET paused = $2, updated_at = NOW() WHERE name = $1`, name, paused)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

type ScheduleRepo struct {
	db *DB
}

func NewScheduleRepo(db *DB) *ScheduleRepo {
	return &ScheduleRepo{db: db}
}

func (r *ScheduleRepo) Create(ctx context.Context, s *domain.Schedule) (*domain.Schedule, error) {
	if len(s.Payload) == 0 {
		s.Payload = json.RawMessage(`{}`)
	}
	const q = `
		INSERT INTO schedules (name, description, cron_expr, timezone, job_type, queue_name, payload, priority, max_retries, timeout_sec, enabled, next_run_at, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING id, name, description, cron_expr, timezone, job_type, queue_name, payload, priority, max_retries, timeout_sec, enabled, last_run_at, next_run_at, last_job_id, created_by, created_at, updated_at`
	var out domain.Schedule
	err := r.db.Pool.QueryRow(ctx, q,
		s.Name, s.Description, s.CronExpr, s.Timezone, s.JobType, s.QueueName, s.Payload,
		s.Priority, s.MaxRetries, s.TimeoutSec, s.Enabled, s.NextRunAt, s.CreatedBy,
	).Scan(
		&out.ID, &out.Name, &out.Description, &out.CronExpr, &out.Timezone, &out.JobType, &out.QueueName,
		&out.Payload, &out.Priority, &out.MaxRetries, &out.TimeoutSec, &out.Enabled,
		&out.LastRunAt, &out.NextRunAt, &out.LastJobID, &out.CreatedBy, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, fmt.Errorf("%w: schedule name already exists", domain.ErrConflict)
		}
		return nil, err
	}
	return &out, nil
}

func (r *ScheduleRepo) List(ctx context.Context) ([]domain.Schedule, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, name, description, cron_expr, timezone, job_type, queue_name, payload, priority, max_retries, timeout_sec, enabled, last_run_at, next_run_at, last_job_id, created_by, created_at, updated_at
		FROM schedules ORDER BY next_run_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.Schedule, 0)
	for rows.Next() {
		var s domain.Schedule
		if err := rows.Scan(
			&s.ID, &s.Name, &s.Description, &s.CronExpr, &s.Timezone, &s.JobType, &s.QueueName,
			&s.Payload, &s.Priority, &s.MaxRetries, &s.TimeoutSec, &s.Enabled,
			&s.LastRunAt, &s.NextRunAt, &s.LastJobID, &s.CreatedBy, &s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *ScheduleRepo) SetEnabled(ctx context.Context, id uuid.UUID, enabled bool) error {
	tag, err := r.db.Pool.Exec(ctx, `UPDATE schedules SET enabled = $2, updated_at = NOW() WHERE id = $1`, id, enabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ScheduleRepo) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM schedules WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ClaimAndAdvanceDue atomically locks due schedules with FOR UPDATE SKIP LOCKED, computes next_run_at via fn,
// and records the triggered job in a single transaction to prevent duplicate schedule firing.
func (r *ScheduleRepo) ClaimAndAdvanceDue(ctx context.Context, nextRunFn func(cronExpr, tz string, from time.Time) (time.Time, error)) ([]domain.Job, error) {
	var createdJobs []domain.Job

	err := r.db.WithTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, name, cron_expr, timezone, job_type, queue_name, payload, priority, max_retries, timeout_sec, next_run_at, created_by
			FROM schedules
			WHERE enabled = TRUE AND next_run_at <= NOW()
			FOR UPDATE SKIP LOCKED`)
		if err != nil {
			return err
		}

		type dueRow struct {
			s domain.Schedule
		}
		var due []dueRow
		for rows.Next() {
			var s domain.Schedule
			if err := rows.Scan(
				&s.ID, &s.Name, &s.CronExpr, &s.Timezone, &s.JobType, &s.QueueName,
				&s.Payload, &s.Priority, &s.MaxRetries, &s.TimeoutSec, &s.NextRunAt, &s.CreatedBy,
			); err != nil {
				rows.Close()
				return err
			}
			due = append(due, dueRow{s: s})
		}
		rows.Close()

		now := time.Now().UTC()
		for _, item := range due {
			s := item.s
			nextRun, err := nextRunFn(s.CronExpr, s.Timezone, now)
			if err != nil {
				return fmt.Errorf("compute next run for schedule %s: %w", s.Name, err)
			}

			idemKey := fmt.Sprintf("sched:%s:%d", s.ID.String(), s.NextRunAt.UTC().Unix())
			var job domain.Job
			err = tx.QueryRow(ctx, `
				INSERT INTO jobs (type, queue_name, payload, status, priority, idempotency_key, schedule_id, created_by, max_retries, timeout_sec, scheduled_at)
				VALUES ($1, $2, $3, 'pending', $4, $5, $6, $7, $8, $9, NOW())
				RETURNING `+jobSelectCols,
				s.JobType, s.QueueName, s.Payload, s.Priority, idemKey, s.ID, s.CreatedBy, s.MaxRetries, s.TimeoutSec,
			).Scan(
				&job.ID, &job.Type, &job.QueueName, &job.Payload, &job.Result, &job.Status, &job.Priority, &job.IdempotencyKey,
				&job.WorkflowID, &job.WorkflowStepKey, &job.ScheduleID, &job.CreatedBy, &job.WorkerID,
				&job.Attempt, &job.MaxRetries, &job.TimeoutSec, &job.ScheduledAt, &job.NextRetryAt, &job.LeaseExpiresAt,
				&job.StartedAt, &job.CompletedAt, &job.DurationMs, &job.LastError, &job.Metadata, &job.CreatedAt, &job.UpdatedAt,
			)
			if err != nil {
				return fmt.Errorf("insert scheduled job for %s: %w", s.Name, err)
			}

			_, _ = tx.Exec(ctx, `
				INSERT INTO job_events (job_id, event_type, new_status, message)
				VALUES ($1, 'job.scheduled_trigger', 'pending', $2)`,
				job.ID, fmt.Sprintf("Triggered by schedule %q (%s)", s.Name, s.CronExpr),
			)

			_, err = tx.Exec(ctx, `
				UPDATE schedules
				SET last_run_at = NOW(), next_run_at = $2, last_job_id = $3, updated_at = NOW()
				WHERE id = $1`,
				s.ID, nextRun, job.ID,
			)
			if err != nil {
				return err
			}

			createdJobs = append(createdJobs, job)
		}
		return nil
	})

	return createdJobs, err
}
