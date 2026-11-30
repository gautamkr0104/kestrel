package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/kestrel-platform/kestrel/backend/internal/queue"
	"github.com/kestrel-platform/kestrel/backend/internal/repository"
	"github.com/robfig/cron/v3"
)

var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

// NextRunTime validates a cron expression and IANA timezone and computes the next execution time after `from`.
func NextRunTime(cronExpr, timezone string, from time.Time) (time.Time, error) {
	if timezone == "" {
		timezone = "UTC"
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid timezone %q: %w", timezone, err)
	}
	sched, err := cronParser.Parse(cronExpr)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid cron expression %q: %w", cronExpr, err)
	}
	return sched.Next(from.In(loc)).UTC(), nil
}

// Scheduler polls due cron schedules and dispatches jobs without duplicate triggers.
type Scheduler struct {
	schedRepo    *repository.ScheduleRepo
	bus          *queue.RedisBus
	pollInterval time.Duration
	lockTTL      time.Duration
	instanceID   string
	logger       *slog.Logger
}

func New(schedRepo *repository.ScheduleRepo, bus *queue.RedisBus, pollInterval, lockTTL time.Duration, instanceID string, logger *slog.Logger) *Scheduler {
	return &Scheduler{
		schedRepo:    schedRepo,
		bus:          bus,
		pollInterval: pollInterval,
		lockTTL:      lockTTL,
		instanceID:   instanceID,
		logger:       logger,
	}
}

// Run starts the scheduler loop until ctx is cancelled.
func (s *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(s.pollInterval)
	defer ticker.Stop()

	s.logger.Info("scheduler started", "poll_interval", s.pollInterval.String(), "instance", s.instanceID)
	s.tick(ctx)

	for {
		select {
		case <-ctx.Done():
			s.logger.Info("scheduler stopping")
			return
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

func (s *Scheduler) tick(ctx context.Context) {
	acquired, err := s.bus.AcquireLock(ctx, "scheduler:tick", s.instanceID, s.lockTTL)
	if err != nil {
		s.logger.Warn("scheduler lock check failed", "err", err)
		return
	}
	if !acquired {
		return
	}

	jobs, err := s.schedRepo.ClaimAndAdvanceDue(ctx, NextRunTime)
	if err != nil {
		s.logger.Error("scheduler claim due failed", "err", err)
		return
	}
	for _, j := range jobs {
		s.bus.NotifyQueue(ctx, j.QueueName)
		s.bus.PublishEvent(ctx, queue.Event{
			Type:     "schedule.triggered",
			Resource: "job",
			ID:       j.ID.String(),
			Status:   string(j.Status),
			Queue:    j.QueueName,
			Message:  fmt.Sprintf("Scheduled job %s (%s) enqueued", j.ID, j.Type),
		})
	}
}
