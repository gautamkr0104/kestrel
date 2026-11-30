package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type JobStatus string

const (
	JobStatusPending    JobStatus = "pending"
	JobStatusRunning    JobStatus = "running"
	JobStatusCompleted  JobStatus = "completed"
	JobStatusFailed     JobStatus = "failed"
	JobStatusRetrying   JobStatus = "retrying"
	JobStatusCancelled  JobStatus = "cancelled"
	JobStatusDeadLetter JobStatus = "dead_letter"
)

var validJobTransitions = map[JobStatus][]JobStatus{
	JobStatusPending:    {JobStatusRunning, JobStatusCancelled},
	JobStatusRunning:    {JobStatusCompleted, JobStatusFailed, JobStatusRetrying, JobStatusCancelled, JobStatusDeadLetter},
	JobStatusRetrying:   {JobStatusRunning, JobStatusCancelled, JobStatusDeadLetter},
	JobStatusFailed:     {JobStatusPending, JobStatusRetrying}, // replay
	JobStatusDeadLetter: {JobStatusPending},                    // replay
	JobStatusCancelled:  {JobStatusPending},                    // replay
	JobStatusCompleted:  {},
}

// CanTransitionJobStatus checks whether transitioning from oldStatus to newStatus is allowed.
func CanTransitionJobStatus(from, to JobStatus) bool {
	allowed, ok := validJobTransitions[from]
	if !ok {
		return false
	}
	for _, candidate := range allowed {
		if candidate == to {
			return true
		}
	}
	return false
}

// IsTerminalJobStatus returns true for states that require explicit replay to run again.
func IsTerminalJobStatus(s JobStatus) bool {
	return s == JobStatusCompleted || s == JobStatusFailed || s == JobStatusCancelled || s == JobStatusDeadLetter
}

type WorkflowStatus string

const (
	WorkflowStatusPending   WorkflowStatus = "pending"
	WorkflowStatusRunning   WorkflowStatus = "running"
	WorkflowStatusCompleted WorkflowStatus = "completed"
	WorkflowStatusFailed    WorkflowStatus = "failed"
	WorkflowStatusCancelled WorkflowStatus = "cancelled"
)

type StepStatus string

const (
	StepStatusPending   StepStatus = "pending"
	StepStatusQueued    StepStatus = "queued"
	StepStatusRunning   StepStatus = "running"
	StepStatusCompleted StepStatus = "completed"
	StepStatusFailed    StepStatus = "failed"
	StepStatusSkipped   StepStatus = "skipped"
	StepStatusCancelled StepStatus = "cancelled"
)

type WorkerStatus string

const (
	WorkerStatusActive   WorkerStatus = "active"
	WorkerStatusDraining WorkerStatus = "draining"
	WorkerStatusOffline  WorkerStatus = "offline"
)

