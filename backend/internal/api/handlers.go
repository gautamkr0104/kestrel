package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kestrel-platform/kestrel/backend/internal/auth"
	"github.com/kestrel-platform/kestrel/backend/internal/domain"
	"github.com/kestrel-platform/kestrel/backend/internal/metrics"
	"github.com/kestrel-platform/kestrel/backend/internal/queue"
	"github.com/kestrel-platform/kestrel/backend/internal/repository"
	"github.com/kestrel-platform/kestrel/backend/internal/scheduler"
	"github.com/kestrel-platform/kestrel/backend/internal/workflow"
)

type Handler struct {
	db       *repository.DB
	bus      *queue.RedisBus
	authSvc  *auth.Service
	userRepo *repository.UserRepo
	jobRepo  *repository.JobRepo
	wfRepo   *repository.WorkflowRepo
	wfEngine *workflow.Engine
	wkrRepo  *repository.WorkerRepo
	qRepo    *repository.QueueRepo
	schRepo  *repository.ScheduleRepo
	metrics  *metrics.Registry
}

func NewHandler(
	db *repository.DB,
	bus *queue.RedisBus,
	authSvc *auth.Service,
	userRepo *repository.UserRepo,
	jobRepo *repository.JobRepo,
	wfRepo *repository.WorkflowRepo,
	wfEngine *workflow.Engine,
	wkrRepo *repository.WorkerRepo,
	qRepo *repository.QueueRepo,
	schRepo *repository.ScheduleRepo,
	m *metrics.Registry,
) *Handler {
	return &Handler{
		db:       db,
		bus:      bus,
		authSvc:  authSvc,
		userRepo: userRepo,
		jobRepo:  jobRepo,
		wfRepo:   wfRepo,
		wfEngine: wfEngine,
		wkrRepo:  wkrRepo,
		qRepo:    qRepo,
		schRepo:  schRepo,
		metrics:  m,
	}
}

func (h *Handler) Healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"service":   "kestrel-api",
		"timestamp": time.Now().UTC(),
	})
}

func (h *Handler) Readyz(w http.ResponseWriter, r *http.Request) {
	pgOK := h.db.Ping(r.Context()) == nil
	redisOK := h.bus.Ping(r.Context()) == nil
	status := http.StatusOK
	overall := "ready"
	if !pgOK || !redisOK {
		status = http.StatusServiceUnavailable
		overall = "degraded"
	}
	writeJSON(w, status, map[string]any{
		"status":   overall,
		"postgres": pgOK,
		"redis":    redisOK,
	})
}

// Auth

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Name = strings.TrimSpace(req.Name)
	if !strings.Contains(req.Email, "@") || len(req.Name) < 2 || len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "validation_error", "valid email, name (>=2 chars), and password (>=8 chars) are required")
		return
	}

	hash, err := h.authSvc.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to hash password")
		return
	}

	role := "developer"
	if count, err := h.userRepo.Count(r.Context()); err == nil && count == 0 {
		role = "admin"
	}

	user, err := h.userRepo.Create(r.Context(), req.Email, req.Name, hash, role)
	if err != nil {
		mapDomainError(w, err)
		return
	}

	token, exp, err := h.authSvc.GenerateToken(user.ID, user.Email, user.Role)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to issue token")
		return
	}

	_ = h.userRepo.RecordAuditLog(r.Context(), &user.ID, "user", "user.registered", "user", user.ID.String(), clientIP(r), map[string]any{"email": user.Email})
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":      token,
		"expires_at": exp,
		"user":       user,
	})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	user, err := h.userRepo.GetByEmail(r.Context(), email)
	if err != nil || !user.IsActive || !h.authSvc.CheckPassword(req.Password, user.PasswordHash) {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
		return
	}

	token, exp, err := h.authSvc.GenerateToken(user.ID, user.Email, user.Role)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to issue token")
		return
	}
	_ = h.userRepo.RecordAuditLog(r.Context(), &user.ID, "user", "user.login", "user", user.ID.String(), clientIP(r), nil)
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      token,
		"expires_at": exp,
		"user":       user,
	})
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFromContext(r.Context())
	user, err := h.userRepo.GetByID(r.Context(), actor.UserID)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

// API Keys

