package clirunner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// ProviderSpec defines how QueryForge authenticates and invokes a CLI-based LLM.
// No shell interpolation is ever used: BinaryName and ExecArgs/LoginArgs are passed
// directly to exec.CommandContext.
type ProviderSpec struct {
	ID              string            `json:"id"`
	DisplayName     string            `json:"display_name"`
	Transport       string            `json:"transport,omitempty"` // cli (default) | http_api
	APIBaseURL      string            `json:"api_base_url,omitempty"`
	BinaryName      string            `json:"binary_name"`
	InstallHint     string            `json:"install_hint"`
	IsBuiltin       bool              `json:"is_builtin"`
	Enabled         bool              `json:"enabled"`
	DefaultModel    string            `json:"default_model"`
	ModelFlag       string            `json:"model_flag"`
	ExecArgs        []string          `json:"exec_args"`
	LoginArgs       []string          `json:"login_args"`
	StdinPrompt     bool              `json:"stdin_prompt"`
	OutputMode      string            `json:"output_mode"`       // stdout | file | json_field
	OutputJSONField string            `json:"output_json_field"` // e.g. "result" or "response"
	AuthFileRelPath string            `json:"auth_file_rel_path"`
	TokenEnvKeys    []string          `json:"token_env_keys"`
	AuthHint        string            `json:"auth_hint"`
	Notes           string            `json:"notes"`
	SavedEnvKeys    []string          `json:"saved_env_keys,omitempty"`
	SavedEnv        map[string]string `json:"-"`
}

func (p ProviderSpec) IsHTTPAPI() bool {
	return strings.EqualFold(strings.TrimSpace(p.Transport), "http_api")
}

// ProviderStatusView is returned to the Admin UI (never exposes secret values).
type ProviderStatusView struct {
	ProviderSpec
	Installed       bool     `json:"installed"`
	BinaryPath      string   `json:"binary_path,omitempty"`
	Version         string   `json:"version,omitempty"`
	Authenticated   bool     `json:"authenticated"`
	AuthSource      string   `json:"auth_source,omitempty"` // oauth_file | saved_env | host_env | none
	SupportsPTYAuth bool     `json:"supports_pty_auth"`
	AvailableModels []string `json:"available_models,omitempty"`
}

var (
	validProviderIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,31}$`)
	unsafeBinaryRe    = regexp.MustCompile(`[\s;&|$` + "`" + `<>(){}\\]`)
	validEnvKeyRe     = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)
)

