package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kestrel-platform/kestrel/backend/internal/domain"
)

type WorkflowRepo struct {
	db *DB
}

func NewWorkflowRepo(db *DB) *WorkflowRepo {
	return &WorkflowRepo{db: db}
}

func (r *WorkflowRepo) CreateWithSteps(ctx context.Context, wf *domain.Workflow, steps []domain.WorkflowStep) (*domain.Workflow, error) {
	if len(wf.Definition) == 0 {
		wf.Definition = json.RawMessage(`{}`)
	}
	if len(wf.Context) == 0 {
		wf.Context = json.RawMessage(`{}`)
	}

	var created *domain.Workflow
	err := r.db.WithTx(ctx, func(tx pgx.Tx) error {
		const wfQ = `
			INSERT INTO workflows (name, description, status, definition, context, created_by)
			VALUES ($1, $2, 'pending', $3, $4, $5)
			RETURNING id, name, description, status, definition, context, created_by, started_at, completed_at, created_at, updated_at`

		var w domain.Workflow
		err := tx.QueryRow(ctx, wfQ, wf.Name, wf.Description, wf.Definition, wf.Context, wf.CreatedBy).Scan(
			&w.ID, &w.Name, &w.Description, &w.Status, &w.Definition, &w.Context,
			&w.CreatedBy, &w.StartedAt, &w.CompletedAt, &w.CreatedAt, &w.UpdatedAt,
		)
		if err != nil {
			return fmt.Errorf("insert workflow: %w", err)
		}

		const stepQ = `
			INSERT INTO workflow_steps (
				workflow_id, step_key, name, job_type, queue_name, payload, depends_on, max_retries, timeout_sec, status
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'pending')
			RETURNING id, workflow_id, step_key, name, job_type, queue_name, payload, depends_on, max_retries, timeout_sec, status, job_id, output, error, started_at, completed_at, created_at, updated_at`

		w.Steps = make([]domain.WorkflowStep, 0, len(steps))
		for _, s := range steps {
			if len(s.Payload) == 0 {
				s.Payload = json.RawMessage(`{}`)
			}
			if s.QueueName == "" {
				s.QueueName = "default"
			}
			if s.DependsOn == nil {
				s.DependsOn = []string{}
			}
			if s.TimeoutSec <= 0 {
				s.TimeoutSec = 300
			}
			var saved domain.WorkflowStep
			err := tx.QueryRow(ctx, stepQ,
				w.ID, s.StepKey, s.Name, s.JobType, s.QueueName, s.Payload, s.DependsOn, s.MaxRetries, s.TimeoutSec,
			).Scan(
				&saved.ID, &saved.WorkflowID, &saved.StepKey, &saved.Name, &saved.JobType, &saved.QueueName,
				&saved.Payload, &saved.DependsOn, &saved.MaxRetries, &saved.TimeoutSec, &saved.Status,
				&saved.JobID, &saved.Output, &saved.Error, &saved.StartedAt, &saved.CompletedAt, &saved.CreatedAt, &saved.UpdatedAt,
			)
			if err != nil {
				return fmt.Errorf("insert workflow step %s: %w", s.StepKey, err)
			}
			w.Steps = append(w.Steps, saved)
		}

		created = &w
		return nil
	})
	return created, err
}