func (h *Handler) ListAPIKeys(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFromContext(r.Context())
	keys, err := h.userRepo.ListAPIKeysByUser(r.Context(), actor.UserID)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	if keys == nil {
		keys = []domain.APIKey{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": keys})
}

func (h *Handler) CreateAPIKey(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFromContext(r.Context())
	var req struct {
		Name          string   `json:"name"`
		Scopes        []string `json:"scopes"`
		ExpiresInDays *int     `json:"expires_in_days"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "validation_error", "name is required")
		return
	}
	if len(req.Scopes) == 0 {
		req.Scopes = []string{"jobs:read", "jobs:write", "workflows:read", "workflows:write"}
	}
	var expiresAt *time.Time
	if req.ExpiresInDays != nil && *req.ExpiresInDays > 0 {
		t := time.Now().UTC().Add(time.Duration(*req.ExpiresInDays) * 24 * time.Hour)
		expiresAt = &t
	}

	rawKey, prefix, hash, err := auth.GenerateAPIKey()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to generate api key")
		return
	}
	saved, err := h.userRepo.CreateAPIKey(r.Context(), actor.UserID, req.Name, prefix, hash, req.Scopes, expiresAt)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	_ = h.userRepo.RecordAuditLog(r.Context(), &actor.UserID, actor.Type, "api_key.created", "api_key", saved.ID.String(), clientIP(r), map[string]any{"name": saved.Name})
	writeJSON(w, http.StatusCreated, map[string]any{
		"api_key": saved,
		"raw_key": rawKey,
	})
}

func (h *Handler) RevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid api key id")
		return
	}
	if err := h.userRepo.RevokeAPIKey(r.Context(), actor.UserID, id); err != nil {
		mapDomainError(w, err)
		return
	}
	_ = h.userRepo.RecordAuditLog(r.Context(), &actor.UserID, actor.Type, "api_key.revoked", "api_key", id.String(), clientIP(r), nil)
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}

// Overview

func (h *Handler) Overview(w http.ResponseWriter, r *http.Request) {
	stats, err := h.jobRepo.GetOverviewStats(r.Context())
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// Jobs

func (h *Handler) SubmitJob(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFromContext(r.Context())
	var req struct {
		Type           string          `json:"type"`
		QueueName      string          `json:"queue_name"`
		Payload        json.RawMessage `json:"payload"`
		Priority       *int            `json:"priority"`
		IdempotencyKey *string         `json:"idempotency_key"`
		MaxRetries     *int            `json:"max_retries"`
		TimeoutSec     *int            `json:"timeout_sec"`
		ScheduledAt    *time.Time      `json:"scheduled_at"`
		Metadata       json.RawMessage `json:"metadata"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}
	req.Type = strings.TrimSpace(req.Type)
	if req.Type == "" {
		writeError(w, http.StatusBadRequest, "validation_error", "type is required")
		return
	}
	if req.QueueName == "" {
		req.QueueName = "default"
	}
	priority := 5
	if req.Priority != nil {
		priority = *req.Priority
	}
	if priority < 0 || priority > 100 {
		writeError(w, http.StatusBadRequest, "validation_error", "priority must be between 0 and 100")
		return
	}
	maxRetries := 3
	if req.MaxRetries != nil {
		maxRetries = *req.MaxRetries
	}
	if maxRetries < 0 || maxRetries > 25 {
		writeError(w, http.StatusBadRequest, "validation_error", "max_retries must be between 0 and 25")
		return
	}
	timeoutSec := 300
	if req.TimeoutSec != nil && *req.TimeoutSec > 0 {
		timeoutSec = *req.TimeoutSec
	}
	scheduledAt := time.Now().UTC()
	if req.ScheduledAt != nil {
		scheduledAt = req.ScheduledAt.UTC()
	}

	job := &domain.Job{
		Type:           req.Type,
		QueueName:      req.QueueName,
		Payload:        req.Payload,
		Priority:       priority,
		IdempotencyKey: req.IdempotencyKey,
		CreatedBy:      &actor.UserID,
		MaxRetries:     maxRetries,
		TimeoutSec:     timeoutSec,
		ScheduledAt:    scheduledAt,
		Metadata:       req.Metadata,
	}

	saved, created, err := h.jobRepo.Create(r.Context(), job)
	if err != nil {
		mapDomainError(w, err)
		return
	}

	if created {
		if h.metrics != nil {
			h.metrics.JobsSubmittedTotal.WithLabelValues(saved.QueueName, saved.Type).Inc()
		}
		if !saved.ScheduledAt.After(time.Now().UTC().Add(1 * time.Second)) {
			h.bus.NotifyQueue(r.Context(), saved.QueueName)
		}
		h.bus.PublishEvent(r.Context(), queue.Event{
			Type:     "job.created",
			Resource: "job",
			ID:       saved.ID.String(),
			Status:   string(saved.Status),
			Queue:    saved.QueueName,
			Message:  "Job submitted",
		})
		writeJSON(w, http.StatusCreated, map[string]any{"job": saved, "deduplicated": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"job": saved, "deduplicated": true})
}

func (h *Handler) ListJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))

	var wfID *uuid.UUID
	if rawWF := q.Get("workflow_id"); rawWF != "" {
		parsed, err := uuid.Parse(rawWF)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_id", "invalid workflow_id")
			return
		}
		wfID = &parsed
	}

	filter := repository.JobFilter{
		Status:     q.Get("status"),
		QueueName:  q.Get("queue"),
		Search:     q.Get("search"),
		WorkflowID: wfID,
		SortBy:     q.Get("sort_by"),
		SortOrder:  q.Get("sort_order"),
		Limit:      limit,
		Offset:     offset,
	}
	if filter.Limit <= 0 || filter.Limit > 200 {
		filter.Limit = 25
	}

	items, total, err := h.jobRepo.List(r.Context(), filter)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, PaginatedResponse[domain.Job]{
		Items:  items,
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
	})
}