// BuiltinProviders returns the built-in adapter catalog (Codex, Claude, Gemini,
// OpenCode, GitHub Copilot, Aider). Admins can also register custom CLIs.
func BuiltinProviders() []ProviderSpec {
	return []ProviderSpec{
		{
			ID:           "openrouter",
			DisplayName:  "OpenRouter API (Đa model · Chạy song song)",
			Transport:    "http_api",
			APIBaseURL:   "https://openrouter.ai/api/v1",
			BinaryName:   "openrouter-api",
			IsBuiltin:    true,
			Enabled:      true,
			DefaultModel: "openai/gpt-5",
			OutputMode:   "stdout",
			TokenEnvKeys: []string{"OPENROUTER_API_KEY"},
			AuthHint:     "Lấy key tại openrouter.ai/keys (bắt đầu bằng sk-or-v1-...), nhấn «Nhập API Key & Model» rồi dán vào biến OPENROUTER_API_KEY. Hỗ trợ chạy nhiều chủ đề song song, tự bật :online tìm web ở bước Nghiên cứu và tự ghi chi phí thực tế.",
			Notes:        "1 API Key dùng được GPT-5, GPT-5 Mini, GPT-4.1, Claude, Gemini, DeepSeek, Perplexity.",
		},
		{
			ID:           "openai_api",
			DisplayName:  "OpenAI API trực tiếp (ChatGPT · Chạy song song)",
			Transport:    "http_api",
			APIBaseURL:   "https://api.openai.com/v1",
			BinaryName:   "openai-api",
			IsBuiltin:    true,
			Enabled:      true,
			DefaultModel: "gpt-5",
			OutputMode:   "stdout",
			TokenEnvKeys: []string{"OPENAI_API_KEY"},
			AuthHint:     "Lấy key tại platform.openai.com/api-keys (bắt đầu bằng sk-...), dán vào biến OPENAI_API_KEY. Tự bật web_search_preview ở bước Nghiên cứu và hỗ trợ chạy song song nhiều bài.",
			Notes:        "Gọi thẳng API chính hãng OpenAI (không qua trung gian).",
		},
		{
			ID:           "gemini_api",
			DisplayName:  "Google AI Studio API (Gemini · Có Free Tier)",
			Transport:    "http_api",
			APIBaseURL:   "https://generativelanguage.googleapis.com/v1beta",
			BinaryName:   "gemini-api",
			IsBuiltin:    true,
			Enabled:      true,
			DefaultModel: "gemini-2.5-flash",
			OutputMode:   "stdout",
			TokenEnvKeys: []string{"GEMINI_API_KEY"},
			AuthHint:     "Lấy key miễn phí tại aistudio.google.com/apikey (bắt đầu bằng AIza...), dán vào biến GEMINI_API_KEY. Tích hợp sẵn Google Search Grounding cực mạnh cho bước Nghiên cứu.",
			Notes:        "Có gói Free Tier cho dòng Flash; hỗ trợ Google Search Grounding và chạy song song.",
		},
		{
			ID:           "deepseek_api",
			DisplayName:  "DeepSeek API trực tiếp (Siêu tiết kiệm)",
			Transport:    "http_api",
			APIBaseURL:   "https://api.deepseek.com/v1",
			BinaryName:   "deepseek-api",
			IsBuiltin:    true,
			Enabled:      true,
			DefaultModel: "deepseek-chat",
			OutputMode:   "stdout",
			TokenEnvKeys: []string{"DEEPSEEK_API_KEY"},
			AuthHint:     "Lấy key tại platform.deepseek.com/api_keys, dán vào biến DEEPSEEK_API_KEY. Chi phí cực thấp (~300–2.000đ/bài); lưu ý DeepSeek chưa có web search tích hợp sẵn.",
			Notes:        "Phù hợp viết bản nháp, sửa bài hoặc QA siêu tiết kiệm.",
		},
		{
			ID:              "codex",
			DisplayName:     "OpenAI Codex CLI",
			BinaryName:      "codex",
			InstallHint:     "npm install -g @openai/codex",
			IsBuiltin:       true,
			Enabled:         true,
			DefaultModel:    "",
			ModelFlag:       "-m",
			ExecArgs:        []string{"exec", "-c", `web_search="live"`, "--sandbox", "read-only", "--skip-git-repo-check", "--output-last-message", "{output_file}", "-"},
			LoginArgs:       []string{"login", "--device-auth"},
			StdinPrompt:     true,
			OutputMode:      "file",
			AuthFileRelPath: ".codex/auth.json",
			TokenEnvKeys:    []string{"OPENAI_API_KEY", "CODEX_API_KEY"},
			AuthHint:        "Nhấn Đăng nhập (Device Code) để lấy đường dẫn & mã một lần, mở trên trình duyệt Mac và xác nhận. Hoặc dán OPENAI_API_KEY / file ~/.codex/auth.json.",
			Notes:           "Hỗ trợ đăng nhập tài khoản ChatGPT (Device Auth) hoặc API key.",
		},
		{
			ID:              "claude",
			DisplayName:     "Anthropic Claude Code",
			BinaryName:      "claude",
			InstallHint:     "npm install -g @anthropic-ai/claude-code",
			IsBuiltin:       true,
			Enabled:         true,
			DefaultModel:    "",
			ModelFlag:       "--model",
			ExecArgs:        []string{"-p", "--bare", "--allowedTools", "WebSearch,WebFetch", "--output-format", "json"},
			LoginArgs:       []string{"auth", "login"},
			StdinPrompt:     true,
			OutputMode:      "json_field",
			OutputJSONField: "result",
			AuthFileRelPath: ".claude/.credentials.json",
			TokenEnvKeys:    []string{"CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY"},
			AuthHint:        "Nhấn Đăng nhập để lấy link OAuth (mở trên Mac, sao chép mã xác nhận rồi dán lại vào khung nhập), hoặc chạy `claude setup-token` trên Mac rồi dán CLAUDE_CODE_OAUTH_TOKEN.",
			Notes:           "Hỗ trợ Claude Pro/Max OAuth, Setup Token hoặc ANTHROPIC_API_KEY.",
		},
		{
			ID:              "antigravity",
			DisplayName:     "Google Antigravity CLI (agy)",
			BinaryName:      "agy",
			InstallHint:     "curl -fsSL https://antigravity.google/cli/install.sh | bash -s -- -d /usr/local/bin",
			IsBuiltin:       true,
			Enabled:         true,
			DefaultModel:    "",
			ModelFlag:       "--model",
			ExecArgs:        []string{"-p", "{prompt}", "--dangerously-skip-permissions", "--output-format", "json"},
			LoginArgs:       []string{"--mode", "plan"},
			StdinPrompt:     false,
			OutputMode:      "json_field",
			OutputJSONField: "response",
			AuthFileRelPath: ".gemini/antigravity-cli/antigravity-oauth-token",
			TokenEnvKeys:    []string{"GEMINI_API_KEY"},
			AuthHint:        "Nhấn «Đăng nhập (Device / OAuth)» để lấy link Google OAuth và dán mã xác nhận (không cần SSH), hoặc dán GEMINI_API_KEY từ Google AI Studio (tự bật modelProvider=gemini).",
			Notes:           "CLI chính thức của Google thay thế Gemini CLI cá nhân; hỗ trợ Gemini 4 và Claude qua tài khoản Antigravity.",
		},
		{
			ID:              "gemini",
			DisplayName:     "Google Gemini CLI (Legacy · API Key)",
			BinaryName:      "gemini",
			InstallHint:     "npm install -g @google/gemini-cli",
			IsBuiltin:       true,
			Enabled:         true,
			DefaultModel:    "",
			ModelFlag:       "-m",
			ExecArgs:        []string{"--skip-trust", "--approval-mode", "yolo", "-p", "", "-o", "json"},
			LoginArgs:       []string{},
			StdinPrompt:     true,
			OutputMode:      "json_field",
			OutputJSONField: "response",
			AuthFileRelPath: ".gemini/oauth_creds.json",
			TokenEnvKeys:    []string{"GEMINI_API_KEY", "GOOGLE_API_KEY"},
			AuthHint:        "Google đã ngừng OAuth cá nhân trên Gemini CLI — hãy dùng «Google Antigravity CLI (agy)» ở trên cho tài khoản Google, hoặc dán GEMINI_API_KEY tại đây.",
			Notes:           "Chỉ dùng với GEMINI_API_KEY (OAuth cá nhân đã chuyển sang Antigravity CLI).",
		},
		{
			ID:              "opencode",
			DisplayName:     "OpenCode CLI",
			BinaryName:      "opencode",
			InstallHint:     "npm install -g opencode-ai",
			IsBuiltin:       true,
			Enabled:         true,
			DefaultModel:    "",
			ModelFlag:       "-m",
			ExecArgs:        []string{"run"},
			LoginArgs:       []string{"auth", "login"},
			StdinPrompt:     true,
			OutputMode:      "stdout",
			AuthFileRelPath: ".local/share/opencode/auth.json",
			TokenEnvKeys:    []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY", "OPENROUTER_API_KEY"},
			AuthHint:        "Nhấn Đăng nhập (chạy `opencode auth login`) hoặc lưu API key của nhà cung cấp bất kỳ.",
			Notes:           "Hỗ trợ đa mô hình qua OpenCode.",
		},
		{
			ID:              "copilot",
			DisplayName:     "GitHub Copilot CLI",
			BinaryName:      "copilot",
			InstallHint:     "npm install -g @github/copilot",
			IsBuiltin:       true,
			Enabled:         true,
			DefaultModel:    "",
			ModelFlag:       "--model",
			ExecArgs:        []string{"-p", "{prompt}", "--silent"},
			LoginArgs:       []string{"login"},
			StdinPrompt:     false,
			OutputMode:      "stdout",
			AuthFileRelPath: ".copilot/config.json",
			TokenEnvKeys:    []string{"GH_TOKEN", "GITHUB_TOKEN"},
			AuthHint:        "Nhấn Đăng nhập hoặc lưu GH_TOKEN / GITHUB_TOKEN có quyền Copilot.",
			Notes:           "Dùng gói GitHub Copilot CLI.",
		},
		{
			ID:              "aider",
			DisplayName:     "Aider CLI",
			BinaryName:      "aider",
			InstallHint:     "pip install aider-chat",
			IsBuiltin:       true,
			Enabled:         true,
			DefaultModel:    "",
			ModelFlag:       "--model",
			ExecArgs:        []string{"--no-git", "--yes", "--no-pretty", "--message-file", "{prompt_file}"},
			LoginArgs:       []string{},
			StdinPrompt:     false,
			OutputMode:      "stdout",
			AuthFileRelPath: "",
			TokenEnvKeys:    []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY", "OPENROUTER_API_KEY"},
			AuthHint:        "Lưu API key tương ứng (OPENAI_API_KEY, ANTHROPIC_API_KEY, GEMINI_API_KEY hoặc OPENROUTER_API_KEY).",
			Notes:           "Chạy Aider ở chế độ không sửa git để sinh kết quả từ prompt file.",
		},
	}
}

