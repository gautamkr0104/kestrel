package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/kestrel-platform/kestrel/backend/internal/domain"
	"github.com/kestrel-platform/kestrel/backend/internal/metrics"
	"github.com/kestrel-platform/kestrel/backend/internal/queue"
	"github.com/kestrel-platform/kestrel/backend/internal/repository"
	"github.com/kestrel-platform/kestrel/backend/internal/workflow"
)

type Config struct {
	IDPrefix         string
	Queues           []string
	Concurrency      int
	HeartbeatPeriod  time.Duration
	LeaseDuration    time.Duration
	RecoveryInterval time.Duration
	ShutdownTimeout  time.Duration
}

// Pool is a distributed worker node that claims jobs from PostgreSQL, executes them concurrently,
// renews leases, handles exponential-backoff retries, recovers crashed workers' jobs, and advances workflows.
type Pool struct {
	id         string
	hostname   string
	cfg        Config
	jobRepo    *repository.JobRepo
	workerRepo *repository.WorkerRepo
	wfRepo     *repository.WorkflowRepo
	wfEngine   *workflow.Engine
	bus        *queue.RedisBus
	registry   *Registry
	metrics    *metrics.Registry
	logger     *slog.Logger

	activeJobs atomic.Int32
	draining   atomic.Bool
	wg         sync.WaitGroup
}

func NewPool(
	cfg Config,
	jobRepo *repository.JobRepo,
	workerRepo *repository.WorkerRepo,
	wfRepo *repository.WorkflowRepo,
	wfEngine *workflow.Engine,
	bus *queue.RedisBus,
	registry *Registry,
	m *metrics.Registry,
	logger *slog.Logger,
) *Pool {
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "unknown-host"
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 8
	}
	if len(cfg.Queues) == 0 {
		cfg.Queues = []string{"critical", "default", "low"}
	}
	if cfg.HeartbeatPeriod <= 0 {
		cfg.HeartbeatPeriod = 5 * time.Second
	}
	if cfg.LeaseDuration <= 0 {
		cfg.LeaseDuration = 30 * time.Second
	}
	if cfg.RecoveryInterval <= 0 {
		cfg.RecoveryInterval = 10 * time.Second
	}
	if cfg.ShutdownTimeout <= 0 {
		cfg.ShutdownTimeout = 15 * time.Second
	}

	workerID := fmt.Sprintf("%s-%s-%s", cfg.IDPrefix, hostname, uuid.NewString()[:8])
	return &Pool{
		id:         workerID,
		hostname:   hostname,
		cfg:        cfg,
		jobRepo:    jobRepo,
		workerRepo: workerRepo,
		wfRepo:     wfRepo,
		wfEngine:   wfEngine,
		bus:        bus,
		registry:   registry,
		metrics:    m,
		logger:     logger.With("worker_id", workerID),
	}
}

func (p *Pool) ID() string { return p.id }

// Run starts the worker pool until ctx is cancelled, then performs graceful shutdown.
func (p *Pool) Run(ctx context.Context) error {
	p.logger.Info("worker pool starting", "queues", p.cfg.Queues, "concurrency", p.cfg.Concurrency)
	p.sendHeartbeat(ctx, domain.WorkerStatusActive)

	// Background heartbeat loop
	go p.heartbeatLoop(ctx)
	// Background lease-expiration recovery loop
	go p.recoveryLoop(ctx)

	sem := make(chan struct{}, p.cfg.Concurrency)
	notifySub := p.bus.SubscribeQueues(ctx, p.cfg.Queues)
	defer notifySub.Close()
	notifyCh := notifySub.Channel()

	pollTicker := time.NewTicker(1500 * time.Millisecond)
	defer pollTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			p.draining.Store(true)
			p.logger.Info("worker draining in-flight jobs", "active_jobs", p.activeJobs.Load())
			p.sendHeartbeat(context.Background(), domain.WorkerStatusDraining)
			p.waitGracefully()
			p.sendHeartbeat(context.Background(), domain.WorkerStatusOffline)
			p.logger.Info("worker stopped cleanly")
			return nil

		case <-notifyCh:
			p.drainAvailable(ctx, sem)

		case <-pollTicker.C:
			p.drainAvailable(ctx, sem)
		}
	}
}