func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid job id")
		return
	}
	job, err := h.jobRepo.GetByID(r.Context(), id)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	attempts, err := h.jobRepo.ListAttempts(r.Context(), id)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	events, err := h.jobRepo.ListEvents(r.Context(), id)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"job":      job,
		"attempts": attempts,
		"events":   events,
	})
}

func (h *Handler) CancelJob(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid job id")
		return
	}
	job, err := h.jobRepo.Cancel(r.Context(), id)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	_ = h.userRepo.RecordAuditLog(r.Context(), &actor.UserID, actor.Type, "job.cancelled", "job", id.String(), clientIP(r), nil)
	h.bus.PublishEvent(r.Context(), queue.Event{
		Type:     "job.cancelled",
		Resource: "job",
		ID:       job.ID.String(),
		Status:   string(job.Status),
		Queue:    job.QueueName,
	})
	writeJSON(w, http.StatusOK, job)
}

func (h *Handler) ReplayJob(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid job id")
		return
	}
	job, err := h.jobRepo.Replay(r.Context(), id)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	_ = h.userRepo.RecordAuditLog(r.Context(), &actor.UserID, actor.Type, "job.replayed", "job", id.String(), clientIP(r), nil)
	h.bus.NotifyQueue(r.Context(), job.QueueName)
	h.bus.PublishEvent(r.Context(), queue.Event{
		Type:     "job.replayed",
		Resource: "job",
		ID:       job.ID.String(),
		Status:   string(job.Status),
		Queue:    job.QueueName,
	})
	writeJSON(w, http.StatusOK, job)
}

// Workflows

func (h *Handler) CreateWorkflow(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFromContext(r.Context())
	var req struct {
		Name        string                `json:"name"`
		Description string                `json:"description"`
		Context     json.RawMessage       `json:"context"`
		Steps       []domain.WorkflowStep `json:"steps"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "validation_error", "workflow name is required")
		return
	}
	if err := workflow.ValidateDAG(req.Steps); err != nil {
		mapDomainError(w, err)
		return
	}

	defRaw, _ := json.Marshal(req.Steps)
	wf := &domain.Workflow{
		Name:        req.Name,
		Description: req.Description,
		Definition:  defRaw,
		Context:     req.Context,
		CreatedBy:   &actor.UserID,
	}
	saved, err := h.wfRepo.CreateWithSteps(r.Context(), wf, req.Steps)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	if err := h.wfEngine.StartOrAdvance(r.Context(), saved.ID); err != nil {
		mapDomainError(w, err)
		return
	}
	updated, err := h.wfRepo.GetByID(r.Context(), saved.ID)
	if err != nil {
		updated = saved
	}
	_ = h.userRepo.RecordAuditLog(r.Context(), &actor.UserID, actor.Type, "workflow.created", "workflow", saved.ID.String(), clientIP(r), map[string]any{"name": saved.Name})
	writeJSON(w, http.StatusCreated, updated)
}

func (h *Handler) ListWorkflows(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	items, total, err := h.wfRepo.List(r.Context(), limit, offset)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, PaginatedResponse[domain.Workflow]{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	})
}

func (h *Handler) GetWorkflow(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid workflow id")
		return
	}
	wf, err := h.wfRepo.GetByID(r.Context(), id)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

func (h *Handler) RetryWorkflow(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid workflow id")
		return
	}
	if err := h.wfRepo.ResetFailedSteps(r.Context(), id); err != nil {
		mapDomainError(w, err)
		return
	}
	if err := h.wfEngine.StartOrAdvance(r.Context(), id); err != nil {
		mapDomainError(w, err)
		return
	}
	wf, err := h.wfRepo.GetByID(r.Context(), id)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	_ = h.userRepo.RecordAuditLog(r.Context(), &actor.UserID, actor.Type, "workflow.retried", "workflow", id.String(), clientIP(r), nil)
	writeJSON(w, http.StatusOK, wf)
}

// Workers

func (h *Handler) ListWorkers(w http.ResponseWriter, r *http.Request) {
	workers, err := h.wkrRepo.List(r.Context())
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": workers})
}

// Queues

func (h *Handler) ListQueues(w http.ResponseWriter, r *http.Request) {
	queues, err := h.qRepo.ListWithStats(r.Context())
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": queues})
}

func (h *Handler) UpsertQueue(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name           string `json:"name"`
		Description    string `json:"description"`
		PriorityWeight int    `json:"priority_weight"`
		MaxConcurrency int    `json:"max_concurrency"`
		Paused         bool   `json:"paused"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "validation_error", "queue name is required")
		return
	}
	if req.PriorityWeight <= 0 {
		req.PriorityWeight = 10
	}
	if req.MaxConcurrency <= 0 {
		req.MaxConcurrency = 50
	}
	saved, err := h.qRepo.Upsert(r.Context(), &domain.Queue{
		Name:           req.Name,
		Description:    req.Description,
		PriorityWeight: req.PriorityWeight,
		MaxConcurrency: req.MaxConcurrency,
		Paused:         req.Paused,
	})
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (h *Handler) PauseQueue(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if err := h.qRepo.SetPaused(r.Context(), name, true); err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "paused": true})
}

