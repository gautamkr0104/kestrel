package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	EventsChannel      = "kestrel:events"
	QueueNotifyPrefix  = "kestrel:notify:"
)

// Event represents a real-time platform event broadcast over Redis Pub/Sub and WebSockets.
type Event struct {
	Type      string    `json:"type"`
	Resource  string    `json:"resource"`
	ID        string    `json:"id"`
	Status    string    `json:"status,omitempty"`
	Queue     string    `json:"queue,omitempty"`
	Message   string    `json:"message,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// RedisBus wraps go-redis for queue notifications, event broadcasting, and distributed locks.
type RedisBus struct {
	Client *redis.Client
}

// NewRedisBus connects to Redis and verifies connectivity.
func NewRedisBus(ctx context.Context, addr, password string, db int) (*RedisBus, error) {
	client := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     password,
		DB:           db,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
	})
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}
	return &RedisBus{Client: client}, nil
}

func (r *RedisBus) Close() error {
	if r == nil || r.Client == nil {
		return nil
	}
	return r.Client.Close()
}

func (r *RedisBus) Ping(ctx context.Context) error {
	return r.Client.Ping(ctx).Err()
}

// NotifyQueue wakes up workers listening on the specified queue.
func (r *RedisBus) NotifyQueue(ctx context.Context, queueName string) {
	if r == nil || r.Client == nil {
		return
	}
	_ = r.Client.Publish(ctx, QueueNotifyPrefix+queueName, "1").Err()
}

// SubscribeQueues subscribes to job notification channels for the given queues.
func (r *RedisBus) SubscribeQueues(ctx context.Context, queues []string) *redis.PubSub {
	channels := make([]string, len(queues))
	for i, q := range queues {
		channels[i] = QueueNotifyPrefix + q
	}
	return r.Client.Subscribe(ctx, channels...)
}

// PublishEvent broadcasts a real-time event to WebSocket subscribers.
func (r *RedisBus) PublishEvent(ctx context.Context, ev Event) {
	if r == nil || r.Client == nil {
		return
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	payload, err := json.Marshal(ev)
	if err != nil {
		return
	}
	_ = r.Client.Publish(ctx, EventsChannel, payload).Err()
}

// SubscribeEvents subscribes to the global platform event stream.
func (r *RedisBus) SubscribeEvents(ctx context.Context) *redis.PubSub {
	return r.Client.Subscribe(ctx, EventsChannel)
}

// AcquireLock attempts to acquire a short-lived distributed lock using SET NX PX.
func (r *RedisBus) AcquireLock(ctx context.Context, key, owner string, ttl time.Duration) (bool, error) {
	if r == nil || r.Client == nil {
		return true, nil
	}
	return r.Client.SetNX(ctx, "kestrel:lock:"+key, owner, ttl).Result()
}
