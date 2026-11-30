package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime configuration for Kestrel services.
type Config struct {
	Env      string
	LogLevel string

	APIHost            string
	APIPort            int
	CORSAllowedOrigins []string
	RateLimitRPS       float64
	RateLimitBurst     int

	JWTSecret      string
	JWTExpiry      time.Duration
	BcryptCost     int
	DatabaseURL    string
	RedisAddr      string
	RedisPassword  string
	RedisDB        int

	WorkerIDPrefix         string
	WorkerConcurrency      int
	WorkerHeartbeatPeriod  time.Duration
	WorkerLeaseDuration    time.Duration
	WorkerRecoveryInterval time.Duration
	WorkerShutdownTimeout  time.Duration

	SchedulerPollInterval time.Duration
	SchedulerLockTTL      time.Duration
}

// Load reads configuration from environment variables with sensible development defaults.
func Load() (*Config, error) {
	dbURL := getEnv("DATABASE_URL", "")
	if dbURL == "" {
		pgHost := getEnv("POSTGRES_HOST", "localhost")
		pgPort := getEnv("POSTGRES_PORT", "5432")
		pgUser := getEnv("POSTGRES_USER", "kestrel")
		pgPass := getEnv("POSTGRES_PASSWORD", "kestrel_dev_password")
		pgDB := getEnv("POSTGRES_DB", "kestrel")
		pgSSL := getEnv("POSTGRES_SSLMODE", "disable")
		dbURL = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s", pgUser, pgPass, pgHost, pgPort, pgDB, pgSSL)
	}

	redisAddr := getEnv("REDIS_ADDR", "")
	if redisAddr == "" {
		redisAddr = fmt.Sprintf("%s:%s", getEnv("REDIS_HOST", "localhost"), getEnv("REDIS_PORT", "6379"))
	}

	jwtSecret := getEnv("JWT_SECRET", "dev-only-change-me-32-bytes-minimum-secret")
	env := getEnv("KESTREL_ENV", "development")
	if env == "production" && (len(jwtSecret) < 32 || strings.Contains(jwtSecret, "dev-only")) {
		return nil, fmt.Errorf("JWT_SECRET must be at least 32 characters and non-default in production")
	}

	return &Config{
		Env:      env,
		LogLevel: getEnv("KESTREL_LOG_LEVEL", "info"),

		APIHost:            getEnv("API_HOST", "0.0.0.0"),
		APIPort:            getEnvInt("API_PORT", 8080),
		CORSAllowedOrigins: splitCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:3000,http://127.0.0.1:3000")),
		RateLimitRPS:       getEnvFloat("RATE_LIMIT_RPS", 100),
		RateLimitBurst:     getEnvInt("RATE_LIMIT_BURST", 200),

		JWTSecret:     jwtSecret,
		JWTExpiry:     time.Duration(getEnvInt("JWT_EXPIRY_HOURS", 24)) * time.Hour,
		BcryptCost:    getEnvInt("BCRYPT_COST", 12),
		DatabaseURL:   dbURL,
		RedisAddr:     redisAddr,
		RedisPassword: getEnv("REDIS_PASSWORD", ""),
		RedisDB:       getEnvInt("REDIS_DB", 0),

		WorkerIDPrefix:         getEnv("WORKER_ID_PREFIX", "kestrel-worker"),
		WorkerConcurrency:      getEnvInt("WORKER_CONCURRENCY", 8),
		WorkerHeartbeatPeriod:  time.Duration(getEnvInt("WORKER_HEARTBEAT_INTERVAL_SEC", 5)) * time.Second,
		WorkerLeaseDuration:    time.Duration(getEnvInt("WORKER_LEASE_DURATION_SEC", 30)) * time.Second,
		WorkerRecoveryInterval: time.Duration(getEnvInt("WORKER_RECOVERY_INTERVAL_SEC", 10)) * time.Second,
		WorkerShutdownTimeout:  time.Duration(getEnvInt("WORKER_SHUTDOWN_TIMEOUT_SEC", 15)) * time.Second,

		SchedulerPollInterval: time.Duration(getEnvInt("SCHEDULER_POLL_INTERVAL_SEC", 2)) * time.Second,
		SchedulerLockTTL:      time.Duration(getEnvInt("SCHEDULER_LOCK_TTL_SEC", 10)) * time.Second,
	}, nil
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func getEnvFloat(key string, fallback float64) float64 {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.ParseFloat(v, 64); err == nil {
			return parsed
		}
	}
	return fallback
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