// CLIHomeDir returns the dedicated persistent home directory used for CLI auth
// credentials so logins survive container restarts and CI/CD redeploys.
func CLIHomeDir() string {
	if v := strings.TrimSpace(os.Getenv("CLI_HOME")); v != "" {
		return v
	}
	return filepath.Join(".", "data", "cli-auth")
}

// EnsureCLIHome creates the CLI home directory tree with restricted 0700 perms
// and syncs QueryForge's reusable SKILL.md files into Codex/Claude/Gemini skill folders.
func EnsureCLIHome(cliHome string) (string, error) {
	abs, err := filepath.Abs(cliHome)
	if err != nil {
		return "", err
	}
	for _, sub := range []string{"", ".config", ".codex", ".claude", ".gemini", ".gemini/antigravity-cli", ".local/share/opencode", ".copilot"} {
		p := filepath.Join(abs, sub)
		if err := os.MkdirAll(p, 0o700); err != nil {
			return "", fmt.Errorf("create cli home dir %s: %w", p, err)
		}
	}
	SyncInstalledSkills(abs)
	return abs, nil
}

type InstalledSkillInfo struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Targets     []string `json:"targets"`
}

func findSkillsSourceDir() string {
	for _, candidate := range []string{"./skills", "/app/skills", "../../skills"} {
		if st, err := os.Stat(candidate); err == nil && st.IsDir() {
			return candidate
		}
	}
	return ""
}

