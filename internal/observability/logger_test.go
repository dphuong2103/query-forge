package observability

import (
	"bytes"
	"strings"
	"testing"
)

func TestLoggerRedactsSensitiveFieldsAndDSN(t *testing.T) {
	var buf bytes.Buffer
	logger := NewLogger("debug", &buf)

	logger.Info("auth_attempt",
		"email", "admin@hoidungcho.com",
		"password", "super-secret-pass",
		"cookie", "qf_admin_session=abc123",
		"authorization", "Bearer xyz987",
		"api_key", "sk-live-secret",
		"session_token", "tok_12345",
		"database_url", "postgres://qf:mysecret@127.0.0.1:5432/qf",
		"err_msg", "failed to connect to postgres://qf:inlinepw@127.0.0.1:5432/qf",
	)

	out := buf.String()
	for _, leaked := range []string{"super-secret-pass", "abc123", "xyz987", "sk-live-secret", "tok_12345", "mysecret", "inlinepw"} {
		if strings.Contains(out, leaked) {
			t.Fatalf("expected %q to be redacted in log output: %s", leaked, out)
		}
	}
	if !strings.Contains(out, "admin@hoidungcho.com") {
		t.Fatalf("expected non-sensitive email to remain in log output: %s", out)
	}
	if !strings.Contains(out, RedactedValue) {
		t.Fatalf("expected %s marker in log output: %s", RedactedValue, out)
	}
}
