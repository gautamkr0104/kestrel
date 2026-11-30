package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/kestrel-platform/kestrel/backend/internal/domain"
)

type JobFilter struct {
	Status     string
	QueueName  string
	Search     string
	WorkflowID *uuid.UUID
	SortBy     string
	SortOrder  string
	Limit      int
	Offset     int
}

type JobRepo struct {
	db *DB
}

func NewJobRepo(db *DB) *JobRepo {
	return &JobRepo{db: db}
}

const jobSelectCols = `
	id, type, queue_name, payload, result, status, priority, idempotency_key,
	workflow_id, workflow_step_key, schedule_id, created_by, worker_id,
	attempt, max_retries, timeout_sec, scheduled_at, next_retry_at, lease_expires_at,
	started_at, completed_at, duration_ms, last_error, metadata, created_at, updated_at`

func scanJob(row pgx.Row) (*domain.Job, error) {
	var j domain.Job
	err := row.Scan(
		&j.ID, &j.Type, &j.QueueName, &j.Payload, &j.Result, &j.Status, &j.Priority, &j.IdempotencyKey,
		&j.WorkflowID, &j.WorkflowStepKey, &j.ScheduleID, &j.CreatedBy, &j.WorkerID,
		&j.Attempt, &j.MaxRetries, &j.TimeoutSec, &j.ScheduledAt, &j.NextRetryAt, &j.LeaseExpiresAt,
		&j.StartedAt, &j.CompletedAt, &j.DurationMs, &j.LastError, &j.Metadata, &j.CreatedAt, &j.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &j, nil
}

// Create inserts a new job, returning the existing job if idempotency_key already exists (created=false).
func (r *JobRepo) Create(ctx context.Context, j *domain.Job) (*domain.Job, bool, error) {
	if len(j.Payload) == 0 {
		j.Payload = json.RawMessage(`{}`)
	}
	if len(j.Metadata) == 0 {
		j.Metadata = json.RawMessage(`{}`)
	}
	if j.ScheduledAt.IsZero() {
		j.ScheduledAt = time.Now().UTC()
	}

	var created *domain.Job
	err := r.db.WithTx(ctx, func(tx pgx.Tx) error {
		const insertQ = `
			INSERT INTO jobs (
				type, queue_name, payload, status, priority, idempotency_key,
				workflow_id, workflow_step_key, schedule_id, created_by,
				max_retries, timeout_sec, scheduled_at, metadata
			) VALUES ($1, $2, $3, 'pending', $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			RETURNING ` + jobSelectCols

		row := tx.QueryRow(ctx, insertQ,
			j.Type, j.QueueName, j.Payload, j.Priority, j.IdempotencyKey,
			j.WorkflowID, j.WorkflowStepKey, j.ScheduleID, j.CreatedBy,
			j.MaxRetries, j.TimeoutSec, j.ScheduledAt, j.Metadata,
		)
		var err error
		created, err = scanJob(row)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" && j.IdempotencyKey != nil {
				return domain.ErrDuplicateIdempotency
			}
			if errors.As(err, &pgErr) && pgErr.Code == "23503" {
				return fmt.Errorf("%w: unknown queue %q", domain.ErrInvalidInput, j.QueueName)
			}
			return fmt.Errorf("insert job: %w", err)
		}

		_, err = tx.Exec(ctx,
			`INSERT INTO job_events (job_id, event_type, new_status, message) VALUES ($1, 'job.created', 'pending', $2)`,
			created.ID, fmt.Sprintf("Job queued on %s (priority %d)", created.QueueName, created.Priority),
		)
		return err
	})

	if errors.Is(err, domain.ErrDuplicateIdempotency) && j.IdempotencyKey != nil {
		existing, lookupErr := r.GetByIdempotencyKey(ctx, *j.IdempotencyKey)
		if lookupErr == nil {
			return existing, false, nil
		}
	}
	if err != nil {
		return nil, false, err
	}
	return created, true, nil
}

func (r *JobRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Job, error) {
	return scanJob(r.db.Pool.QueryRow(ctx, `SELECT `+jobSelectCols+` FROM jobs WHERE id = $1`, id))
}

func (r *JobRepo) GetByIdempotencyKey(ctx context.Context, key string) (*domain.Job, error) {
	return scanJob(r.db.Pool.QueryRow(ctx, `SELECT `+jobSelectCols+` FROM jobs WHERE idempotency_key = $1`, key))
}

