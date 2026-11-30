package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kestrel-platform/kestrel/backend/internal/api"
	"github.com/kestrel-platform/kestrel/backend/internal/auth"
	"github.com/kestrel-platform/kestrel/backend/internal/config"
	"github.com/kestrel-platform/kestrel/backend/internal/metrics"
	"github.com/kestrel-platform/kestrel/backend/internal/queue"
	"github.com/kestrel-platform/kestrel/backend/internal/repository"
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
		logger.Error("failed to apply database migrations", "err", err)
		os.Exit(1)
	}
	logger.Info("database migrations up to date")

	bus, err := queue.NewRedisBus(ctx, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		logger.Error("failed to connect redis", "err", err)
		os.Exit(1)
	}
	defer bus.Close()

	m := metrics.New()
	authSvc := auth.NewService(cfg.JWTSecret, cfg.JWTExpiry, cfg.BcryptCost)
	userRepo := repository.NewUserRepo(db)
	jobRepo := repository.NewJobRepo(db)
	wfRepo := repository.NewWorkflowRepo(db)
	wkrRepo := repository.NewWorkerRepo(db)
	qRepo := repository.NewQueueRepo(db)
	schRepo := repository.NewScheduleRepo(db)
	wfEngine := workflow.NewEngine(wfRepo, jobRepo, bus, logger)

	wsHub := api.NewWSHub(bus, logger)
	go wsHub.Run(ctx)

	// Periodically refresh queue depth & active worker Prometheus gauges
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if stats, err := jobRepo.GetOverviewStats(ctx); err == nil {
					m.ActiveWorkers.Set(float64(stats.ActiveWorkers))
				}
				if queues, err := qRepo.ListWithStats(ctx); err == nil {
					for _, q := range queues {
						m.QueueDepth.WithLabelValues(q.Name).Set(float64(q.Depth))
					}
				}
			}
		}
	}()

	handler := api.NewHandler(db, bus, authSvc, userRepo, jobRepo, wfRepo, wfEngine, wkrRepo, qRepo, schRepo, m)
	router := api.NewRouter(cfg, handler, wsHub, m, logger)

	srv := &http.Server{
		Addr:         fmt.Sprintf("%s:%d", cfg.APIHost, cfg.APIPort),
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		logger.Info("kestrel API listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server error", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down API server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "err", err)
	}
}
