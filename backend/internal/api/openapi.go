package api

import "net/http"

const openAPISpec = `{
  "openapi": "3.0.3",
  "info": {
    "title": "Kestrel Distributed Workflow Orchestration API",
    "version": "1.0.0",
    "description": "REST and WebSocket API for Kestrel distributed job orchestration, DAG workflows, cron scheduling, and worker observability."
  },
  "servers": [{ "url": "/api/v1" }],
  "components": {
    "securitySchemes": {
      "bearerAuth": { "type": "http", "scheme": "bearer", "bearerFormat": "JWT" },
      "apiKeyAuth": { "type": "apiKey", "in": "header", "name": "X-API-Key" }
    }
  },
  "security": [{ "bearerAuth": [] }, { "apiKeyAuth": [] }],
  "paths": {
    "/auth/register": { "post": { "summary": "Register a new user", "security": [] } },
    "/auth/login": { "post": { "summary": "Authenticate and obtain JWT", "security": [] } },
    "/auth/me": { "get": { "summary": "Get current authenticated user" } },
    "/overview": { "get": { "summary": "Get platform-wide metrics and 24h execution trends" } },
    "/jobs": {
      "get": { "summary": "List jobs with filtering, sorting, and pagination" },
      "post": { "summary": "Submit a background or delayed job (supports idempotency_key)" }
    },
    "/jobs/{id}": { "get": { "summary": "Get job metadata, execution attempts, and event timeline" } },
    "/jobs/{id}/cancel": { "post": { "summary": "Cancel a pending or retrying job" } },
    "/jobs/{id}/replay": { "post": { "summary": "Replay an eligible failed, dead_letter, or cancelled job" } },
    "/workflows": {
      "get": { "summary": "List workflows" },
      "post": { "summary": "Create and start a DAG workflow" }
    },
    "/workflows/{id}": { "get": { "summary": "Get workflow and step execution statuses" } },
    "/workflows/{id}/retry": { "post": { "summary": "Retry failed steps in a workflow" } },
    "/workers": { "get": { "summary": "List distributed workers and heartbeats" } },
    "/queues": {
      "get": { "summary": "List queues with depth and failure stats" },
      "post": { "summary": "Create or update a queue" }
    },
    "/queues/{name}/pause": { "post": { "summary": "Pause claiming on a queue" } },
    "/queues/{name}/resume": { "post": { "summary": "Resume claiming on a queue" } },
    "/schedules": {
      "get": { "summary": "List cron schedules" },
      "post": { "summary": "Create a timezone-aware cron schedule" }
    },
    "/schedules/{id}/toggle": { "post": { "summary": "Enable or disable a schedule" } },
    "/schedules/{id}": { "delete": { "summary": "Delete a schedule" } },
    "/api-keys": {
      "get": { "summary": "List API keys for current user" },
      "post": { "summary": "Create a new API key" }
    },
    "/api-keys/{id}": { "delete": { "summary": "Revoke an API key" } },
    "/audit-logs": { "get": { "summary": "List security audit logs" } }
  }
}`

func (h *Handler) OpenAPISpec(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(openAPISpec))
}
