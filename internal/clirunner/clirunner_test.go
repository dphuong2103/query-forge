package clirunner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/orca/query-forge/internal/db"
	"github.com/orca/query-forge/internal/handoff"
)

func TestExtractAuthURLsAndDeviceCodes(t *testing.T) {
	sample := "\x1b[32mOpen https://auth.openai.com/codex/device?foo=1.\x1b[0m\r\nEnter code: \x1b[1mABCD-5678\x1b[0m (expires 2026-1204)\n"
	cleaned := cleanTerminalOutput(sample)

	urls := extractAuthURLs(cleaned)
	if len(urls) != 1 || urls[0] != "https://auth.openai.com/codex/device?foo=1" {
		t.Fatalf("unexpected urls: %#v", urls)
	}
	codes := extractDeviceCodes(cleaned)
	if len(codes) != 1 || codes[0] != "ABCD-5678" {
		t.Fatalf("unexpected device codes: %#v", codes)
	}
}

func TestExtractOutputModes(t *testing.T) {
	tmp := t.TempDir()
	outFile := filepath.Join(tmp, "out.txt")
	if err := os.WriteFile(outFile, []byte("{\"ok\":true}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := ExtractOutput(ProviderSpec{OutputMode: "file"}, "ignored", outFile)
	if err != nil || got != `{"ok":true}` {
		t.Fatalf("file mode failed: got=%q err=%v", got, err)
	}

	claudeOut := "loading...\n{\"type\":\"result\",\"result\":\"# Draft OK\"}\n"
	got, err = ExtractOutput(ProviderSpec{OutputMode: "json_field", OutputJSONField: "result"}, claudeOut, "")
	if err != nil || got != "# Draft OK" {
		t.Fatalf("json_field mode failed: got=%q err=%v", got, err)
	}

	geminiOut := `{"response":"Gemini response body","stats":{}}`
	got, err = ExtractOutput(ProviderSpec{OutputMode: "json_field", OutputJSONField: "response"}, geminiOut, "")
	if err != nil || got != "Gemini response body" {
		t.Fatalf("gemini json_field failed: got=%q err=%v", got, err)
	}
}

func TestValidateCustomProviderRejectsShellInjection(t *testing.T) {
	bad := ProviderSpec{
		ID:          "my-cli",
		DisplayName: "Bad CLI",
		BinaryName:  "bash; rm -rf /",
		OutputMode:  "stdout",
	}
	if err := ValidateCustomProvider(bad); err == nil {
		t.Fatal("expected shell metacharacters in binary_name to fail validation")
	}

	good := ProviderSpec{
		ID:          "my-cli",
		DisplayName: "Good CLI",
		BinaryName:  "qwen",
		OutputMode:  "stdout",
	}
	if err := ValidateCustomProvider(good); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func findBuiltinByID(t *testing.T, id string) ProviderSpec {
	t.Helper()
	for _, p := range BuiltinProviders() {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("builtin provider %q not found", id)
	return ProviderSpec{}
}

func TestBuildExecArgsInjectsModelAndPlaceholders(t *testing.T) {
	codex := findBuiltinByID(t, "codex")
	args := buildExecArgs(codex, "hello", "/tmp/p.md", "/tmp/o.txt", "o3")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "exec -m o3") || !strings.Contains(joined, `web_search="live"`) || !strings.Contains(joined, "/tmp/o.txt") {
		t.Fatalf("unexpected codex args: %v", args)
	}

	claude := findBuiltinByID(t, "claude")
	cArgs := buildExecArgs(claude, "hello", "/tmp/p.md", "/tmp/o.txt", "claude-sonnet-4-5")
	if cArgs[0] != "--model" || cArgs[1] != "claude-sonnet-4-5" {
		t.Fatalf("unexpected claude args: %v", cArgs)
	}
}

func TestPrepareCLIPromptStripsLegacyHandoffBanner(t *testing.T) {
	legacy := "# QueryForge Prompt Pack — Bước 1\n\n> **Handoff Mode (Zero API Key):** Copy prompt pack này vào ứng dụng chat cá nhân...\n\n## Nhiệm vụ\nTest"
	got := prepareCLIPrompt(legacy)
	if strings.Contains(got, "Copy prompt pack") {
		t.Fatalf("expected legacy human banner to be stripped, got: %s", got)
	}
	if !strings.HasPrefix(got, "CHẾ ĐỘ THỰC THI TRỰC TIẾP:") {
		t.Fatalf("expected direct CLI directive prefix, got: %s", got)
	}
}

type stubImporter struct {
	mu        sync.Mutex
	gotJobID  uuid.UUID
	gotOutput string
}

func (s *stubImporter) ImportResult(_ context.Context, jobID uuid.UUID, pastedOutput string, _ pgtype.UUID) (handoff.ImportResult, error) {
	s.mu.Lock()
	s.gotJobID = jobID
	s.gotOutput = pastedOutput
	s.mu.Unlock()
	return handoff.ImportResult{Summary: map[string]any{"status": "ok"}}, nil
}

func TestStartRunEndToEndWithPostgres(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.OpenPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)

	var siteID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM sites LIMIT 1`).Scan(&siteID); err != nil {
		t.Skipf("no seeded site found: %v", err)
	}

	jobID := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO llm_handoff_jobs (id, site_id, step, status, item_count, prompt_pack_markdown, expected_format)
		VALUES ($1, $2, 'query_mapping', 'pending', 1, '{"hello":"from-pack"}', 'json')
	`, jobID, siteID)
	if err != nil {
		t.Fatalf("insert handoff job: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM llm_handoff_jobs WHERE id = $1`, jobID)
	})

	imp := &stubImporter{}
	svc := NewService(pool, imp, t.TempDir(), nil)

	provID := "itest-cat-" + jobID.String()[:6]
	_, err = svc.UpsertProvider(ctx, ProviderSpec{
		ID:          provID,
		DisplayName: "Integration Cat",
		BinaryName:  "cat",
		Enabled:     true,
		StdinPrompt: true,
		OutputMode:  "stdout",
	})
	if err != nil {
		t.Fatalf("upsert custom provider: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM cli_providers WHERE id = $1`, provID)
	})

	run, err := svc.StartRun(ctx, jobID, provID, "", pgtype.UUID{})
	if err != nil {
		t.Fatalf("StartRun failed: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got, err := svc.GetRun(ctx, run.ID)
		if err != nil {
			t.Fatalf("GetRun: %v", err)
		}
		if got.Status == "completed" {
			imp.mu.Lock()
			gotID, gotOut := imp.gotJobID, imp.gotOutput
			imp.mu.Unlock()
			if gotID != jobID || gotOut != `{"hello":"from-pack"}` {
				t.Fatalf("unexpected imported payload: job=%s out=%q", gotID, gotOut)
			}
			return
		}
		if got.Status == "failed" {
			t.Fatalf("run failed unexpectedly: %s", got.ErrorMessage)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("timed out waiting for CLI run to complete")
}

func TestGeminiExtractOutputAndSettings(t *testing.T) {
	var geminiSpec ProviderSpec
	for _, sp := range BuiltinProviders() {
		if sp.ID == "gemini" {
			geminiSpec = sp
			break
		}
	}
	if geminiSpec.ID != "gemini" {
		t.Fatal("gemini builtin spec missing")
	}

	// Verify model injection puts -m <model> cleanly at front
	args := buildExecArgs(geminiSpec, "hi", "/tmp/p", "/tmp/o", "gemini-2.5-pro")
	if len(args) < 4 || args[0] != "-m" || args[1] != "gemini-2.5-pro" {
		t.Fatalf("unexpected gemini args: %#v", args)
	}

	// Verify multi-line JSON with YOLO banner prefix extracts "response"
	noisyStdout := "YOLO mode is enabled. All tool calls will be automatically approved.\n{\n  \"session_id\": \"abc\",\n  \"response\": \"{\\\"ok\\\":true}\"\n}\n"
	got, err := ExtractOutput(geminiSpec, noisyStdout, "")
	if err != nil {
		t.Fatalf("ExtractOutput failed: %v", err)
	}
	if got != `{"ok":true}` {
		t.Fatalf("unexpected extracted response: %q", got)
	}

	// Verify structured Gemini CLI JSON error surfaces cleanly
	errStdout := "YOLO mode is enabled.\n{\n  \"error\": {\n    \"message\": \"API key invalid\",\n    \"code\": 41\n  }\n}\n"
	if _, err := ExtractOutput(geminiSpec, errStdout, ""); err == nil || !strings.Contains(err.Error(), "API key invalid") {
		t.Fatalf("expected structured CLI error, got: %v", err)
	}

	// Verify EnsureGeminiOAuthSettings writes oauth-personal
	tmpHome := t.TempDir()
	if err := EnsureGeminiOAuthSettings(tmpHome); err != nil {
		t.Fatalf("EnsureGeminiOAuthSettings: %v", err)
	}
	b, err := os.ReadFile(tmpHome + "/.gemini/settings.json")
	if err != nil || !strings.Contains(string(b), `"oauth-personal"`) {
		t.Fatalf("expected oauth-personal in settings.json, got err=%v content=%s", err, string(b))
	}
}

func TestExtractAuthURLsFromOSC8WrappedOutput(t *testing.T) {
	fullURL := "https://accounts.google.com/o/oauth2/auth?access_type=offline&client_id=1071006060591-test.apps.googleusercontent.com&scope=https%3A%2F%2Fwww.googleapis.com%2Fauth%2Fcloud-platform+openid&state=abc123"
	// Simulate wrapped OSC-8 hyperlink across multiple lines (as emitted by Antigravity CLI)
	raw := "Open the URL below:\r\n" +
		"\x1b]8;id=jkf266be733068b1d6;" + fullURL + "\x1b\\https://accounts.google.com/o/oauth2/auth?access_type=offline&client_id=1071006060591\x1b]8;;\x1b\\\r\n" +
		"\x1b]8;id=jkf266be733068b1d6;" + fullURL + "\x1b\\-test.apps.googleusercontent.com&scope=https%3A%2F%2Fwww.googleapis.com%2Fauth%2Fcloud-platform+openid&state=abc123\x1b]8;;\x1b\\\r\n"

	cleaned := cleanTerminalOutput(raw)
	if strings.Contains(cleaned, "8;id=") {
		t.Fatalf("expected OSC-8 markers stripped from cleaned output, got: %q", cleaned)
	}
	urls := extractAuthURLsFromRaw(raw, cleaned)
	if len(urls) != 1 || urls[0] != fullURL {
		t.Fatalf("expected single clean unwrapped URL %q, got %#v", fullURL, urls)
	}
}