func (r *JobRepo) List(ctx context.Context, f JobFilter) ([]domain.Job, int64, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 25
	}
	if f.Offset < 0 {
		f.Offset = 0
	}

	var where []string
	var args []any
	argIdx := 1

	if f.Status != "" {
		where = append(where, fmt.Sprintf("status = $%d", argIdx))
		args = append(args, f.Status)
		argIdx++
	}
	if f.QueueName != "" {
		where = append(where, fmt.Sprintf("queue_name = $%d", argIdx))
		args = append(args, f.QueueName)
		argIdx++
	}
	if f.WorkflowID != nil {
		where = append(where, fmt.Sprintf("workflow_id = $%d", argIdx))
		args = append(args, *f.WorkflowID)
		argIdx++
	}
	if f.Search != "" {
		where = append(where, fmt.Sprintf("(type ILIKE $%d OR id::text ILIKE $%d OR COALESCE(last_error, '') ILIKE $%d)", argIdx, argIdx, argIdx))
		args = append(args, "%"+f.Search+"%")
		argIdx++
	}

	whereClause := ""
	if len(where) > 0 {
		whereClause = "WHERE " + strings.Join(where, " AND ")
	}

	var total int64
	if err := r.db.Pool.QueryRow(ctx, "SELECT COUNT(*) FROM jobs "+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count jobs: %w", err)
	}

	sortCol := "created_at"
	switch f.SortBy {
	case "priority", "status", "scheduled_at", "duration_ms", "updated_at", "created_at":
		sortCol = f.SortBy
	}
	sortDir := "DESC"
	if strings.EqualFold(f.SortOrder, "asc") {
		sortDir = "ASC"
	}

	query := fmt.Sprintf(
		"SELECT %s FROM jobs %s ORDER BY %s %s LIMIT $%d OFFSET $%d",
		jobSelectCols, whereClause, sortCol, sortDir, argIdx, argIdx+1,
	)
	args = append(args, f.Limit, f.Offset)

	rows, err := r.db.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list jobs: %w", err)
	}
	defer rows.Close()

	jobs := make([]domain.Job, 0)
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, 0, err
		}
		jobs = append(jobs, *j)
	}
	return jobs, total, rows.Err()
}

// ClaimNext atomically claims the highest-priority eligible job for the given worker and queues
// using PostgreSQL FOR UPDATE SKIP LOCKED + lease expiration.
func (r *JobRepo) ClaimNext(ctx context.Context, workerID string, queues []string, leaseDuration time.Duration) (*domain.Job, int, error) {
	if len(queues) == 0 {
		queues = []string{"default"}
	}
	var claimed *domain.Job
	var attemptNum int

	err := r.db.WithTx(ctx, func(tx pgx.Tx) error {
		const selectQ = `
			SELECT j.id
			FROM jobs j
			JOIN queues q ON q.name = j.queue_name
			WHERE q.paused = FALSE
			  AND j.queue_name = ANY($1)
			  AND (
			      (j.status = 'pending' AND j.scheduled_at <= NOW())
			      OR (j.status = 'retrying' AND COALESCE(j.next_retry_at, NOW()) <= NOW())
			  )
			ORDER BY j.priority DESC, q.priority_weight DESC, j.scheduled_at ASC
			LIMIT 1
			FOR UPDATE OF j SKIP LOCKED`

		var jobID uuid.UUID
		err := tx.QueryRow(ctx, selectQ, queues).Scan(&jobID)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("select claimable job: %w", err)
		}

		leaseExp := time.Now().UTC().Add(leaseDuration)
		const updateQ = `
			UPDATE jobs
			SET status = 'running',
			    worker_id = $2,
			    attempt = attempt + 1,
			    lease_expires_at = $3,
			    started_at = COALESCE(started_at, NOW()),
			    updated_at = NOW()
			WHERE id = $1
			RETURNING ` + jobSelectCols

		claimed, err = scanJob(tx.QueryRow(ctx, updateQ, jobID, workerID, leaseExp))
		if err != nil {
			return fmt.Errorf("claim job update: %w", err)
		}
		attemptNum = claimed.Attempt

		_, err = tx.Exec(ctx, `
			INSERT INTO execution_attempts (job_id, attempt_num, worker_id, status, logs)
			VALUES ($1, $2, $3, 'running', $4)`,
			claimed.ID, attemptNum, workerID, fmt.Sprintf("[%s] Claimed by worker %s (attempt %d)\n", time.Now().UTC().Format(time.RFC3339), workerID, attemptNum),
		)
		if err != nil {
			return fmt.Errorf("insert execution attempt: %w", err)
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO job_events (job_id, event_type, new_status, message)
			VALUES ($1, 'job.started', 'running', $2)`,
			claimed.ID, fmt.Sprintf("Claimed by worker %s (attempt %d)", workerID, attemptNum),
		)
		return err
	})

	if err != nil {
		return nil, 0, err
	}
	return claimed, attemptNum, nil
}

// RenewLease extends lease_expires_at for an actively running job owned by workerID.
func (r *JobRepo) RenewLease(ctx context.Context, jobID uuid.UUID, workerID string, leaseDuration time.Duration) error {
	leaseExp := time.Now().UTC().Add(leaseDuration)
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE jobs
		SET lease_expires_at = $3, updated_at = NOW()
		WHERE id = $1 AND worker_id = $2 AND status = 'running'`,
		jobID, workerID, leaseExp,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrConflict
	}
	return nil
}

// Complete marks a running job as completed and records its output and attempt logs.
func (r *JobRepo) Complete(ctx context.Context, jobID uuid.UUID, workerID string, attemptNum int, output json.RawMessage, logs string, durationMs int64) error {
	if len(output) == 0 {
		output = json.RawMessage(`{}`)
	}
	return r.db.WithTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE jobs
			SET status = 'completed',
			    result = $3,
			    completed_at = NOW(),
			    duration_ms = $4,
			    lease_expires_at = NULL,
			    updated_at = NOW()
			WHERE id = $1 AND worker_id = $2 AND status = 'running'`,
			jobID, workerID, output, durationMs,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrConflict
		}

		_, err = tx.Exec(ctx, `
			UPDATE execution_attempts
			SET status = 'completed', output = $3, logs = logs || $4, finished_at = NOW(), duration_ms = $5
			WHERE job_id = $1 AND attempt_num = $2`,
			jobID, attemptNum, output, logs, durationMs,
		)
		if err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO job_events (job_id, event_type, old_status, new_status, message)
			VALUES ($1, 'job.completed', 'running', 'completed', $2)`,
			jobID, fmt.Sprintf("Completed in %dms", durationMs),
		)
		return err
	})
}