// SyncInstalledSkills recursively copies repo skill directories (SKILL.md plus
// references/, profiles/, LICENSE) into .codex/skills, .claude/skills, and
// .gemini/skills inside CLI_HOME so all installed AI CLIs discover them automatically.
func SyncInstalledSkills(absCLIHome string) []InstalledSkillInfo {
	srcDir := findSkillsSourceDir()
	if srcDir == "" {
		return nil
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return nil
	}
	targetRoots := []struct {
		label string
		rel   string
	}{
		{"codex", ".codex/skills"},
		{"claude", ".claude/skills"},
		{"antigravity", ".gemini/antigravity-cli/skills"},
		{"gemini", ".gemini/skills"},
	}

	var skills []InstalledSkillInfo
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		skillDir := filepath.Join(srcDir, e.Name())
		data, err := os.ReadFile(filepath.Join(skillDir, "SKILL.md"))
		if err != nil {
			continue
		}
		desc := extractSkillDescription(string(data))
		installedTargets := make([]string, 0, len(targetRoots))
		for _, tr := range targetRoots {
			destDir := filepath.Join(absCLIHome, tr.rel, e.Name())
			if err := copyDirRecursive(skillDir, destDir); err == nil {
				installedTargets = append(installedTargets, tr.label)
			}
		}
		skills = append(skills, InstalledSkillInfo{
			Name:        e.Name(),
			Description: desc,
			Targets:     installedTargets,
		})
	}
	return skills
}