func (r *WorkflowRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Workflow, error) {
	const wfQ = `
		SELECT id, name, description, status, definition, context, created_by, started_at, completed_at, created_at, updated_at
		FROM workflows WHERE id = $1`
	var w domain.Workflow
	err := r.db.Pool.QueryRow(ctx, wfQ, id).Scan(
		&w.ID, &w.Name, &w.Description, &w.Status, &w.Definition, &w.Context,
		&w.CreatedBy, &w.StartedAt, &w.CompletedAt, &w.CreatedAt, &w.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	steps, err := r.ListSteps(ctx, id)
	if err != nil {
		return nil, err
	}
	w.Steps = steps
	return &w, nil
}

func (r *WorkflowRepo) ListSteps(ctx context.Context, workflowID uuid.UUID) ([]domain.WorkflowStep, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, workflow_id, step_key, name, job_type, queue_name, payload, depends_on,
		       max_retries, timeout_sec, status, job_id, output, error, started_at, completed_at, created_at, updated_at
		FROM workflow_steps WHERE workflow_id = $1 ORDER BY created_at ASC`, workflowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	steps := make([]domain.WorkflowStep, 0)
	for rows.Next() {
		var s domain.WorkflowStep
		if err := rows.Scan(
			&s.ID, &s.WorkflowID, &s.StepKey, &s.Name, &s.JobType, &s.QueueName,
			&s.Payload, &s.DependsOn, &s.MaxRetries, &s.TimeoutSec, &s.Status,
			&s.JobID, &s.Output, &s.Error, &s.StartedAt, &s.CompletedAt, &s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, err
		}
		steps = append(steps, s)
	}
	return steps, rows.Err()
}

func (r *WorkflowRepo) List(ctx context.Context, limit, offset int) ([]domain.Workflow, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	var total int64
	if err := r.db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM workflows`).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, name, description, status, definition, context, created_by, started_at, completed_at, created_at, updated_at
		FROM workflows ORDER BY created_at DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]domain.Workflow, 0)
	for rows.Next() {
		var w domain.Workflow
		if err := rows.Scan(
			&w.ID, &w.Name, &w.Description, &w.Status, &w.Definition, &w.Context,
			&w.CreatedBy, &w.StartedAt, &w.CompletedAt, &w.CreatedAt, &w.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		out = append(out, w)
	}
	return out, total, rows.Err()
}

func (r *WorkflowRepo) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.WorkflowStatus) error {
	_, err := r.db.Pool.Exec(ctx, `
		UPDATE workflows
		SET status = $2,
		    started_at = CASE WHEN $2 = 'running' AND started_at IS NULL THEN NOW() ELSE started_at END,
		    completed_at = CASE WHEN $2 IN ('completed', 'failed', 'cancelled') THEN NOW() ELSE completed_at END,
		    updated_at = NOW()
		WHERE id = $1`, id, string(status))
	return err
}

func (r *WorkflowRepo) MarkStepQueued(ctx context.Context, stepID, jobID uuid.UUID) error {
	_, err := r.db.Pool.Exec(ctx, `
		UPDATE workflow_steps
		SET status = 'queued', job_id = $2, started_at = COALESCE(started_at, NOW()), updated_at = NOW()
		WHERE id = $1 AND status = 'pending'`, stepID, jobID)
	return err
}

func (r *WorkflowRepo) SyncStepFromJob(ctx context.Context, workflowID uuid.UUID, stepKey string, status domain.StepStatus, output json.RawMessage, errMsg *string) error {
	_, err := r.db.Pool.Exec(ctx, `
		UPDATE workflow_steps
		SET status = $3,
		    output = COALESCE($4, output),
		    error = $5,
		    completed_at = CASE WHEN $3 IN ('completed', 'failed', 'skipped', 'cancelled') THEN NOW() ELSE completed_at END,
		    updated_at = NOW()
		WHERE workflow_id = $1 AND step_key = $2`,
		workflowID, stepKey, string(status), output, errMsg,
	)
	return err
}

func (r *WorkflowRepo) ResetFailedSteps(ctx context.Context, workflowID uuid.UUID) error {
	return r.db.WithTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE workflow_steps
			SET status = 'pending', job_id = NULL, error = NULL, completed_at = NULL, updated_at = NOW()
			WHERE workflow_id = $1 AND status IN ('failed', 'cancelled')`, workflowID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE workflows SET status = 'running', completed_at = NULL, updated_at = NOW() WHERE id = $1`, workflowID)
		return err
	})
}
