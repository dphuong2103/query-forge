package config

import (
	"strings"
	"testing"
)

func mapLookup(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestLoadFromLookupMissingRequired(t *testing.T) {
	_, err := LoadFromLookup(mapLookup(map[string]string{}))
	if err == nil {
		t.Fatal("expected error when required env vars are missing")
	}
	msg := err.Error()
	if !strings.Contains(msg, "DATABASE_URL") || !strings.Contains(msg, "SESSION_SECRET") {
		t.Fatalf("expected missing DATABASE_URL and SESSION_SECRET errors, got: %s", msg)
	}
}

func TestLoadFromLookupValidDefaults(t *testing.T) {
	cfg, err := LoadFromLookup(mapLookup(map[string]string{
		"DATABASE_URL":   "postgres://user:pass@127.0.0.1:5432/queryforge?sslmode=disable",
		"SESSION_SECRET": "0123456789abcdef0123456789abcdef",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.APIAddr != "127.0.0.1:8080" {
		t.Fatalf("expected default loopback APIAddr 127.0.0.1:8080, got %s", cfg.APIAddr)
	}
	if cfg.WorkerConcurrency != 10 {
		t.Fatalf("expected default concurrency 10, got %d", cfg.WorkerConcurrency)
	}
	if cfg.CookieSecure {
		t.Fatal("expected CookieSecure default false in dev")
	}
}
