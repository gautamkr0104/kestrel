package api

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/kestrel-platform/kestrel/backend/internal/auth"
	"github.com/kestrel-platform/kestrel/backend/internal/config"
)

func TestRouterAuthAndOpenAPI(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := &config.Config{
		CORSAllowedOrigins: []string{"http://localhost:3000"},
		RateLimitRPS:       100,
		RateLimitBurst:     200,
	}
	authSvc := auth.NewService("test-secret-32-bytes-minimum-key!", time.Hour, 4)
	h := &Handler{authSvc: authSvc}
	wsHub := NewWSHub(nil, logger)
	router := NewRouter(cfg, h, wsHub, nil, logger)

	// OpenAPI spec should be publicly accessible
	req := httptest.NewRequest(http.MethodGet, "/api/v1/openapi.json", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on openapi.json, got %d", rec.Code)
	}

	// Protected endpoint without auth should return 401
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/jobs", nil)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on /api/v1/jobs without auth, got %d", rec2.Code)
	}
}
