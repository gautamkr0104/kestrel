package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/google/uuid"
	"github.com/kestrel-platform/kestrel/backend/internal/config"
	"github.com/kestrel-platform/kestrel/backend/internal/queue"
	"github.com/kestrel-platform/kestrel/backend/internal/repository"
	"github.com/kestrel-platform/kestrel/backend/internal/scheduler"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load config", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := repository.NewDB(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to connect postgres", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		logger.Error("failed to apply migrations", "err", err)
		os.Exit(1)
	}

	bus, err := queue.NewRedisBus(ctx, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		logger.Error("failed to connect redis", "err", err)
		os.Exit(1)
	}
	defer bus.Close()

	schedRepo := repository.NewScheduleRepo(db)
	instanceID := "scheduler-" + uuid.NewString()[:8]
	sched := scheduler.New(schedRepo, bus, cfg.SchedulerPollInterval, cfg.SchedulerLockTTL, instanceID, logger)
	sched.Run(ctx)
}