func copyDirRecursive(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o600)
	})
}

func extractSkillDescription(md string) string {
	lines := strings.Split(md, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(trimmed), "description:") {
			rest := strings.TrimSpace(trimmed[len("description:"):])
			if rest != "" && rest != "|" && rest != ">" {
				return strings.Trim(rest, `"'`)
			}
			// Multiline YAML block scalar
			var parts []string
			for j := i + 1; j < len(lines); j++ {
				if !strings.HasPrefix(lines[j], " ") && !strings.HasPrefix(lines[j], "\t") {
					break
				}
				if p := strings.TrimSpace(lines[j]); p != "" {
					parts = append(parts, p)
				}
			}
			return strings.Join(parts, " ")
		}
	}
	return ""
}

// BuildCLIEnv creates the isolated environment variables for CLI auth/exec.
func BuildCLIEnv(cliHome string, extra map[string]string) []string {
	absHome, err := filepath.Abs(cliHome)
	if err != nil {
		absHome = cliHome
	}
	base := os.Environ()
	overrides := map[string]string{
		"HOME":              absHome,
		"XDG_CONFIG_HOME":   filepath.Join(absHome, ".config"),
		"XDG_DATA_HOME":     filepath.Join(absHome, ".local", "share"),
		"CODEX_HOME":        filepath.Join(absHome, ".codex"),
		"CLAUDE_CONFIG_DIR": filepath.Join(absHome, ".claude"),
		"NO_BROWSER":        "true",
		"BROWSER":           "echo",
		"CI":                "",
		"TERM":              "xterm-256color",
	}
	for k, v := range extra {
		if validEnvKeyRe.MatchString(k) && strings.TrimSpace(v) != "" {
			overrides[k] = v
		}
	}

	seen := map[string]bool{}
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		idx := strings.IndexByte(kv, '=')
		if idx <= 0 {
			continue
		}
		k := kv[:idx]
		if v, ok := overrides[k]; ok {
			seen[k] = true
			if v != "" {
				out = append(out, k+"="+v)
			}
			continue
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		if !seen[k] && v != "" {
			out = append(out, k+"="+v)
		}
	}
	return out
}

func ValidateCustomProvider(spec ProviderSpec) error {
	if !validProviderIDRe.MatchString(spec.ID) {
		return errors.New("id phải dài 2-32 ký tự gồm chữ thường, số, '-' hoặc '_'")
	}
	if strings.TrimSpace(spec.DisplayName) == "" {
		return errors.New("display_name không được để trống")
	}
	if strings.TrimSpace(spec.BinaryName) == "" || unsafeBinaryRe.MatchString(spec.BinaryName) {
		return errors.New("binary_name không hợp lệ (không được chứa khoảng trắng hoặc ký tự shell)")
	}
	switch spec.OutputMode {
	case "stdout", "file", "json_field":
	default:
		return fmt.Errorf("output_mode %q không hợp lệ (chỉ chấp nhận stdout, file, json_field)", spec.OutputMode)
	}
	if spec.OutputMode == "json_field" && strings.TrimSpace(spec.OutputJSONField) == "" {
		return errors.New("output_json_field là bắt buộc khi output_mode = json_field")
	}
	return nil
}