func (p *Pool) drainAvailable(ctx context.Context, sem chan struct{}) {
	for {
		if ctx.Err() != nil || p.draining.Load() {
			return
		}
		select {
		case sem <- struct{}{}:
		default:
			// Concurrency limit reached
			return
		}

		job, attemptNum, err := p.jobRepo.ClaimNext(ctx, p.id, p.cfg.Queues, p.cfg.LeaseDuration)
		if err != nil {
			<-sem
			if !errors.Is(err, domain.ErrNotFound) {
				p.logger.Error("claim next job failed", "err", err)
			}
			return
		}

		p.activeJobs.Add(1)
		p.wg.Add(1)
		go func(j *domain.Job, att int) {
			defer p.wg.Done()
			defer p.activeJobs.Add(-1)
			defer func() { <-sem }()
			p.executeJob(ctx, j, att)
		}(job, attemptNum)
	}
}

func (p *Pool) executeJob(parentCtx context.Context, job *domain.Job, attemptNum int) {
	start := time.Now()
	p.bus.PublishEvent(parentCtx, queue.Event{
		Type:     "job.started",
		Resource: "job",
		ID:       job.ID.String(),
		Status:   string(domain.JobStatusRunning),
		Queue:    job.QueueName,
		Message:  fmt.Sprintf("Worker %s started attempt %d", p.id, attemptNum),
	})

	if job.WorkflowID != nil && job.WorkflowStepKey != nil {
		_ = p.wfRepo.SyncStepFromJob(parentCtx, *job.WorkflowID, *job.WorkflowStepKey, domain.StepStatusRunning, nil, nil)
	}

	timeout := time.Duration(job.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	execCtx, cancel := context.WithTimeout(parentCtx, timeout)
	defer cancel()

	// Lease renewal ticker while job is running
	leaseDone := make(chan struct{})
	go func() {
		renewEvery := p.cfg.LeaseDuration / 3
		if renewEvery < time.Second {
			renewEvery = time.Second
		}
		ticker := time.NewTicker(renewEvery)
		defer ticker.Stop()
		for {
			select {
			case <-leaseDone:
				return
			case <-execCtx.Done():
				return
			case <-ticker.C:
				if err := p.jobRepo.RenewLease(context.Background(), job.ID, p.id, p.cfg.LeaseDuration); err != nil {
					p.logger.Warn("lease renewal failed", "job_id", job.ID, "err", err)
				}
			}
		}
	}()

	output, logs, execErr := p.registry.Execute(execCtx, job)
	close(leaseDone)

	durationMs := time.Since(start).Milliseconds()
	if p.metrics != nil {
		p.metrics.JobDurationSeconds.WithLabelValues(job.QueueName, job.Type).Observe(float64(durationMs) / 1000.0)
	}

	dbCtx := context.Background()
	if execErr == nil {
		if err := p.jobRepo.Complete(dbCtx, job.ID, p.id, attemptNum, output, logs, durationMs); err != nil {
			p.logger.Error("complete job failed", "job_id", job.ID, "err", err)
			return
		}
		if p.metrics != nil {
			p.metrics.JobsProcessedTotal.WithLabelValues(job.QueueName, job.Type, "completed").Inc()
		}
		p.bus.PublishEvent(dbCtx, queue.Event{
			Type:     "job.completed",
			Resource: "job",
			ID:       job.ID.String(),
			Status:   string(domain.JobStatusCompleted),
			Queue:    job.QueueName,
			Message:  fmt.Sprintf("Completed in %dms", durationMs),
		})
		if job.WorkflowID != nil && job.WorkflowStepKey != nil {
			_ = p.wfRepo.SyncStepFromJob(dbCtx, *job.WorkflowID, *job.WorkflowStepKey, domain.StepStatusCompleted, output, nil)
			_ = p.wfEngine.StartOrAdvance(dbCtx, *job.WorkflowID)
		}
		return
	}

	// Failure / Retry / Dead-letter path
	var nextRetryAt *time.Time
	if attemptNum <= job.MaxRetries {
		backoff := CalculateBackoff(attemptNum, 2*time.Second, 5*time.Minute)
		t := time.Now().UTC().Add(backoff)
		nextRetryAt = &t
		if p.metrics != nil {
			p.metrics.JobRetriesTotal.WithLabelValues(job.QueueName, job.Type).Inc()
		}
	}

	errText := execErr.Error()
	newStatus, err := p.jobRepo.FailOrRetry(dbCtx, job.ID, p.id, attemptNum, errText, logs, durationMs, nextRetryAt)
	if err != nil {
		p.logger.Error("fail/retry job failed", "job_id", job.ID, "err", err)
		return
	}
	if p.metrics != nil {
		p.metrics.JobsProcessedTotal.WithLabelValues(job.QueueName, job.Type, string(newStatus)).Inc()
	}

	p.bus.PublishEvent(dbCtx, queue.Event{
		Type:     "job." + string(newStatus),
		Resource: "job",
		ID:       job.ID.String(),
		Status:   string(newStatus),
		Queue:    job.QueueName,
		Message:  errText,
	})

	if newStatus == domain.JobStatusDeadLetter && job.WorkflowID != nil && job.WorkflowStepKey != nil {
		_ = p.wfRepo.SyncStepFromJob(dbCtx, *job.WorkflowID, *job.WorkflowStepKey, domain.StepStatusFailed, nil, &errText)
		_ = p.wfEngine.StartOrAdvance(dbCtx, *job.WorkflowID)
	}
}

func (p *Pool) heartbeatLoop(ctx context.Context) {
	ticker := time.NewTicker(p.cfg.HeartbeatPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			status := domain.WorkerStatusActive
			if p.draining.Load() {
				status = domain.WorkerStatusDraining
			}
			p.sendHeartbeat(ctx, status)
		}
	}
}

