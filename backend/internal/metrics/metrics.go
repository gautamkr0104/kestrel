package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Registry holds all Kestrel Prometheus metrics.
type Registry struct {
	HTTPRequestsTotal   *prometheus.CounterVec
	HTTPRequestDuration *prometheus.HistogramVec

	JobsSubmittedTotal *prometheus.CounterVec
	JobsProcessedTotal *prometheus.CounterVec
	JobDurationSeconds *prometheus.HistogramVec
	JobRetriesTotal    *prometheus.CounterVec

	ActiveWorkers prometheus.Gauge
	QueueDepth    *prometheus.GaugeVec
}

// New creates and registers all Kestrel Prometheus metrics on the default registerer.
func New() *Registry {
	return &Registry{
		HTTPRequestsTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Namespace: "kestrel",
			Name:      "http_requests_total",
			Help:      "Total HTTP requests handled by the API server.",
		}, []string{"method", "path", "status"}),

		HTTPRequestDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "kestrel",
			Name:      "http_request_duration_seconds",
			Help:      "HTTP request latency distribution in seconds.",
			Buckets:   prometheus.DefBuckets,
		}, []string{"method", "path"}),

		JobsSubmittedTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Namespace: "kestrel",
			Name:      "jobs_submitted_total",
			Help:      "Total number of jobs submitted.",
		}, []string{"queue", "type"}),

		JobsProcessedTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Namespace: "kestrel",
			Name:      "jobs_processed_total",
			Help:      "Total number of jobs processed by workers.",
		}, []string{"queue", "type", "status"}),

		JobDurationSeconds: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "kestrel",
			Name:      "job_duration_seconds",
			Help:      "Job execution duration distribution in seconds.",
			Buckets:   []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60},
		}, []string{"queue", "type"}),

		JobRetriesTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Namespace: "kestrel",
			Name:      "job_retries_total",
			Help:      "Total number of job retry attempts scheduled.",
		}, []string{"queue", "type"}),

		ActiveWorkers: promauto.NewGauge(prometheus.GaugeOpts{
			Namespace: "kestrel",
			Name:      "active_workers",
			Help:      "Number of currently active distributed workers.",
		}),

		QueueDepth: promauto.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "kestrel",
			Name:      "queue_depth",
			Help:      "Number of pending or retrying jobs per queue.",
		}, []string{"queue"}),
	}
}
