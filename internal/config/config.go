package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv            string
	LogLevel          string
	APIAddr           string
	DatabaseURL       string
	SessionSecret     string
	SessionCookieName string
	CookieSecure      bool
	SessionTTL        time.Duration
	WorkerConcurrency int
	ShutdownTimeout   time.Duration

	BootstrapAdminEmail    string
	BootstrapAdminPassword string
	BootstrapAdminName     string
}

func Load() (Config, error) {
	return LoadFromLookup(os.LookupEnv)
}

func LoadFromLookup(lookup func(string) (string, bool)) (Config, error) {
	get := func(key, def string) string {
		if v, ok := lookup(key); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		return def
	}

	var errs []error

	dbURL := get("DATABASE_URL", "")
	if dbURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}

	sessionSecret := get("SESSION_SECRET", "")
	if len(sessionSecret) < 32 {
		errs = append(errs, errors.New("SESSION_SECRET is required and must be at least 32 characters"))
	}

	cookieSecure := false
	if raw := get("COOKIE_SECURE", "false"); raw != "" {
		b, err := strconv.ParseBool(raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("COOKIE_SECURE must be boolean: %w", err))
		} else {
			cookieSecure = b
		}
	}

	ttlHours := 24
	if raw := get("SESSION_TTL_HOURS", "24"); raw != "" {
		h, err := strconv.Atoi(raw)
		if err != nil || h <= 0 {
			errs = append(errs, errors.New("SESSION_TTL_HOURS must be a positive integer"))
		} else {
			ttlHours = h
		}
	}

	concurrency := 10
	if raw := get("WORKER_CONCURRENCY", "10"); raw != "" {
		c, err := strconv.Atoi(raw)
		if err != nil || c <= 0 {
			errs = append(errs, errors.New("WORKER_CONCURRENCY must be a positive integer"))
		} else {
			concurrency = c
		}
	}

	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}

	return Config{
		AppEnv:                 get("APP_ENV", "development"),
		LogLevel:               get("LOG_LEVEL", "info"),
		APIAddr:                get("API_ADDR", "127.0.0.1:8080"),
		DatabaseURL:            dbURL,
		SessionSecret:          sessionSecret,
		SessionCookieName:      get("SESSION_COOKIE_NAME", "qf_admin_session"),
		CookieSecure:           cookieSecure,
		SessionTTL:             time.Duration(ttlHours) * time.Hour,
		WorkerConcurrency:      concurrency,
		ShutdownTimeout:        15 * time.Second,
		BootstrapAdminEmail:    strings.ToLower(get("BOOTSTRAP_ADMIN_EMAIL", "")),
		BootstrapAdminPassword: get("BOOTSTRAP_ADMIN_PASSWORD", ""),
		BootstrapAdminName:     get("BOOTSTRAP_ADMIN_NAME", "Ban biên tập Hỏi Đúng Chỗ"),
	}, nil
}