// FailOrRetry transitions a failed attempt to 'retrying' (if attempts remain) or 'dead_letter'.
func (r *JobRepo) FailOrRetry(ctx context.Context, jobID uuid.UUID, workerID string, attemptNum int, errMsg string, logs string, durationMs int64, nextRetryAt *time.Time) (domain.JobStatus, error) {
	newStatus := domain.JobStatusDeadLetter
	eventType := "job.dead_letter"
	if nextRetryAt != nil {
		newStatus = domain.JobStatusRetrying
		eventType = "job.retrying"
	}

	err := r.db.WithTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE jobs
			SET status = $3,
			    last_error = $4,
			    next_retry_at = $5,
			    lease_expires_at = NULL,
			    completed_at = CASE WHEN $3 = 'dead_letter' THEN NOW() ELSE NULL END,
			    duration_ms = $6,
			    updated_at = NOW()
			WHERE id = $1 AND worker_id = $2 AND status = 'running'`,
			jobID, workerID, string(newStatus), errMsg, nextRetryAt, durationMs,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrConflict
		}

		_, err = tx.Exec(ctx, `
			UPDATE execution_attempts
			SET status = 'failed', error = $3, logs = logs || $4, finished_at = NOW(), duration_ms = $5
			WHERE job_id = $1 AND attempt_num = $2`,
			jobID, attemptNum, errMsg, logs, durationMs,
		)
		if err != nil {
			return err
		}

		msg := fmt.Sprintf("Attempt %d failed: %s", attemptNum, errMsg)
		if nextRetryAt != nil {
			msg = fmt.Sprintf("Attempt %d failed (%s); retry scheduled for %s", attemptNum, errMsg, nextRetryAt.UTC().Format(time.RFC3339))
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO job_events (job_id, event_type, old_status, new_status, message)
			VALUES ($1, $2, 'running', $3, $4)`,
			jobID, eventType, string(newStatus), msg,
		)
		return err
	})
	return newStatus, err
}

