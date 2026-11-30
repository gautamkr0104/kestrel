package tests

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kestrel-platform/kestrel/backend/internal/domain"
	"github.com/kestrel-platform/kestrel/backend/internal/queue"
	"github.com/kestrel-platform/kestrel/backend/internal/repository"
)

func setupIntegration(t *testing.T) (*repository.DB, *queue.RedisBus) {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	redisAddr := os.Getenv("REDIS_ADDR")
	if dbURL == "" || redisAddr == "" {
		t.Skip("skipping integration test: DATABASE_URL and REDIS_ADDR must be set")
	}
	ctx := context.Background()
	db, err := repository.NewDB(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrate postgres: %v", err)
	}
	bus, err := queue.NewRedisBus(ctx, redisAddr, os.Getenv("REDIS_PASSWORD"), 0)
	if err != nil {
		t.Fatalf("connect redis: %v", err)
	}
	t.Cleanup(func() {
		_ = bus.Close()
		db.Close()
	})
	return db, bus
}

func TestIntegrationJobIdempotencyAndConcurrentClaiming(t *testing.T) {
	db, _ := setupIntegration(t)
	ctx := context.Background()
	jobRepo := repository.NewJobRepo(db)
	wkrRepo := repository.NewWorkerRepo(db)

	// 1. Idempotency key deduplication
	idem := "test-idem-" + uuid.NewString()
	j1, created1, err := jobRepo.Create(ctx, &domain.Job{
		Type:           "compute.hash",
		QueueName:      "default",
		Payload:        json.RawMessage(`{"n":1}`),
		Priority:       10,
		IdempotencyKey: &idem,
		MaxRetries:     2,
		TimeoutSec:     60,
	})
	if err != nil || !created1 {
		t.Fatalf("expected first job creation to succeed: created=%v err=%v", created1, err)
	}
	j2, created2, err := jobRepo.Create(ctx, &domain.Job{
		Type:           "compute.hash",
		QueueName:      "default",
		Payload:        json.RawMessage(`{"n":1}`),
		Priority:       10,
		IdempotencyKey: &idem,
		MaxRetries:     2,
		TimeoutSec:     60,
	})
	if err != nil || created2 || j2.ID != j1.ID {
		t.Fatalf("expected idempotent deduplication returning %s, got id=%s created=%v err=%v", j1.ID, j2.ID, created2, err)
	}

	// 2. Concurrent worker claiming: 10 workers competing for 5 jobs -> each job claimed at most once
	for i := 0; i < 4; i++ {
		_, _, err := jobRepo.Create(ctx, &domain.Job{
			Type:       "compute.hash",
			QueueName:  "default",
			Payload:    json.RawMessage(`{}`),
			Priority:   5,
			MaxRetries: 1,
			TimeoutSec: 60,
		})
		if err != nil {
			t.Fatalf("seed job %d: %v", i, err)
		}
	}

	var mu sync.Mutex
	claimedIDs := make(map[uuid.UUID]string)
	var wg sync.WaitGroup

	for w := 0; w < 10; w++ {
		wID := "test-worker-" + uuid.NewString()[:6]
		_ = wkrRepo.UpsertHeartbeat(ctx, &domain.Worker{
			ID: wID, Hostname: "test-host", Queues: []string{"default"}, Concurrency: 4, Status: domain.WorkerStatusActive,
		})
		wg.Add(1)
		go func(workerID string) {
			defer wg.Done()
			for {
				job, _, err := jobRepo.ClaimNext(ctx, workerID, []string{"default"}, 30*time.Second)
				if err != nil {
					return
				}
				mu.Lock()
				if prev, dup := claimedIDs[job.ID]; dup {
					t.Errorf("DUPLICATE CLAIM: job %s claimed by both %s and %s", job.ID, prev, workerID)
				}
				claimedIDs[job.ID] = workerID
				mu.Unlock()
			}
		}(wID)
	}
	wg.Wait()

	if len(claimedIDs) < 5 {
		t.Fatalf("expected at least 5 jobs claimed, got %d", len(claimedIDs))
	}
}
