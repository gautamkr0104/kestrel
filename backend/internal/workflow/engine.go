package workflow

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/kestrel-platform/kestrel/backend/internal/domain"
	"github.com/kestrel-platform/kestrel/backend/internal/queue"
	"github.com/kestrel-platform/kestrel/backend/internal/repository"
)

// ValidateDAG verifies that workflow steps have unique keys, valid dependency references, and no cycles.
func ValidateDAG(steps []domain.WorkflowStep) error {
	if len(steps) == 0 {
		return fmt.Errorf("%w: workflow must define at least one step", domain.ErrInvalidInput)
	}

	byKey := make(map[string]domain.WorkflowStep, len(steps))
	inDegree := make(map[string]int, len(steps))
	dependents := make(map[string][]string, len(steps))

	for _, s := range steps {
		if s.StepKey == "" {
			return fmt.Errorf("%w: step_key cannot be empty", domain.ErrInvalidInput)
		}
		if _, exists := byKey[s.StepKey]; exists {
			return fmt.Errorf("%w: duplicate step_key %q", domain.ErrInvalidInput, s.StepKey)
		}
		byKey[s.StepKey] = s
		inDegree[s.StepKey] = 0
	}

	for _, s := range steps {
		seenDep := make(map[string]struct{}, len(s.DependsOn))
		for _, dep := range s.DependsOn {
			if dep == s.StepKey {
				return fmt.Errorf("%w: step %q cannot depend on itself", domain.ErrCyclicWorkflow, s.StepKey)
			}
			if _, ok := byKey[dep]; !ok {
				return fmt.Errorf("%w: step %q depends on unknown step %q", domain.ErrInvalidInput, s.StepKey, dep)
			}
			if _, dup := seenDep[dep]; dup {
				continue
			}
			seenDep[dep] = struct{}{}
			inDegree[s.StepKey]++
			dependents[dep] = append(dependents[dep], s.StepKey)
		}
	}

	// Kahn's topological sort to detect cycles.
	queueKeys := make([]string, 0, len(steps))
	for k, deg := range inDegree {
		if deg == 0 {
			queueKeys = append(queueKeys, k)
		}
	}

	visited := 0
	for len(queueKeys) > 0 {
		curr := queueKeys[0]
		queueKeys = queueKeys[1:]
		visited++
		for _, next := range dependents[curr] {
			inDegree[next]--
			if inDegree[next] == 0 {
				queueKeys = append(queueKeys, next)
			}
		}
	}

	if visited != len(steps) {
		return domain.ErrCyclicWorkflow
	}
	return nil
}

// ReadySteps returns all pending steps whose dependencies are all completed.
func ReadySteps(steps []domain.WorkflowStep) []domain.WorkflowStep {
	statusByKey := make(map[string]domain.StepStatus, len(steps))
	for _, s := range steps {
		statusByKey[s.StepKey] = s.Status
	}

	ready := make([]domain.WorkflowStep, 0)
	for _, s := range steps {
		if s.Status != domain.StepStatusPending {
			continue
		}
		allDepsCompleted := true
		for _, dep := range s.DependsOn {
			if statusByKey[dep] != domain.StepStatusCompleted {
				allDepsCompleted = false
				break
			}
		}
		if allDepsCompleted {
			ready = append(ready, s)
		}
	}
	return ready
}

// EvaluateWorkflowStatus computes the aggregate workflow status from its steps.
func EvaluateWorkflowStatus(steps []domain.WorkflowStep) domain.WorkflowStatus {
	if len(steps) == 0 {
		return domain.WorkflowStatusCompleted
	}
	var completed, failed, active int
	for _, s := range steps {
		switch s.Status {
		case domain.StepStatusCompleted, domain.StepStatusSkipped:
			completed++
		case domain.StepStatusFailed, domain.StepStatusCancelled:
			failed++
		case domain.StepStatusQueued, domain.StepStatusRunning:
			active++
		}
	}
	if completed == len(steps) {
		return domain.WorkflowStatusCompleted
	}
	if failed > 0 && active == 0 {
		return domain.WorkflowStatusFailed
	}
	return domain.WorkflowStatusRunning
}

// Engine orchestrates workflow step dispatch and completion tracking.
type Engine struct {
	wfRepo  *repository.WorkflowRepo
	jobRepo *repository.JobRepo
	bus     *queue.RedisBus
	logger  *slog.Logger
}

func NewEngine(wfRepo *repository.WorkflowRepo, jobRepo *repository.JobRepo, bus *queue.RedisBus, logger *slog.Logger) *Engine {
	return &Engine{wfRepo: wfRepo, jobRepo: jobRepo, bus: bus, logger: logger}
}

// StartOrAdvance enqueues any newly unblocked steps for the given workflow and updates its aggregate status.
func (e *Engine) StartOrAdvance(ctx context.Context, workflowID uuid.UUID) error {
	wf, err := e.wfRepo.GetByID(ctx, workflowID)
	if err != nil {
		return err
	}
	if wf.Status == domain.WorkflowStatusCancelled || wf.Status == domain.WorkflowStatusCompleted {
		return nil
	}

	ready := ReadySteps(wf.Steps)
	for _, step := range ready {
		idemKey := fmt.Sprintf("wf:%s:step:%s", wf.ID.String(), step.StepKey)
		wfID := wf.ID
		stepKey := step.StepKey
		job := &domain.Job{
			Type:            step.JobType,
			QueueName:       step.QueueName,
			Payload:         step.Payload,
			Priority:        10,
			IdempotencyKey:  &idemKey,
			WorkflowID:      &wfID,
			WorkflowStepKey: &stepKey,
			CreatedBy:       wf.CreatedBy,
			MaxRetries:      step.MaxRetries,
			TimeoutSec:      step.TimeoutSec,
			ScheduledAt:     time.Now().UTC(),
		}
		createdJob, _, err := e.jobRepo.Create(ctx, job)
		if err != nil {
			e.logger.Error("failed to enqueue workflow step", "workflow_id", wf.ID, "step_key", step.StepKey, "err", err)
			return err
		}
		if err := e.wfRepo.MarkStepQueued(ctx, step.ID, createdJob.ID); err != nil {
			return err
		}
		e.bus.NotifyQueue(ctx, createdJob.QueueName)
		e.bus.PublishEvent(ctx, queue.Event{
			Type:     "workflow.step_queued",
			Resource: "workflow",
			ID:       wf.ID.String(),
			Status:   string(domain.WorkflowStatusRunning),
			Queue:    createdJob.QueueName,
			Message:  fmt.Sprintf("Step %q queued as job %s", step.StepKey, createdJob.ID),
		})
	}

	// Re-read steps to compute accurate aggregate status.
	steps, err := e.wfRepo.ListSteps(ctx, workflowID)
	if err != nil {
		return err
	}
	newStatus := EvaluateWorkflowStatus(steps)
	if err := e.wfRepo.UpdateStatus(ctx, workflowID, newStatus); err != nil {
		return err
	}
	e.bus.PublishEvent(ctx, queue.Event{
		Type:     "workflow.status_updated",
		Resource: "workflow",
		ID:       workflowID.String(),
		Status:   string(newStatus),
	})
	return nil
}
