package clirunner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/creack/pty"
	"github.com/google/uuid"
)

const (
	authSessionTTL       = 5 * time.Minute
	maxAuthOutputBytes   = 32 * 1024
	maxRetainedAuthItems = 20
)

var (
	ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[@-Z\\-_]`)
	osc8URLRe    = regexp.MustCompile(`\x1b\]8;[^;\x07\x1b]*;(https://[^\x07\x1b\s]+)(?:\x07|\x1b\\)`)
	urlExtractRe = regexp.MustCompile(`https://[^\s"'<>)\]\x00-\x1f]+`)
	devCodeRe    = regexp.MustCompile(`\b([A-Z0-9]{4,5}-[A-Z0-9]{4,5})\b`)
)

type AuthSessionView struct {
	ID          string     `json:"id"`
	ProviderID  string     `json:"provider_id"`
	State       string     `json:"state"` // running | succeeded | failed | canceled
	Output      string     `json:"output"`
	AuthURLs    []string   `json:"auth_urls"`
	DeviceCodes []string   `json:"device_codes"`
	ExitCode    int        `json:"exit_code"`
	Error       string     `json:"error,omitempty"`
	StartedAt   time.Time  `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
}

type authSession struct {
	mu          sync.Mutex
	id          string
	providerID  string
	state       string
	rawBuf      strings.Builder
	exitCode    int
	errMsg      string
	startedAt   time.Time
	finishedAt  *time.Time
	ptmx        *os.File
	cmd         *exec.Cmd
	cancel      context.CancelFunc
}

type AuthManager struct {
	mu       sync.Mutex
	sessions map[string]*authSession
	cliHome  string
}

func NewAuthManager(cliHome string) *AuthManager {
	return &AuthManager{
		sessions: make(map[string]*authSession),
		cliHome:  cliHome,
	}
}

// Start launches the provider's allowlisted login command inside an isolated
// Linux PTY so interactive Device Code / OAuth URL prompts work from /admin.
func (m *AuthManager) Start(spec ProviderSpec) (AuthSessionView, error) {
	if len(spec.LoginArgs) == 0 {
		return AuthSessionView{}, fmt.Errorf("%s không hỗ trợ đăng nhập tương tác qua PTY — hãy dán Token/API Key hoặc file JSON xác thực", spec.DisplayName)
	}
	binPath, err := exec.LookPath(spec.BinaryName)
	if err != nil {
		return AuthSessionView{}, fmt.Errorf("chưa cài đặt CLI %q trên máy chủ (%s)", spec.BinaryName, spec.InstallHint)
	}
	absHome, err := EnsureCLIHome(m.cliHome)
	if err != nil {
		return AuthSessionView{}, err
	}
	if spec.ID == "gemini" {
		_ = EnsureGeminiOAuthSettings(absHome)
	}
	if spec.ID == "antigravity" {
		_ = EnsureAntigravitySettings(absHome, false)
	}

	m.mu.Lock()
	// Cancel any previous running auth session for the same provider.
	for _, existing := range m.sessions {
		existing.mu.Lock()
		sameRunning := existing.providerID == spec.ID && existing.state == "running"
		existing.mu.Unlock()
		if sameRunning {
			existing.terminate("canceled", "Đã thay thế bằng phiên đăng nhập mới")
		}
	}
	m.pruneLocked()
	m.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), authSessionTTL)
	cmd := exec.CommandContext(ctx, binPath, spec.LoginArgs...)
	cmd.Dir = absHome
	extraEnv := make(map[string]string, len(spec.SavedEnv)+1)
	for k, v := range spec.SavedEnv {
		extraEnv[k] = v
	}
	if spec.ID == "antigravity" {
		// Force Antigravity CLI into remote SSH manual URL + auth-code OAuth mode.
		extraEnv["SSH_CONNECTION"] = "127.0.0.1 1 127.0.0.1 22"
	}
	cmd.Env = BuildCLIEnv(absHome, extraEnv)

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 30, Cols: 120})
	if err != nil {
		cancel()
		return AuthSessionView{}, fmt.Errorf("không thể khởi tạo PTY cho %s: %w", spec.BinaryName, err)
	}

	sess := &authSession{
		id:         uuid.NewString(),
		providerID: spec.ID,
		state:      "running",
		startedAt:  time.Now().UTC(),
		ptmx:       ptmx,
		cmd:        cmd,
		cancel:     cancel,
	}

	m.mu.Lock()
	m.sessions[sess.id] = sess
	m.mu.Unlock()

	go sess.pump(ctx)
	if (spec.ID == "gemini" || spec.ID == "antigravity") && spec.AuthFileRelPath != "" {
		go sess.watchAuthFileCompletion(ctx, filepath.Join(absHome, spec.AuthFileRelPath))
	}
	if spec.ID == "antigravity" {
		go sess.autoSelectAntigravityOAuth(ctx)
	}

	// Give the CLI a tiny moment so initial URL/code output is often ready immediately.
	time.Sleep(400 * time.Millisecond)
	return sess.snapshot(), nil
}

func (m *AuthManager) Get(sessionID string) (AuthSessionView, bool) {
	m.mu.Lock()
	sess, ok := m.sessions[sessionID]
	m.mu.Unlock()
	if !ok {
		return AuthSessionView{}, false
	}
	return sess.snapshot(), true
}

func (m *AuthManager) SendInput(sessionID, input string) (AuthSessionView, error) {
	m.mu.Lock()
	sess, ok := m.sessions[sessionID]
	m.mu.Unlock()
	if !ok {
		return AuthSessionView{}, errors.New("không tìm thấy phiên đăng nhập")
	}

	sess.mu.Lock()
	if sess.state != "running" || sess.ptmx == nil {
		sess.mu.Unlock()
		return sess.snapshot(), errors.New("phiên đăng nhập đã kết thúc")
	}
	ptmx := sess.ptmx
	sess.mu.Unlock()

	payload := strings.TrimRight(input, "\r\n") + "\r"
	if _, err := io.WriteString(ptmx, payload); err != nil {
		return sess.snapshot(), fmt.Errorf("không thể gửi dữ liệu tới CLI: %w", err)
	}
	time.Sleep(200 * time.Millisecond)
	return sess.snapshot(), nil
}

func (m *AuthManager) Cancel(sessionID string) (AuthSessionView, error) {
	m.mu.Lock()
	sess, ok := m.sessions[sessionID]
	m.mu.Unlock()
	if !ok {
		return AuthSessionView{}, errors.New("không tìm thấy phiên đăng nhập")
	}
	sess.terminate("canceled", "Người dùng đã hủy phiên đăng nhập")
	return sess.snapshot(), nil
}

func (m *AuthManager) pruneLocked() {
	if len(m.sessions) <= maxRetainedAuthItems {
		return
	}
	cutoff := time.Now().UTC().Add(-15 * time.Minute)
	for id, s := range m.sessions {
		s.mu.Lock()
		expired := s.state != "running" && s.startedAt.Before(cutoff)
		s.mu.Unlock()
		if expired {
			delete(m.sessions, id)
		}
	}
}

func (s *authSession) pump(ctx context.Context) {
	buf := make([]byte, 4096)
	for {
		n, err := s.ptmx.Read(buf)
		if n > 0 {
			chunk := string(buf[:n])
			s.mu.Lock()
			if s.rawBuf.Len()+len(chunk) > maxAuthOutputBytes*2 {
				keep := s.rawBuf.String()
				if len(keep) > maxAuthOutputBytes {
					keep = keep[len(keep)-maxAuthOutputBytes:]
				}
				s.rawBuf.Reset()
				s.rawBuf.WriteString(keep)
			}
			s.rawBuf.WriteString(chunk)
			s.mu.Unlock()
		}
		if err != nil {
			break
		}
	}

	waitErr := s.cmd.Wait()
	_ = s.ptmx.Close()

	s.mu.Lock()
	defer s.mu.Unlock()
	s.ptmx = nil
	now := time.Now().UTC()
	if s.finishedAt == nil {
		s.finishedAt = &now
	}
	if s.state == "canceled" || s.state == "succeeded" {
		return
	}
	if waitErr == nil {
		s.state = "succeeded"
		s.exitCode = 0
		return
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		s.state = "failed"
		s.errMsg = "Hết thời gian chờ đăng nhập (5 phút). Vui lòng thử lại."
		s.exitCode = -1
		return
	}
	s.state = "failed"
	if ee, ok := waitErr.(*exec.ExitError); ok {
		s.exitCode = ee.ExitCode()
	} else {
		s.exitCode = -1
	}
	s.errMsg = waitErr.Error()
}

func (s *authSession) autoSelectAntigravityOAuth(ctx context.Context) {
	// Wait until Antigravity CLI renders its "Select login method" menu, then
	// send Enter to pick option "1. Google OAuth" so the OAuth URL appears immediately.
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(8 * time.Second)
	for {
		select {
		case <-ctx.Done():
			return
		case <-deadline:
			return
		case <-ticker.C:
			s.mu.Lock()
			running := s.state == "running"
			out := cleanTerminalOutput(s.rawBuf.String())
			ptmx := s.ptmx
			s.mu.Unlock()
			if !running || ptmx == nil {
				return
			}
			if strings.Contains(out, "Select login method") || strings.Contains(out, "Google OAuth") {
				time.Sleep(200 * time.Millisecond)
				_, _ = io.WriteString(ptmx, "\r")
				return
			}
		}
	}
}

func (s *authSession) watchAuthFileCompletion(ctx context.Context, authFilePath string) {
	ticker := time.NewTicker(600 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.mu.Lock()
			running := s.state == "running"
			started := s.startedAt
			s.mu.Unlock()
			if !running {
				return
			}
			if st, err := os.Stat(authFilePath); err == nil && st.Size() > 20 && st.ModTime().After(started) {
				time.Sleep(700 * time.Millisecond)
				s.mu.Lock()
				s.rawBuf.WriteString("\n✓ Đã lưu tệp xác thực Google OAuth thành công.\n")
				s.mu.Unlock()
				s.terminate("succeeded", "")
				return
			}
		}
	}
}

func (s *authSession) terminate(state, reason string) {
	s.mu.Lock()
	if s.state == "running" {
		s.state = state
		s.errMsg = reason
		now := time.Now().UTC()
		s.finishedAt = &now
	}
	cancel := s.cancel
	ptmx := s.ptmx
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if ptmx != nil {
		_ = ptmx.Close()
	}
}

func (s *authSession) snapshot() AuthSessionView {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw := s.rawBuf.String()
	out := cleanTerminalOutput(raw)
	if len(out) > maxAuthOutputBytes {
		out = out[len(out)-maxAuthOutputBytes:]
	}
	return AuthSessionView{
		ID:          s.id,
		ProviderID:  s.providerID,
		State:       s.state,
		Output:      out,
		AuthURLs:    extractAuthURLsFromRaw(raw, out),
		DeviceCodes: extractDeviceCodes(out),
		ExitCode:    s.exitCode,
		Error:       s.errMsg,
		StartedAt:   s.startedAt,
		FinishedAt:  s.finishedAt,
	}
}

func cleanTerminalOutput(raw string) string {
	cleaned := ansiEscapeRe.ReplaceAllString(raw, "")
	cleaned = strings.ReplaceAll(cleaned, "\r\n", "\n")
	cleaned = strings.ReplaceAll(cleaned, "\r", "\n")
	return cleaned
}

// extractAuthURLsFromRaw prefers complete unwrapped URLs embedded in OSC-8
// terminal hyperlink sequences (used by Antigravity CLI and modern TUIs), and
// falls back to plain-text URL extraction when no OSC-8 hyperlinks exist.
func extractAuthURLsFromRaw(raw, cleaned string) []string {
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, m := range osc8URLRe.FindAllStringSubmatch(raw, -1) {
		if len(m) < 2 {
			continue
		}
		u := strings.TrimRight(strings.TrimSpace(m[1]), ".,;:!?")
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		out = append(out, u)
	}
	if len(out) > 0 {
		return out
	}
	return extractAuthURLs(cleaned)
}

func extractAuthURLs(text string) []string {
	matches := urlExtractRe.FindAllString(text, -1)
	seen := map[string]bool{}
	out := make([]string, 0, len(matches))
	for _, raw := range matches {
		u := strings.TrimRight(raw, ".,;:!?")
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		out = append(out, u)
	}
	return out
}

func extractDeviceCodes(text string) []string {
	// Look for uppercase device codes (e.g. ABCD-1234 or WXYZ-56789) excluding common dates/UUID chunks.
	matches := devCodeRe.FindAllString(text, -1)
	seen := map[string]bool{}
	out := make([]string, 0, len(matches))
	for _, code := range matches {
		// Require at least one letter so pure numeric strings like 2026-1204 aren't treated as device codes.
		hasLetter := false
		for _, ch := range code {
			if ch >= 'A' && ch <= 'Z' {
				hasLetter = true
				break
			}
		}
		if !hasLetter || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	return out
}
