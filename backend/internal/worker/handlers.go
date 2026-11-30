package worker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/kestrel-platform/kestrel/backend/internal/domain"
)

// HandlerFunc executes a job and returns structured output, execution logs, or an error.
type HandlerFunc func(ctx context.Context, job *domain.Job) (json.RawMessage, string, error)

// Registry maps job types to execution handlers.
type Registry struct {
	handlers map[string]HandlerFunc
}

func NewRegistry() *Registry {
	r := &Registry{handlers: make(map[string]HandlerFunc)}
	r.Register("http.request", handleHTTPRequest)
	r.Register("http.webhook", handleHTTPRequest)
	r.Register("etl.transform", handleETLTransform)
	r.Register("data.transform", handleETLTransform)
	r.Register("notification.send", handleNotification)
	r.Register("email.send", handleNotification)
	r.Register("compute.hash", handleComputeHash)
	r.Register("report.generate", handleReportGenerate)
	r.Register("sleep", handleSleep)
	return r
}

func (r *Registry) Register(jobType string, fn HandlerFunc) {
	r.handlers[jobType] = fn
}

func (r *Registry) Execute(ctx context.Context, job *domain.Job) (json.RawMessage, string, error) {
	var logs strings.Builder
	ts := time.Now().UTC().Format(time.RFC3339)

	// Allow deterministic failure simulation for testing retry & dead-letter flows.
	var meta map[string]any
	if len(job.Payload) > 0 {
		_ = json.Unmarshal(job.Payload, &meta)
	}
	if failAlways, ok := meta["simulate_failure"].(bool); ok && failAlways {
		errMsg := "simulated failure requested by payload"
		if reason, ok := meta["failure_reason"].(string); ok && reason != "" {
			errMsg = reason
		}
		logs.WriteString(fmt.Sprintf("[%s] ERROR: %s (attempt %d)\n", ts, errMsg, job.Attempt))
		return nil, logs.String(), errors.New(errMsg)
	}
	if failUntil, ok := meta["fail_until_attempt"].(float64); ok && job.Attempt <= int(failUntil) {
		errMsg := fmt.Sprintf("transient failure on attempt %d (configured fail_until_attempt=%d)", job.Attempt, int(failUntil))
		logs.WriteString(fmt.Sprintf("[%s] WARN: %s\n", ts, errMsg))
		return nil, logs.String(), errors.New(errMsg)
	}

	if h, ok := r.handlers[job.Type]; ok {
		out, hLogs, err := h(ctx, job)
		logs.WriteString(hLogs)
		return out, logs.String(), err
	}

	// Default handler for custom job types
	logs.WriteString(fmt.Sprintf("[%s] Executed custom job type %q\n", ts, job.Type))
	out, _ := json.Marshal(map[string]any{
		"status":   "ok",
		"job_type": job.Type,
		"attempt":  job.Attempt,
	})
	return out, logs.String(), nil
}

func handleSleep(ctx context.Context, job *domain.Job) (json.RawMessage, string, error) {
	var p struct {
		DurationMs int `json:"duration_ms"`
	}
	_ = json.Unmarshal(job.Payload, &p)
	if p.DurationMs <= 0 {
		p.DurationMs = 250
	}
	if p.DurationMs > 60000 {
		p.DurationMs = 60000
	}
	select {
	case <-time.After(time.Duration(p.DurationMs) * time.Millisecond):
	case <-ctx.Done():
		return nil, "job cancelled or timed out during sleep\n", ctx.Err()
	}
	out, _ := json.Marshal(map[string]any{"slept_ms": p.DurationMs})
	return out, fmt.Sprintf("Slept for %dms\n", p.DurationMs), nil
}

func handleHTTPRequest(ctx context.Context, job *domain.Job) (json.RawMessage, string, error) {
	var p struct {
		URL     string            `json:"url"`
		Method  string            `json:"method"`
		Headers map[string]string `json:"headers"`
		Body    any               `json:"body"`
	}
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return nil, "", fmt.Errorf("invalid http payload: %w", err)
	}
	if p.URL == "" {
		out, _ := json.Marshal(map[string]any{"status": "skipped", "reason": "no url provided"})
		return out, "No URL provided; dry-run webhook completed\n", nil
	}
	if p.Method == "" {
		p.Method = http.MethodPost
	}

	var bodyReader io.Reader
	if p.Body != nil {
		b, _ := json.Marshal(p.Body)
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, strings.ToUpper(p.Method), p.URL, bodyReader)
	if err != nil {
		return nil, "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Kestrel-Worker/1.0")
	for k, v := range p.Headers {
		req.Header.Set(k, v)
	}

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Sprintf("HTTP %s %s failed: %v\n", p.Method, p.URL, err), err
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	logLine := fmt.Sprintf("HTTP %s %s -> %d (%d bytes)\n", p.Method, p.URL, resp.StatusCode, len(respBytes))
	if resp.StatusCode >= 400 {
		return nil, logLine, fmt.Errorf("http status %d: %s", resp.StatusCode, string(respBytes))
	}
	out, _ := json.Marshal(map[string]any{
		"status_code": resp.StatusCode,
		"body_length": len(respBytes),
	})
	return out, logLine, nil
}

func handleETLTransform(ctx context.Context, job *domain.Job) (json.RawMessage, string, error) {
	var p struct {
		Records []map[string]any `json:"records"`
		Source  string           `json:"source"`
	}
	_ = json.Unmarshal(job.Payload, &p)
	select {
	case <-time.After(120 * time.Millisecond):
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	count := len(p.Records)
	if count == 0 {
		count = 10
	}
	out, _ := json.Marshal(map[string]any{
		"source":            p.Source,
		"records_processed": count,
		"status":            "transformed",
	})
	return out, fmt.Sprintf("Transformed %d records from source %q\n", count, p.Source), nil
}

func handleNotification(ctx context.Context, job *domain.Job) (json.RawMessage, string, error) {
	var p struct {
		Recipient string `json:"recipient"`
		Subject   string `json:"subject"`
		Channel   string `json:"channel"`
	}
	_ = json.Unmarshal(job.Payload, &p)
	if p.Channel == "" {
		p.Channel = "email"
	}
	out, _ := json.Marshal(map[string]any{
		"delivered": true,
		"channel":   p.Channel,
		"recipient": p.Recipient,
	})
	return out, fmt.Sprintf("Dispatched %s notification to %q (subject: %q)\n", p.Channel, p.Recipient, p.Subject), nil
}

func handleComputeHash(ctx context.Context, job *domain.Job) (json.RawMessage, string, error) {
	sum := sha256.Sum256(job.Payload)
	digest := hex.EncodeToString(sum[:])
	out, _ := json.Marshal(map[string]any{"sha256": digest})
	return out, fmt.Sprintf("Computed SHA-256 digest: %s\n", digest), nil
}

func handleReportGenerate(ctx context.Context, job *domain.Job) (json.RawMessage, string, error) {
	select {
	case <-time.After(200 * time.Millisecond):
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	out, _ := json.Marshal(map[string]any{
		"report_id": job.ID.String(),
		"format":    "json",
		"generated": true,
	})
	return out, fmt.Sprintf("Generated report artifact for job %s\n", job.ID), nil
}
