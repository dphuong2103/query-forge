package clirunner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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

func TestBuildExecArgsInjectsModelAndPlaceholders(t *testing.T) {
	codex := BuiltinProviders()[0]
	args := buildExecArgs(codex, "hello", "/tmp/p.md", "/tmp/o.txt", "o3")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "exec -m o3") || !strings.Contains(joined, "/tmp/o.txt") {
		t.Fatalf("unexpected codex args: %v", args)
	}

	claude := BuiltinProviders()[1]
	cArgs := buildExecArgs(claude, "hello", "/tmp/p.md", "/tmp/o.txt", "claude-sonnet-4-5")
	if cArgs[0] != "--model" || cArgs[1] != "claude-sonnet-4-5" {
		t.Fatalf("unexpected claude args: %v", cArgs)
	}
}
