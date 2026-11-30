package api

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/kestrel-platform/kestrel/backend/internal/config"
	"github.com/kestrel-platform/kestrel/backend/internal/metrics"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// NewRouter constructs the HTTP router with middleware, public endpoints, and authenticated v1 APIs.
func NewRouter(cfg *config.Config, h *Handler, wsHub *WSHub, m *metrics.Registry, logger *slog.Logger) http.Handler {
	r := chi.NewRouter()

	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.CORSAllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-API-Key"},
		AllowCredentials: true,
		MaxAge:           300,
	}))
	r.Use(RateLimiter(cfg.RateLimitRPS, cfg.RateLimitBurst))
	r.Use(RequestLoggerAndMetrics(logger, m))

	// Operational & observability endpoints
	r.Get("/healthz", h.Healthz)
	r.Get("/readyz", h.Readyz)
	r.Handle("/metrics", promhttp.Handler())

	r.Route("/api/v1", func(v1 chi.Router) {
		v1.Get("/openapi.json", h.OpenAPISpec)
		v1.Get("/ws", wsHub.ServeWS)

		v1.Post("/auth/register", h.Register)
		v1.Post("/auth/login", h.Login)

		v1.Group(func(authed chi.Router) {
			authed.Use(Authenticate(h.authSvc, h.userRepo))

			authed.Get("/auth/me", h.Me)
			authed.Get("/overview", h.Overview)

			authed.Get("/api-keys", h.ListAPIKeys)
			authed.Post("/api-keys", h.CreateAPIKey)
			authed.Delete("/api-keys/{id}", h.RevokeAPIKey)

			authed.Get("/jobs", h.ListJobs)
			authed.Post("/jobs", h.SubmitJob)
			authed.Get("/jobs/{id}", h.GetJob)
			authed.Post("/jobs/{id}/cancel", h.CancelJob)
			authed.Post("/jobs/{id}/replay", h.ReplayJob)

			authed.Get("/workflows", h.ListWorkflows)
			authed.Post("/workflows", h.CreateWorkflow)
			authed.Get("/workflows/{id}", h.GetWorkflow)
			authed.Post("/workflows/{id}/retry", h.RetryWorkflow)

			authed.Get("/workers", h.ListWorkers)

			authed.Get("/queues", h.ListQueues)
			authed.Post("/queues", h.UpsertQueue)
			authed.Post("/queues/{name}/pause", h.PauseQueue)
			authed.Post("/queues/{name}/resume", h.ResumeQueue)

			authed.Get("/schedules", h.ListSchedules)
			authed.Post("/schedules", h.CreateSchedule)
			authed.Post("/schedules/{id}/toggle", h.ToggleSchedule)
			authed.Delete("/schedules/{id}", h.DeleteSchedule)

			authed.Get("/audit-logs", h.ListAuditLogs)
		})
	})

	return r
}
