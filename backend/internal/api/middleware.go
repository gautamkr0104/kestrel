package api

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kestrel-platform/kestrel/backend/internal/auth"
	"github.com/kestrel-platform/kestrel/backend/internal/metrics"
	"github.com/kestrel-platform/kestrel/backend/internal/repository"
	"golang.org/x/time/rate"
)

type ctxKey string

const actorCtxKey ctxKey = "actor"

type Actor struct {
	UserID uuid.UUID
	Email  string
	Role   string
	Type   string // "jwt" or "api_key"
}

func ActorFromContext(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(actorCtxKey).(Actor)
	return a, ok
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (sw *statusWriter) WriteHeader(code int) {
	sw.status = code
	sw.ResponseWriter.WriteHeader(code)
}

// RequestLoggerAndMetrics records structured JSON logs and Prometheus HTTP metrics.
func RequestLoggerAndMetrics(logger *slog.Logger, m *metrics.Registry) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(sw, r)

			routePattern := chi.RouteContext(r.Context()).RoutePattern()
			if routePattern == "" {
				routePattern = r.URL.Path
			}
			dur := time.Since(start)
			if m != nil && routePattern != "/metrics" {
				m.HTTPRequestsTotal.WithLabelValues(r.Method, routePattern, strconv.Itoa(sw.status)).Inc()
				m.HTTPRequestDuration.WithLabelValues(r.Method, routePattern).Observe(dur.Seconds())
			}
			logger.Info("http_request",
				"method", r.Method,
				"path", r.URL.Path,
				"route", routePattern,
				"status", sw.status,
				"duration_ms", dur.Milliseconds(),
				"remote_ip", clientIP(r),
			)
		})
	}
}

// RateLimiter enforces per-IP token-bucket rate limiting.
func RateLimiter(rps float64, burst int) func(http.Handler) http.Handler {
	type clientLimiter struct {
		limiter  *rate.Limiter
		lastSeen time.Time
	}
	var mu sync.Mutex
	clients := make(map[string]*clientLimiter)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := clientIP(r)
			mu.Lock()
			entry, ok := clients[ip]
			if !ok {
				entry = &clientLimiter{limiter: rate.NewLimiter(rate.Limit(rps), burst)}
				clients[ip] = entry
			}
			entry.lastSeen = time.Now()
			if len(clients) > 10000 {
				cutoff := time.Now().Add(-5 * time.Minute)
				for k, v := range clients {
					if v.lastSeen.Before(cutoff) {
						delete(clients, k)
					}
				}
			}
			mu.Unlock()

			if !entry.limiter.Allow() {
				writeError(w, http.StatusTooManyRequests, "rate_limited", "rate limit exceeded; please retry shortly")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Authenticate validates either Bearer JWT or X-API-Key headers.
func Authenticate(authSvc *auth.Service, userRepo *repository.UserRepo) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if apiKey := strings.TrimSpace(r.Header.Get("X-API-Key")); apiKey != "" {
				hash := auth.HashAPIKey(apiKey)
				_, user, err := userRepo.VerifyAPIKey(r.Context(), hash)
				if err != nil {
					writeError(w, http.StatusUnauthorized, "unauthorized", "invalid or revoked API key")
					return
				}
				ctx := context.WithValue(r.Context(), actorCtxKey, Actor{
					UserID: user.ID,
					Email:  user.Email,
					Role:   user.Role,
					Type:   "api_key",
				})
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
			if strings.HasPrefix(authHeader, "Bearer ") {
				tokenStr := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
				claims, err := authSvc.ParseToken(tokenStr)
				if err != nil {
					writeError(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")
					return
				}
				ctx := context.WithValue(r.Context(), actorCtxKey, Actor{
					UserID: claims.UserID,
					Email:  claims.Email,
					Role:   claims.Role,
					Type:   "jwt",
				})
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required (Bearer token or X-API-Key)")
		})
	}
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if len(parts) > 0 {
			return strings.TrimSpace(parts[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