type User struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type APIKey struct {
	ID         uuid.UUID  `json:"id"`
	UserID     uuid.UUID  `json:"user_id"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"key_prefix"`
	KeyHash    string     `json:"-"`
	Scopes     []string   `json:"scopes"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type Queue struct {
	Name           string    `json:"name"`
	Description    string    `json:"description"`
	PriorityWeight int       `json:"priority_weight"`
	MaxConcurrency int       `json:"max_concurrency"`
	Paused         bool      `json:"paused"`
	Depth          int64     `json:"depth"`
	RunningCount   int64     `json:"running_count"`
	FailedCount    int64     `json:"failed_count"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Worker struct {
	ID              string          `json:"id"`
	Hostname        string          `json:"hostname"`
	Queues          []string        `json:"queues"`
	Concurrency     int             `json:"concurrency"`
	ActiveJobs      int             `json:"active_jobs"`
	Status          WorkerStatus    `json:"status"`
	Version         string          `json:"version"`
	Metadata        json.RawMessage `json:"metadata"`
	LastHeartbeatAt time.Time       `json:"last_heartbeat_at"`
	RegisteredAt    time.Time       `json:"registered_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type Job struct {
	ID              uuid.UUID       `json:"id"`
	Type            string          `json:"type"`
	QueueName       string          `json:"queue_name"`
	Payload         json.RawMessage `json:"payload"`
	Result          json.RawMessage `json:"result,omitempty"`
	Status          JobStatus       `json:"status"`
	Priority        int             `json:"priority"`
	IdempotencyKey  *string         `json:"idempotency_key,omitempty"`
	WorkflowID      *uuid.UUID      `json:"workflow_id,omitempty"`
	WorkflowStepKey *string         `json:"workflow_step_key,omitempty"`
	ScheduleID      *uuid.UUID      `json:"schedule_id,omitempty"`
	CreatedBy       *uuid.UUID      `json:"created_by,omitempty"`
	WorkerID        *string         `json:"worker_id,omitempty"`
	Attempt         int             `json:"attempt"`
	MaxRetries      int             `json:"max_retries"`
	TimeoutSec      int             `json:"timeout_sec"`
	ScheduledAt     time.Time       `json:"scheduled_at"`
	NextRetryAt     *time.Time      `json:"next_retry_at,omitempty"`
	LeaseExpiresAt  *time.Time      `json:"lease_expires_at,omitempty"`
	StartedAt       *time.Time      `json:"started_at,omitempty"`
	CompletedAt     *time.Time      `json:"completed_at,omitempty"`
	DurationMs      *int64          `json:"duration_ms,omitempty"`
	LastError       *string         `json:"last_error,omitempty"`
	Metadata        json.RawMessage `json:"metadata"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type ExecutionAttempt struct {
	ID         uuid.UUID       `json:"id"`
	JobID      uuid.UUID       `json:"job_id"`
	AttemptNum int             `json:"attempt_num"`
	WorkerID   *string         `json:"worker_id,omitempty"`
	Status     string          `json:"status"`
	Logs       string          `json:"logs"`
	Error      *string         `json:"error,omitempty"`
	Output     json.RawMessage `json:"output,omitempty"`
	StartedAt  time.Time       `json:"started_at"`
	FinishedAt *time.Time      `json:"finished_at,omitempty"`
	DurationMs *int64          `json:"duration_ms,omitempty"`
}

type JobEvent struct {
	ID        uuid.UUID       `json:"id"`
	JobID     uuid.UUID       `json:"job_id"`
	EventType string          `json:"event_type"`
	OldStatus *string         `json:"old_status,omitempty"`
	NewStatus *string         `json:"new_status,omitempty"`
	Message   string          `json:"message"`
	Metadata  json.RawMessage `json:"metadata"`
	CreatedAt time.Time       `json:"created_at"`
}

type Workflow struct {
	ID          uuid.UUID       `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Status      WorkflowStatus  `json:"status"`
	Definition  json.RawMessage `json:"definition"`
	Context     json.RawMessage `json:"context"`
	CreatedBy   *uuid.UUID      `json:"created_by,omitempty"`
	Steps       []WorkflowStep  `json:"steps,omitempty"`
	StartedAt   *time.Time      `json:"started_at,omitempty"`
	CompletedAt *time.Time      `json:"completed_at,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type WorkflowStep struct {
	ID          uuid.UUID       `json:"id"`
	WorkflowID  uuid.UUID       `json:"workflow_id"`
	StepKey     string          `json:"step_key"`
	Name        string          `json:"name"`
	JobType     string          `json:"job_type"`
	QueueName   string          `json:"queue_name"`
	Payload     json.RawMessage `json:"payload"`
	DependsOn   []string        `json:"depends_on"`
	MaxRetries  int             `json:"max_retries"`
	TimeoutSec  int             `json:"timeout_sec"`
	Status      StepStatus      `json:"status"`
	JobID       *uuid.UUID      `json:"job_id,omitempty"`
	Output      json.RawMessage `json:"output,omitempty"`
	Error       *string         `json:"error,omitempty"`
	StartedAt   *time.Time      `json:"started_at,omitempty"`
	CompletedAt *time.Time      `json:"completed_at,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type Schedule struct {
	ID          uuid.UUID       `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	CronExpr    string          `json:"cron_expr"`
	Timezone    string          `json:"timezone"`
	JobType     string          `json:"job_type"`
	QueueName   string          `json:"queue_name"`
	Payload     json.RawMessage `json:"payload"`
	Priority    int             `json:"priority"`
	MaxRetries  int             `json:"max_retries"`
	TimeoutSec  int             `json:"timeout_sec"`
	Enabled     bool            `json:"enabled"`
	LastRunAt   *time.Time      `json:"last_run_at,omitempty"`
	NextRunAt   time.Time       `json:"next_run_at"`
	LastJobID   *uuid.UUID      `json:"last_job_id,omitempty"`
	CreatedBy   *uuid.UUID      `json:"created_by,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type AuditLog struct {
	ID           uuid.UUID       `json:"id"`
	ActorUserID  *uuid.UUID      `json:"actor_user_id,omitempty"`
	ActorType    string          `json:"actor_type"`
	Action       string          `json:"action"`
	ResourceType string          `json:"resource_type"`
	ResourceID   string          `json:"resource_id"`
	IPAddress    string          `json:"ip_address"`
	Details      json.RawMessage `json:"details"`
	CreatedAt    time.Time       `json:"created_at"`
}

type OverviewStats struct {
	TotalJobs       int64            `json:"total_jobs"`
	PendingJobs     int64            `json:"pending_jobs"`
	RunningJobs     int64            `json:"running_jobs"`
	CompletedJobs   int64            `json:"completed_jobs"`
	FailedJobs      int64            `json:"failed_jobs"`
	RetryingJobs    int64            `json:"retrying_jobs"`
	DeadLetterJobs  int64            `json:"dead_letter_jobs"`
	CancelledJobs   int64            `json:"cancelled_jobs"`
	ActiveWorkers   int64            `json:"active_workers"`
	QueueDepth      int64            `json:"queue_depth"`
	SuccessRate     float64          `json:"success_rate"`
	AvgDurationMs   float64          `json:"avg_duration_ms"`
	Trends          []ExecutionTrend `json:"trends"`
}

type ExecutionTrend struct {
	Bucket    string `json:"bucket"`
	Completed int64  `json:"completed"`
	Failed    int64  `json:"failed"`
	Total     int64  `json:"total"`
	AvgMs     float64 `json:"avg_ms"`
}
