package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/kestrel-platform/kestrel/backend/internal/config"
	"github.com/kestrel-platform/kestrel/backend/internal/metrics"
	"github.com/kestrel-platform/kestrel/backend/internal/queue"
	"github.com/kestrel-platform/kestrel/backend/internal/repository"
	"github.com/kestrel-platform/kestrel/backend/internal/worker"
	"github.com/kestrel-platform/kestrel/backend/internal/workflow"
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

	jobRepo := repository.NewJobRepo(db)
	workerRepo := repository.NewWorkerRepo(db)
	wfRepo := repository.NewWorkflowRepo(db)
	wfEngine := workflow.NewEngine(wfRepo, jobRepo, bus, logger)
	registry := worker.NewRegistry()
	m := metrics.New()

	pool := worker.NewPool(worker.Config{
		IDPrefix:         cfg.WorkerIDPrefix,
		Queues:           []string{"critical", "default", "low"},
		Concurrency:      cfg.WorkerConcurrency,
		HeartbeatPeriod:  cfg.WorkerHeartbeatPeriod,
		LeaseDuration:    cfg.WorkerLeaseDuration,
		RecoveryInterval: cfg.WorkerRecoveryInterval,
		ShutdownTimeout:  cfg.WorkerShutdownTimeout,
	}, jobRepo, workerRepo, wfRepo, wfEngine, bus, registry, m, logger)

	if err := pool.Run(ctx); err != nil {
		logger.Error("worker pool exited with error", "err", err)
		os.Exit(1)
	}
}