func (p *Pool) sendHeartbeat(ctx context.Context, status domain.WorkerStatus) {
	meta, _ := json.Marshal(map[string]any{"pid": os.Getpid()})
	w := &domain.Worker{
		ID:          p.id,
		Hostname:    p.hostname,
		Queues:      p.cfg.Queues,
		Concurrency: p.cfg.Concurrency,
		ActiveJobs:  int(p.activeJobs.Load()),
		Status:      status,
		Version:     "1.0.0",
		Metadata:    meta,
	}
	if err := p.workerRepo.UpsertHeartbeat(ctx, w); err != nil {
		p.logger.Warn("heartbeat failed", "err", err)
	}
}

func (p *Pool) recoveryLoop(ctx context.Context) {
	ticker := time.NewTicker(p.cfg.RecoveryInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			recovered, err := p.jobRepo.RecoverExpiredLeases(ctx)
			if err != nil {
				p.logger.Warn("lease recovery failed", "err", err)
			} else if recovered > 0 {
				p.logger.Warn("recovered expired job leases", "count", recovered)
				for _, q := range p.cfg.Queues {
					p.bus.NotifyQueue(ctx, q)
				}
			}
			_, _ = p.workerRepo.MarkStaleOffline(ctx, p.cfg.HeartbeatPeriod*4)
		}
	}
}

func (p *Pool) waitGracefully() {
	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(p.cfg.ShutdownTimeout):
		p.logger.Warn("graceful shutdown timeout reached; remaining jobs will be recovered via lease expiration")
	}
}
