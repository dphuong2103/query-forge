package observability

import (
	"io"
	"log/slog"
	"os"
	"regexp"
	"strings"
)

const RedactedValue = "[REDACTED]"

var sensitiveKeyFragments = []string{
	"password",
	"secret",
	"token",
	"cookie",
	"authorization",
	"api_key",
	"apikey",
	"dsn",
	"database_url",
}

var dsnCredsPattern = regexp.MustCompile(`(?i)(postgres(?:ql)?://[^:/\s]+:)([^@\s]+)(@)`)

func NewLogger(level string, w io.Writer) *slog.Logger {
	if w == nil {
		w = os.Stdout
	}
	var lvl slog.Level
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn", "warning":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}

	handler := slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: lvl,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if isSensitiveKey(a.Key) {
				return slog.String(a.Key, RedactedValue)
			}
			if a.Value.Kind() == slog.KindString {
				sanitized := SanitizeString(a.Value.String())
				if sanitized != a.Value.String() {
					return slog.String(a.Key, sanitized)
				}
			}
			return a
		},
	})
	return slog.New(handler)
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for _, frag := range sensitiveKeyFragments {
		if strings.Contains(lower, frag) {
			return true
		}
	}
	return false
}

func SanitizeString(s string) string {
	return dsnCredsPattern.ReplaceAllString(s, "${1}"+RedactedValue+"${3}")
}