func DetectProviderStatus(ctx context.Context, cliHome string, spec ProviderSpec) ProviderStatusView {
	view := ProviderStatusView{
		ProviderSpec:    spec,
		SupportsPTYAuth: !spec.IsHTTPAPI() && len(spec.LoginArgs) > 0,
	}

	if spec.IsHTTPAPI() {
		view.Installed = true
		view.Version = "HTTP API"
	} else if path, err := exec.LookPath(spec.BinaryName); err == nil {
		view.Installed = true
		view.BinaryPath = path
		vCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		defer cancel()
		out, err := exec.CommandContext(vCtx, path, "--version").CombinedOutput()
		if err == nil {
			line := strings.TrimSpace(strings.Split(strings.TrimSpace(string(out)), "\n")[0])
			if len(line) > 80 {
				line = line[:80]
			}
			view.Version = line
		}
	}

	// Check saved env vars first, then host env, then OAuth credential file in CLI_HOME.
	for _, key := range spec.TokenEnvKeys {
		if v := strings.TrimSpace(spec.SavedEnv[key]); v != "" {
			view.Authenticated = true
			view.AuthSource = "saved_env"
			break
		}
	}
	if !view.Authenticated {
		for _, key := range spec.TokenEnvKeys {
			if v := strings.TrimSpace(os.Getenv(key)); v != "" {
				view.Authenticated = true
				view.AuthSource = "host_env"
				break
			}
		}
	}
	if !view.Authenticated && spec.AuthFileRelPath != "" {
		absHome, err := filepath.Abs(cliHome)
		if err == nil {
			authPath := filepath.Join(absHome, spec.AuthFileRelPath)
			if st, err := os.Stat(authPath); err == nil && st.Size() > 2 {
				view.Authenticated = true
				view.AuthSource = "oauth_file"
			}
		}
	}

	// Extra fallback: check common Claude credentials path in CLI_HOME/.claude.json
	if !view.Authenticated && spec.ID == "claude" {
		if absHome, err := filepath.Abs(cliHome); err == nil {
			for _, rel := range []string{".claude/.credentials.json", ".claude/credentials.json", ".claude.json"} {
				if st, err := os.Stat(filepath.Join(absHome, rel)); err == nil && st.Size() > 10 {
					view.Authenticated = true
					view.AuthSource = "oauth_file"
					break
				}
			}
		}
	}

	if !view.Authenticated {
		view.AuthSource = "none"
	}
	view.AvailableModels = SuggestedModelsForProvider(ctx, view.BinaryPath, spec)
	return view
}