// RecoverExpiredLeases finds running jobs whose lease has expired (e.g. worker crashed) and requeues or dead-letters them.
func (r *JobRepo) RecoverExpiredLeases(ctx context.Context) (int64, error) {
	var recovered int64
	err := r.db.WithTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, attempt, max_retries, worker_id
			FROM jobs
			WHERE status = 'running' AND lease_expires_at < NOW()
			FOR UPDATE SKIP LOCKED`)
		if err != nil {
			return err
		}

		type staleJob struct {
			id         uuid.UUID
			attempt    int
			maxRetries int
			workerID   *string
		}
		var stale []staleJob
		for rows.Next() {
			var s staleJob
			if err := rows.Scan(&s.id, &s.attempt, &s.maxRetries, &s.workerID); err != nil {
				rows.Close()
				return err
			}
			stale = append(stale, s)
		}
		rows.Close()

		for _, s := range stale {
			newStatus := domain.JobStatusRetrying
			if s.attempt > s.maxRetries {
				newStatus = domain.JobStatusDeadLetter
			}
			_, err := tx.Exec(ctx, `
				UPDATE jobs
				SET status = $2,
				    worker_id = NULL,
				    lease_expires_at = NULL,
				    next_retry_at = CASE WHEN $2 = 'retrying' THEN NOW() ELSE NULL END,
				    last_error = 'worker lease expired (recovered)',
				    updated_at = NOW()
				WHERE id = $1`,
				s.id, string(newStatus),
			)
			if err != nil {
				return err
			}

			_, _ = tx.Exec(ctx, `
				UPDATE execution_attempts
				SET status = 'recovered', error = 'worker lease expired', finished_at = NOW()
				WHERE job_id = $1 AND attempt_num = $2 AND status = 'running'`,
				s.id, s.attempt,
			)

			_, _ = tx.Exec(ctx, `
				INSERT INTO job_events (job_id, event_type, old_status, new_status, message)
				VALUES ($1, 'job.recovered', 'running', $2, 'Lease expired; recovered from unresponsive worker')`,
				s.id, string(newStatus),
			)
			recovered++
		}
		return nil
	})
	return recovered, err
}

// Cancel cancels a pending or retrying job (running jobs are marked cancelled if safe).
func (r *JobRepo) Cancel(ctx context.Context, jobID uuid.UUID) (*domain.Job, error) {
	var updated *domain.Job
	err := r.db.WithTx(ctx, func(tx pgx.Tx) error {
		current, err := scanJob(tx.QueryRow(ctx, `SELECT `+jobSelectCols+` FROM jobs WHERE id = $1 FOR UPDATE`, jobID))
		if err != nil {
			return err
		}
		if !domain.CanTransitionJobStatus(current.Status, domain.JobStatusCancelled) {
			return fmt.Errorf("%w: cannot cancel job in status %s", domain.ErrInvalidTransition, current.Status)
		}
		updated, err = scanJob(tx.QueryRow(ctx, `
			UPDATE jobs
			SET status = 'cancelled', completed_at = NOW(), lease_expires_at = NULL, updated_at = NOW()
			WHERE id = $1
			RETURNING `+jobSelectCols, jobID))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO job_events (job_id, event_type, old_status, new_status, message)
			VALUES ($1, 'job.cancelled', $2, 'cancelled', 'Cancelled by user')`,
			jobID, string(current.Status),
		)
		return err
	})
	return updated, err
}