func (h *Handler) ResumeQueue(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if err := h.qRepo.SetPaused(r.Context(), name, false); err != nil {
		mapDomainError(w, err)
		return
	}
	h.bus.NotifyQueue(r.Context(), name)
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "paused": false})
}

// Schedules

func (h *Handler) ListSchedules(w http.ResponseWriter, r *http.Request) {
	items, err := h.schRepo.List(r.Context())
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) CreateSchedule(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFromContext(r.Context())
	var req struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		CronExpr    string          `json:"cron_expr"`
		Timezone    string          `json:"timezone"`
		JobType     string          `json:"job_type"`
		QueueName   string          `json:"queue_name"`
		Payload     json.RawMessage `json:"payload"`
		Priority    int             `json:"priority"`
		MaxRetries  int             `json:"max_retries"`
		TimeoutSec  int             `json:"timeout_sec"`
		Enabled     *bool           `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.JobType = strings.TrimSpace(req.JobType)
	if req.Name == "" || req.CronExpr == "" || req.JobType == "" {
		writeError(w, http.StatusBadRequest, "validation_error", "name, cron_expr, and job_type are required")
		return
	}
	if req.Timezone == "" {
		req.Timezone = "UTC"
	}
	if req.QueueName == "" {
		req.QueueName = "default"
	}
	if req.TimeoutSec <= 0 {
		req.TimeoutSec = 300
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	nextRun, err := scheduler.NextRunTime(req.CronExpr, req.Timezone, time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	saved, err := h.schRepo.Create(r.Context(), &domain.Schedule{
		Name:        req.Name,
		Description: req.Description,
		CronExpr:    req.CronExpr,
		Timezone:    req.Timezone,
		JobType:     req.JobType,
		QueueName:   req.QueueName,
		Payload:     req.Payload,
		Priority:    req.Priority,
		MaxRetries:  req.MaxRetries,
		TimeoutSec:  req.TimeoutSec,
		Enabled:     enabled,
		NextRunAt:   nextRun,
		CreatedBy:   &actor.UserID,
	})
	if err != nil {
		mapDomainError(w, err)
		return
	}
	_ = h.userRepo.RecordAuditLog(r.Context(), &actor.UserID, actor.Type, "schedule.created", "schedule", saved.ID.String(), clientIP(r), map[string]any{"cron": saved.CronExpr})
	writeJSON(w, http.StatusCreated, saved)
}

func (h *Handler) ToggleSchedule(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid schedule id")
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}
	if err := h.schRepo.SetEnabled(r.Context(), id, req.Enabled); err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "enabled": req.Enabled})
}

func (h *Handler) DeleteSchedule(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid schedule id")
		return
	}
	if err := h.schRepo.Delete(r.Context(), id); err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

// Audit logs

func (h *Handler) ListAuditLogs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	items, err := h.userRepo.ListAuditLogs(r.Context(), limit, offset)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	if items == nil {
		items = []domain.AuditLog{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