// EnsureAntigravitySettings configures ~/.gemini/antigravity-cli/settings.json:
// sets modelProvider="gemini" when using a direct GEMINI_API_KEY, or clears it
// when authenticating via Google Antigravity OAuth.
func EnsureAntigravitySettings(absHome string, useGeminiAPIKey bool) error {
	dir := filepath.Join(absHome, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	settingsPath := filepath.Join(dir, "settings.json")
	cfg := map[string]any{}
	if existing, err := os.ReadFile(settingsPath); err == nil && len(bytesTrimSpace(existing)) > 0 {
		_ = json.Unmarshal(existing, &cfg)
	}
	if useGeminiAPIKey {
		cfg["modelProvider"] = "gemini"
	} else {
		delete(cfg, "modelProvider")
	}
	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(settingsPath, append(out, '\n'), 0o600)
}

// EnsureGeminiOAuthSettings writes ~/.gemini/settings.json with
// security.auth.selectedType = "oauth-personal" (preserving any existing keys)
// so Gemini CLI runs headless and PTY OAuth without interactive wizard errors.
func EnsureGeminiOAuthSettings(absHome string) error {
	geminiDir := filepath.Join(absHome, ".gemini")
	if err := os.MkdirAll(geminiDir, 0o700); err != nil {
		return err
	}
	settingsPath := filepath.Join(geminiDir, "settings.json")
	cfg := map[string]any{}
	if existing, err := os.ReadFile(settingsPath); err == nil && len(bytesTrimSpace(existing)) > 0 {
		_ = json.Unmarshal(existing, &cfg)
	}
	sec, _ := cfg["security"].(map[string]any)
	if sec == nil {
		sec = map[string]any{}
	}
	authObj, _ := sec["auth"].(map[string]any)
	if authObj == nil {
		authObj = map[string]any{}
	}
	authObj["selectedType"] = "oauth-personal"
	sec["auth"] = authObj
	cfg["security"] = sec
	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(settingsPath, append(out, '\n'), 0o600)
}

func bytesTrimSpace(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}

var (
	geminiModelLineRe = regexp.MustCompile(`^([a-z0-9][a-z0-9._-]+)\s+\(`)
	agyModelLineRe    = regexp.MustCompile(`^([a-z0-9][a-z0-9._-]+)\t`)
)

// SuggestedModelsForProvider returns known / CLI-discovered model choices for a provider.
func SuggestedModelsForProvider(ctx context.Context, binaryPath string, spec ProviderSpec) []string {
	var models []string
	switch spec.ID {
	case "openrouter":
		models = []string{
			"openai/gpt-5",
			"openai/gpt-5-mini",
			"openai/gpt-4.1",
			"openai/gpt-4o",
			"anthropic/claude-sonnet-4.5",
			"anthropic/claude-opus-4.5",
			"google/gemini-2.5-pro",
			"google/gemini-2.5-flash",
			"deepseek/deepseek-chat",
			"perplexity/sonar-pro",
		}
	case "openai_api":
		models = []string{"gpt-5", "gpt-5-mini", "gpt-4.1", "gpt-4.1-mini", "gpt-4o"}
	case "gemini_api":
		models = []string{"gemini-2.5-flash", "gemini-2.5-pro", "gemini-2.5-flash-lite"}
	case "deepseek_api":
		models = []string{"deepseek-chat", "deepseek-reasoner"}
	case "antigravity":
		if binaryPath != "" {
			mCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			out, err := exec.CommandContext(mCtx, binaryPath, "models").CombinedOutput()
			cancel()
			if err == nil {
				for _, line := range strings.Split(string(out), "\n") {
					if m := agyModelLineRe.FindStringSubmatch(strings.TrimSpace(line)); len(m) == 2 {
						models = append(models, m[1])
					}
				}
			}
		}
		if len(models) == 0 {
			models = []string{
				"gemini-4-neon-high",
				"gemini-4-neon-medium",
				"gemini-4-carbon-high",
				"gemini-4-hydrogen-high",
				"claude-opus-5-5-high",
				"claude-sonnet-5-5-high",
			}
		}
	case "gemini":
		if binaryPath != "" {
			mCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			out, err := exec.CommandContext(mCtx, binaryPath, "--list-models").CombinedOutput()
			cancel()
			if err == nil {
				for _, line := range strings.Split(string(out), "\n") {
					if m := geminiModelLineRe.FindStringSubmatch(strings.TrimSpace(line)); len(m) == 2 {
						models = append(models, m[1])
					}
				}
			}
		}
		if len(models) == 0 {
			models = []string{"auto", "gemini-2.5-pro", "gemini-3.5-flash", "gemini-3.1-flash-lite"}
		}
	case "codex":
		models = []string{"gpt-6.2-sol", "gpt-5.4", "gpt-5.3-codex", "gpt-5.2-codex", "gpt-5", "o3", "o4-mini"}
	case "claude":
		models = []string{"claude-opus-4-6", "claude-sonnet-4-6", "claude-sonnet-4-5", "claude-haiku-4-5"}
	case "copilot":
		models = []string{"claude-sonnet-4.5", "gpt-5", "gemini-2.5-pro"}
	case "opencode":
		models = []string{"openai/gpt-5", "anthropic/claude-sonnet-4-5", "google/gemini-2.5-pro"}
	}

	// Ensure saved custom default_model is always present in options.
	dm := strings.TrimSpace(spec.DefaultModel)
	if dm != "" {
		found := false
		for _, m := range models {
			if m == dm {
				found = true
				break
			}
		}
		if !found {
			models = append([]string{dm}, models...)
		}
	}
	return models
}

// ExtractOutput parses the CLI response according to the provider's OutputMode.
func ExtractOutput(spec ProviderSpec, stdoutText, outputFilePath string) (string, error) {
	switch spec.OutputMode {
	case "file":
		b, err := os.ReadFile(outputFilePath)
		if err == nil && strings.TrimSpace(string(b)) != "" {
			return strings.TrimSpace(string(b)), nil
		}
		if strings.TrimSpace(stdoutText) != "" {
			return strings.TrimSpace(stdoutText), nil
		}
		return "", errors.New("CLI hoàn tất nhưng không tạo nội dung kết quả")
	case "json_field":
		raw := strings.TrimSpace(stdoutText)
		if raw == "" {
			return "", errors.New("CLI không trả về dữ liệu trên stdout")
		}
		// 1. Try whole stdout as JSON object first.
		if extracted, errMsg, ok := extractJSONStringFieldOrError(raw, spec.OutputJSONField); ok {
			if errMsg != "" {
				return "", errors.New(errMsg)
			}
			return extracted, nil
		}
		// 2. Try extracting outermost multi-line JSON block (e.g. Gemini CLI prints
		//    a banner line like "YOLO mode is enabled." before the multi-line JSON).
		if firstBrace, lastBrace := strings.IndexByte(raw, '{'), strings.LastIndexByte(raw, '}'); firstBrace >= 0 && lastBrace > firstBrace {
			candidate := raw[firstBrace : lastBrace+1]
			if extracted, errMsg, ok := extractJSONStringFieldOrError(candidate, spec.OutputJSONField); ok {
				if errMsg != "" {
					return "", errors.New(errMsg)
				}
				return extracted, nil
			}
		}
		// 3. Fallback: try last single-line JSON object.
		lines := strings.Split(raw, "\n")
		for i := len(lines) - 1; i >= 0; i-- {
			line := strings.TrimSpace(lines[i])
			if strings.HasPrefix(line, "{") {
				if extracted, errMsg, ok := extractJSONStringFieldOrError(line, spec.OutputJSONField); ok {
					if errMsg != "" {
						return "", errors.New(errMsg)
					}
					return extracted, nil
				}
			}
		}
		return raw, nil
	default:
		raw := strings.TrimSpace(stdoutText)
		if raw == "" {
			return "", errors.New("CLI không trả về dữ liệu trên stdout")
		}
		return raw, nil
	}
}

func extractJSONStringFieldOrError(raw, field string) (string, string, bool) {
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return "", "", false
	}
	if val, ok := obj[field]; ok && val != nil {
		switch v := val.(type) {
		case string:
			if strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v), "", true
			}
		default:
			b, err := json.Marshal(v)
			if err == nil && len(b) > 0 {
				return string(b), "", true
			}
		}
	}
	if errVal, ok := obj["error"]; ok && errVal != nil {
		switch ev := errVal.(type) {
		case string:
			if strings.TrimSpace(ev) != "" {
				return "", "CLI báo lỗi: " + strings.TrimSpace(ev), true
			}
		case map[string]any:
			if msg, ok := ev["message"].(string); ok && strings.TrimSpace(msg) != "" {
				return "", "CLI báo lỗi: " + strings.TrimSpace(msg), true
			}
		}
	}
	return "", "", false
}
