// Package config loads runtime configuration from environment variables and fails
// loudly at startup if required security settings are missing or invalid.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config holds validated application configuration.
type Config struct {
	Port            int
	Env             string
	Version         string
	JWTSecret       string
	AllowedOrigins  []string
	RateLimitRPS    float64
	RateLimitBurst  int
	LoginRatePerMin int
	SeedPassword    string
	UploadDir       string
	MaxUploadBytes  int64
	SMTPHost        string
	SMTPPort        int
	SMTPFrom        string
	AIEnabled       bool
	AIAPIKey        string
	AIModel         string
	AIDailyCapUSD   float64
	Workers         int
	QueueSize       int
}

// Load reads configuration from the environment and validates required fields.
func Load() (Config, error) {
	cfg := Config{
		Port:            8080,
		Env:             envOr("ENV", "development"),
		Version:         envOr("VERSION", "1.0.0"),
		JWTSecret:       strings.TrimSpace(os.Getenv("JWT_SECRET")),
		RateLimitRPS:    2,
		RateLimitBurst:  4,
		LoginRatePerMin: 5,
		SeedPassword:    os.Getenv("SEED_USER_PASSWORD"),
		UploadDir:       envOr("UPLOAD_DIR", "./uploads"),
		MaxUploadBytes:  5 << 20,
		SMTPHost:        strings.TrimSpace(os.Getenv("SMTP_HOST")),
		SMTPPort:        1025,
		SMTPFrom:        envOr("SMTP_FROM", "no-reply@addiseats.local"),
		AIModel:         envOr("AI_MODEL", "gpt-4o-mini"),
		AIDailyCapUSD:   5,
		Workers:         8,
		QueueSize:       100,
	}

	var errs []string

	if len(cfg.JWTSecret) < 16 {
		errs = append(errs, "JWT_SECRET is required and must be at least 16 characters")
	}

	rawOrigins := strings.TrimSpace(os.Getenv("ALLOWED_ORIGINS"))
	if rawOrigins == "" {
		errs = append(errs, "ALLOWED_ORIGINS is required (comma-separated exact origins)")
	} else {
		for _, o := range strings.Split(rawOrigins, ",") {
			o = strings.TrimSpace(o)
			if o == "" {
				continue
			}
			if o == "*" {
				errs = append(errs, "ALLOWED_ORIGINS must not contain wildcard '*'")
				break
			}
			cfg.AllowedOrigins = append(cfg.AllowedOrigins, o)
		}
		if len(cfg.AllowedOrigins) == 0 {
			errs = append(errs, "ALLOWED_ORIGINS must contain at least one valid origin")
		}
	}

	switch cfg.Env {
	case "development", "staging", "production":
	default:
		errs = append(errs, fmt.Sprintf("ENV must be development, staging, or production (got %q)", cfg.Env))
	}

	parseIntEnv("PORT", &cfg.Port, 1, 65535, &errs)
	parseIntEnv("RATE_LIMIT_BURST", &cfg.RateLimitBurst, 1, 10000, &errs)
	parseIntEnv("LOGIN_RATE_PER_MIN", &cfg.LoginRatePerMin, 1, 1000, &errs)
	parseIntEnv("SMTP_PORT", &cfg.SMTPPort, 1, 65535, &errs)
	parseIntEnv("WORKERS", &cfg.Workers, 1, 256, &errs)
	parseIntEnv("QUEUE_SIZE", &cfg.QueueSize, 1, 100000, &errs)

	if v := strings.TrimSpace(os.Getenv("RATE_LIMIT_RPS")); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f <= 0 {
			errs = append(errs, "RATE_LIMIT_RPS must be a positive number")
		} else {
			cfg.RateLimitRPS = f
		}
	}

	if v := strings.TrimSpace(os.Getenv("MAX_UPLOAD_BYTES")); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			errs = append(errs, "MAX_UPLOAD_BYTES must be a positive integer")
		} else {
			cfg.MaxUploadBytes = n
		}
	}

	if v := strings.TrimSpace(os.Getenv("AI_ENABLED")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, "AI_ENABLED must be true or false")
		} else {
			cfg.AIEnabled = b
		}
	}
	cfg.AIAPIKey = strings.TrimSpace(os.Getenv("AI_API_KEY"))
	if cfg.AIEnabled && cfg.AIAPIKey == "" {
		errs = append(errs, "AI_API_KEY is required when AI_ENABLED=true")
	}

	if v := strings.TrimSpace(os.Getenv("AI_DAILY_CAP_USD")); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f <= 0 {
			errs = append(errs, "AI_DAILY_CAP_USD must be a positive number")
		} else {
			cfg.AIDailyCapUSD = f
		}
	}

	if len(errs) > 0 {
		return Config{}, errors.New(strings.Join(errs, "; "))
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseIntEnv(key string, dst *int, minVal, maxVal int, errs *[]string) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < minVal || n > maxVal {
		*errs = append(*errs, fmt.Sprintf("%s must be an integer between %d and %d", key, minVal, maxVal))
		return
	}
	*dst = n
}