// Replay resets an eligible failed/dead_letter/cancelled job back to pending.
func (r *JobRepo) Replay(ctx context.Context, jobID uuid.UUID) (*domain.Job, error) {
	var updated *domain.Job
	err := r.db.WithTx(ctx, func(tx pgx.Tx) error {
		current, err := scanJob(tx.QueryRow(ctx, `SELECT `+jobSelectCols+` FROM jobs WHERE id = $1 FOR UPDATE`, jobID))
		if err != nil {
			return err
		}
		if !domain.CanTransitionJobStatus(current.Status, domain.JobStatusPending) {
			return fmt.Errorf("%w: cannot replay job in status %s", domain.ErrInvalidTransition, current.Status)
		}
		updated, err = scanJob(tx.QueryRow(ctx, `
			UPDATE jobs
			SET status = 'pending',
			    attempt = 0,
			    worker_id = NULL,
			    next_retry_at = NULL,
			    lease_expires_at = NULL,
			    completed_at = NULL,
			    scheduled_at = NOW(),
			    last_error = NULL,
			    updated_at = NOW()
			WHERE id = $1
			RETURNING `+jobSelectCols, jobID))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO job_events (job_id, event_type, old_status, new_status, message)
			VALUES ($1, 'job.replayed', $2, 'pending', 'Replayed by user')`,
			jobID, string(current.Status),
		)
		return err
	})
	return updated, err
}

func (r *JobRepo) ListAttempts(ctx context.Context, jobID uuid.UUID) ([]domain.ExecutionAttempt, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, job_id, attempt_num, worker_id, status, logs, error, output, started_at, finished_at, duration_ms
		FROM execution_attempts WHERE job_id = $1 ORDER BY attempt_num ASC`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.ExecutionAttempt, 0)
	for rows.Next() {
		var a domain.ExecutionAttempt
		if err := rows.Scan(&a.ID, &a.JobID, &a.AttemptNum, &a.WorkerID, &a.Status, &a.Logs, &a.Error, &a.Output, &a.StartedAt, &a.FinishedAt, &a.DurationMs); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *JobRepo) ListEvents(ctx context.Context, jobID uuid.UUID) ([]domain.JobEvent, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, job_id, event_type, old_status, new_status, message, metadata, created_at
		FROM job_events WHERE job_id = $1 ORDER BY created_at ASC`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.JobEvent, 0)
	for rows.Next() {
		var e domain.JobEvent
		if err := rows.Scan(&e.ID, &e.JobID, &e.EventType, &e.OldStatus, &e.NewStatus, &e.Message, &e.Metadata, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// GetOverviewStats aggregates real-time job, worker, queue, and 24-hour execution trend metrics.
func (r *JobRepo) GetOverviewStats(ctx context.Context) (*domain.OverviewStats, error) {
	var stats domain.OverviewStats
	const countsQ = `
		SELECT
			COUNT(*) AS total,
			COUNT(*) FILTER (WHERE status = 'pending') AS pending,
			COUNT(*) FILTER (WHERE status = 'running') AS running,
			COUNT(*) FILTER (WHERE status = 'completed') AS completed,
			COUNT(*) FILTER (WHERE status = 'failed') AS failed,
			COUNT(*) FILTER (WHERE status = 'retrying') AS retrying,
			COUNT(*) FILTER (WHERE status = 'dead_letter') AS dead_letter,
			COUNT(*) FILTER (WHERE status = 'cancelled') AS cancelled,
			COALESCE(AVG(duration_ms) FILTER (WHERE status = 'completed' AND duration_ms IS NOT NULL), 0) AS avg_ms
		FROM jobs`

	err := r.db.Pool.QueryRow(ctx, countsQ).Scan(
		&stats.TotalJobs, &stats.PendingJobs, &stats.RunningJobs, &stats.CompletedJobs,
		&stats.FailedJobs, &stats.RetryingJobs, &stats.DeadLetterJobs, &stats.CancelledJobs,
		&stats.AvgDurationMs,
	)
	if err != nil {
		return nil, fmt.Errorf("overview job counts: %w", err)
	}

	_ = r.db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM workers WHERE status = 'active'`).Scan(&stats.ActiveWorkers)
	stats.QueueDepth = stats.PendingJobs + stats.RetryingJobs

	finished := stats.CompletedJobs + stats.FailedJobs + stats.DeadLetterJobs
	if finished > 0 {
		stats.SuccessRate = (float64(stats.CompletedJobs) / float64(finished)) * 100.0
	}

	const trendsQ = `
		SELECT
			to_char(date_trunc('hour', created_at), 'HH24:00') AS bucket,
			COUNT(*) FILTER (WHERE status = 'completed') AS completed,
			COUNT(*) FILTER (WHERE status IN ('failed', 'dead_letter')) AS failed,
			COUNT(*) AS total,
			COALESCE(AVG(duration_ms) FILTER (WHERE duration_ms IS NOT NULL), 0) AS avg_ms
		FROM jobs
		WHERE created_at >= NOW() - INTERVAL '24 hours'
		GROUP BY date_trunc('hour', created_at)
		ORDER BY date_trunc('hour', created_at) ASC`

	rows, err := r.db.Pool.Query(ctx, trendsQ)
	if err != nil {
		return nil, fmt.Errorf("overview trends: %w", err)
	}
	defer rows.Close()

	stats.Trends = make([]domain.ExecutionTrend, 0)
	for rows.Next() {
		var t domain.ExecutionTrend
		if err := rows.Scan(&t.Bucket, &t.Completed, &t.Failed, &t.Total, &t.AvgMs); err != nil {
			return nil, err
		}
		stats.Trends = append(stats.Trends, t)
	}
	return &stats, rows.Err()
}
