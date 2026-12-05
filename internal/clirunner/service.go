package clirunner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/orca/query-forge/internal/auth"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/handoff"
	"github.com/orca/query-forge/internal/media"
)

const (
	defaultRunTimeout = 8 * time.Minute
	maxRunLogBytes    = 64 * 1024
)

type HandoffImporter interface {
	ImportResult(ctx context.Context, jobID uuid.UUID, pastedOutput string, importedBy pgtype.UUID) (handoff.ImportResult, error)
}

type HandoffJobFactory interface {
	CreateJob(ctx context.Context, in handoff.CreateJobInput) (sqlc.LlmHandoffJob, error)
	CreateJobForTopic(ctx context.Context, step string, topicID uuid.UUID, createdBy pgtype.UUID) (sqlc.LlmHandoffJob, error)
	CreateResearchJobForTopic(ctx context.Context, topicID uuid.UUID, sourceURLs []string, createdBy pgtype.UUID) (sqlc.LlmHandoffJob, error)
}

type CLISettings struct {
	AutoRunCLI         bool   `json:"auto_run_cli"`
	DefaultCLIProvider string `json:"default_cli_provider"`
}

type CLIRun struct {
	ID             uuid.UUID  `json:"id"`
	HandoffJobID   *uuid.UUID `json:"handoff_job_id,omitempty"`
	ArticleID      *uuid.UUID `json:"article_id,omitempty"`
	ProviderID     string     `json:"provider_id"`
	ModelUsed      string     `json:"model_used"`
	Status         string     `json:"status"` // queued | running | importing | completed | needs_attention | failed | canceled
	CommandSummary string     `json:"command_summary"`
	LogOutput      string     `json:"log_output"`
	RawOutput      string     `json:"raw_output"`
	ErrorMessage   string     `json:"error_message"`
	StartedAt      time.Time  `json:"started_at"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

type Service struct {
	pool          *pgxpool.Pool
	importer      HandoffImporter
	factory       HandoffJobFactory
	mediaSvc      *media.Service
	autoPublisher AutoPublisher
	authMgr       *AuthManager
	cliHome       string
	logger        *slog.Logger
	timeout       time.Duration

	runSem chan struct{}

	slotMu    sync.Mutex
	activeAPI int
	activeCLI int

	e2eQueueMu    sync.Mutex
	e2eQueue      []uuid.UUID
	activeE2ERuns int

	mu         sync.Mutex
	activeRuns map[uuid.UUID]context.CancelFunc
	activeE2E  map[uuid.UUID]context.CancelFunc
}

func (s *Service) effectiveParallelLimit(ctx context.Context, isHTTPAPI bool) int {
	limit := s.GetLoopConfig(ctx).MaxConcurrentRuns
	if limit < 1 {
		limit = 1
	}
	if !isHTTPAPI && limit > 3 {
		limit = 3
	}
	if isHTTPAPI && limit > 10 {
		limit = 10
	}
	return limit
}

// acquireE2ESlot enforces strict FIFO queuing at the whole-topic E2E level:
// if limit=3 and 10 topics are submitted, 3 run in parallel and 7 wait in FIFO queue.
func (s *Service) acquireE2ESlot(ctx context.Context, runID uuid.UUID, isHTTPAPI bool) (func(), error) {
	s.e2eQueueMu.Lock()
	s.e2eQueue = append(s.e2eQueue, runID)
	s.e2eQueueMu.Unlock()

	removeFromQueue := func() {
		s.e2eQueueMu.Lock()
		for i, id := range s.e2eQueue {
			if id == runID {
				s.e2eQueue = append(s.e2eQueue[:i], s.e2eQueue[i+1:]...)
				break
			}
		}
		s.e2eQueueMu.Unlock()
	}

	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()

	for {
		limit := s.effectiveParallelLimit(ctx, isHTTPAPI)
		s.e2eQueueMu.Lock()
		if s.activeE2ERuns < limit && len(s.e2eQueue) > 0 && s.e2eQueue[0] == runID {
			s.e2eQueue = s.e2eQueue[1:]
			s.activeE2ERuns++
			s.e2eQueueMu.Unlock()
			return func() {
				s.e2eQueueMu.Lock()
				s.activeE2ERuns--
				s.e2eQueueMu.Unlock()
			}, nil
		}
		s.e2eQueueMu.Unlock()

		select {
		case <-ctx.Done():
			removeFromQueue()
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}

// acquireSlot waits for an available execution slot based on the admin-configured
// max_concurrent_runs setting (1..10 for lightweight HTTP APIs; capped at 3 for
// local CLI subprocesses so VPS RAM stays safe).
func (s *Service) acquireSlot(ctx context.Context, isHTTPAPI bool) (func(), error) {
	limit := s.GetLoopConfig(ctx).MaxConcurrentRuns
	if limit < 1 {
		limit = 1
	}
	if !isHTTPAPI && limit > 3 {
		limit = 3
	}
	if isHTTPAPI && limit > 10 {
		limit = 10
	}

	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		s.slotMu.Lock()
		if isHTTPAPI {
			if s.activeAPI < limit {
				s.activeAPI++
				s.slotMu.Unlock()
				return func() {
					s.slotMu.Lock()
					s.activeAPI--
					s.slotMu.Unlock()
				}, nil
			}
		} else {
			if s.activeCLI < limit {
				s.activeCLI++
				s.slotMu.Unlock()
				return func() {
					s.slotMu.Lock()
					s.activeCLI--
					s.slotMu.Unlock()
				}, nil
			}
		}
		s.slotMu.Unlock()

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *Service) SetMediaService(m *media.Service) {
	s.mediaSvc = m
}

func (s *Service) SetAutoPublisher(p AutoPublisher) {
	s.autoPublisher = p
}

func NewService(pool *pgxpool.Pool, importer HandoffImporter, cliHome string, logger *slog.Logger) *Service {
	if strings.TrimSpace(cliHome) == "" {
		cliHome = CLIHomeDir()
	}
	if logger == nil {
		logger = slog.Default()
	}
	var factory HandoffJobFactory
	if f, ok := importer.(HandoffJobFactory); ok {
		factory = f
	}
	return &Service{
		pool:       pool,
		importer:   importer,
		factory:    factory,
		authMgr:    NewAuthManager(cliHome),
		cliHome:    cliHome,
		logger:     logger,
		timeout:    defaultRunTimeout,
		runSem:     make(chan struct{}, 1), // max 1 concurrent CLI process to keep VPS CPU/RAM safe
		activeRuns: make(map[uuid.UUID]context.CancelFunc),
		activeE2E:  make(map[uuid.UUID]context.CancelFunc),
	}
}

func (s *Service) GetSettings(ctx context.Context) CLISettings {
	cfg := CLISettings{AutoRunCLI: true, DefaultCLIProvider: ""}
	if s.pool == nil {
		return cfg
	}
	_ = s.pool.QueryRow(ctx, `
		SELECT auto_run_cli, default_cli_provider FROM cli_settings WHERE id = 1
	`).Scan(&cfg.AutoRunCLI, &cfg.DefaultCLIProvider)
	return cfg
}

func (s *Service) UpdateSettings(ctx context.Context, autoRun bool, defaultProvider string) (CLISettings, error) {
	defaultProvider = strings.ToLower(strings.TrimSpace(defaultProvider))
	if defaultProvider != "" {
		if _, err := s.GetProvider(ctx, defaultProvider); err != nil {
			return CLISettings{}, err
		}
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO cli_settings (id, auto_run_cli, default_cli_provider, updated_at)
		VALUES (1, $1, $2, NOW())
		ON CONFLICT (id) DO UPDATE SET
			auto_run_cli = EXCLUDED.auto_run_cli,
			default_cli_provider = EXCLUDED.default_cli_provider,
			updated_at = NOW()
	`, autoRun, defaultProvider)
	if err != nil {
		return CLISettings{}, err
	}
	return CLISettings{AutoRunCLI: autoRun, DefaultCLIProvider: defaultProvider}, nil
}

// AutoStartForJob starts a CLI run automatically when auto_run_cli is enabled
// and at least one installed + authenticated CLI is ready. Returns (nil, nil)
// if disabled or no authenticated CLI is available so manual Handoff still works.
func (s *Service) AutoStartForJob(ctx context.Context, handoffJobID uuid.UUID, createdBy pgtype.UUID) (any, error) {
	cfg := s.GetSettings(ctx)
	if !cfg.AutoRunCLI {
		return nil, nil
	}
	views, err := s.ListProviders(ctx)
	if err != nil {
		return nil, err
	}
	chosenID := ""
	if cfg.DefaultCLIProvider != "" {
		for _, v := range views {
			if v.ID == cfg.DefaultCLIProvider && v.Enabled && v.Installed && v.Authenticated {
				chosenID = v.ID
				break
			}
		}
	}
	if chosenID == "" {
		for _, v := range views {
			if v.Enabled && v.Installed && v.Authenticated {
				chosenID = v.ID
				break
			}
		}
	}
	if chosenID == "" {
		return nil, nil
	}
	run, err := s.StartRun(ctx, handoffJobID, chosenID, "", createdBy)
	if err != nil {
		return nil, err
	}
	return &run, nil
}

func (s *Service) ListProviders(ctx context.Context) ([]ProviderStatusView, error) {
	specs, err := s.mergedProviderSpecs(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]ProviderStatusView, 0, len(specs))
	for _, spec := range specs {
		views = append(views, DetectProviderStatus(ctx, s.cliHome, spec))
	}
	return views, nil
}

func (s *Service) GetProvider(ctx context.Context, id string) (ProviderSpec, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	specs, err := s.mergedProviderSpecs(ctx)
	if err != nil {
		return ProviderSpec{}, err
	}
	for _, sp := range specs {
		if sp.ID == id {
			return sp, nil
		}
	}
	return ProviderSpec{}, fmt.Errorf("không tìm thấy CLI provider %q", id)
}

func (s *Service) mergedProviderSpecs(ctx context.Context) ([]ProviderSpec, error) {
	builtins := BuiltinProviders()
	byID := make(map[string]ProviderSpec, len(builtins))
	order := make([]string, 0, len(builtins))
	for _, b := range builtins {
		byID[b.ID] = b
		order = append(order, b.ID)
	}

	if s.pool != nil {
		rows, err := s.pool.Query(ctx, `
			SELECT id, display_name, binary_name, is_builtin, enabled, default_model,
			       exec_args_json, login_args_json, stdin_prompt, output_mode, output_json_field,
			       env_vars_json, notes
			FROM cli_providers
			ORDER BY is_builtin DESC, created_at ASC
		`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		for rows.Next() {
			var (
				id, displayName, binaryName, defaultModel, outputMode, outputJSONField, notes string
				isBuiltin, enabled, stdinPrompt                                               bool
				execArgsRaw, loginArgsRaw, envRaw                                             []byte
			)
			if err := rows.Scan(
				&id, &displayName, &binaryName, &isBuiltin, &enabled, &defaultModel,
				&execArgsRaw, &loginArgsRaw, &stdinPrompt, &outputMode, &outputJSONField,
				&envRaw, &notes,
			); err != nil {
				return nil, err
			}
			var execArgs, loginArgs []string
			_ = json.Unmarshal(execArgsRaw, &execArgs)
			_ = json.Unmarshal(loginArgsRaw, &loginArgs)
			savedEnv := map[string]string{}
			_ = json.Unmarshal(envRaw, &savedEnv)

			if existing, ok := byID[id]; ok {
				existing.Enabled = enabled
				existing.DefaultModel = defaultModel
				if !existing.IsBuiltin && len(execArgs) > 0 {
					existing.ExecArgs = execArgs
				}
				if notes != "" {
					existing.Notes = notes
				}
				existing.SavedEnv = savedEnv
				existing.SavedEnvKeys = sortedNonEmptyKeys(savedEnv)
				byID[id] = existing
			} else {
				spec := ProviderSpec{
					ID:              id,
					DisplayName:     displayName,
					BinaryName:      binaryName,
					IsBuiltin:       false,
					Enabled:         enabled,
					DefaultModel:    defaultModel,
					ModelFlag:       "--model",
					ExecArgs:        execArgs,
					LoginArgs:       loginArgs,
					StdinPrompt:     stdinPrompt,
					OutputMode:      outputMode,
					OutputJSONField: outputJSONField,
					Notes:           notes,
					AuthHint:        "CLI tùy chỉnh — có thể lưu biến môi trường API key hoặc chạy lệnh đăng nhập đã cấu hình.",
					SavedEnv:        savedEnv,
					SavedEnvKeys:    sortedNonEmptyKeys(savedEnv),
				}
				for k := range savedEnv {
					spec.TokenEnvKeys = append(spec.TokenEnvKeys, k)
				}
				sort.Strings(spec.TokenEnvKeys)
				byID[id] = spec
				order = append(order, id)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	out := make([]ProviderSpec, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id])
	}
	return out, nil
}

func (s *Service) UpsertProvider(ctx context.Context, spec ProviderSpec) (ProviderStatusView, error) {
	spec.ID = strings.ToLower(strings.TrimSpace(spec.ID))
	spec.DisplayName = strings.TrimSpace(spec.DisplayName)
	spec.BinaryName = strings.TrimSpace(spec.BinaryName)
	if spec.OutputMode == "" {
		spec.OutputMode = "stdout"
	}

	// Check if builtin; builtins keep their safe binary/login defaults unless explicitly allowed.
	var existing *ProviderSpec
	for _, b := range BuiltinProviders() {
		if b.ID == spec.ID {
			cp := b
			existing = &cp
			break
		}
	}

	if existing != nil {
		spec.IsBuiltin = true
		spec.BinaryName = existing.BinaryName
		if spec.DisplayName == "" {
			spec.DisplayName = existing.DisplayName
		}
		if len(spec.ExecArgs) == 0 {
			spec.ExecArgs = existing.ExecArgs
		}
		spec.LoginArgs = existing.LoginArgs
		spec.OutputMode = existing.OutputMode
		spec.OutputJSONField = existing.OutputJSONField
		spec.StdinPrompt = existing.StdinPrompt
	} else {
		spec.IsBuiltin = false
		if err := ValidateCustomProvider(spec); err != nil {
			return ProviderStatusView{}, err
		}
	}

	execJSON, _ := json.Marshal(spec.ExecArgs)
	loginJSON, _ := json.Marshal(spec.LoginArgs)

	_, err := s.pool.Exec(ctx, `
		INSERT INTO cli_providers (
			id, display_name, binary_name, is_builtin, enabled, default_model,
			exec_args_json, login_args_json, stdin_prompt, output_mode, output_json_field, notes
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (id) DO UPDATE SET
			display_name = EXCLUDED.display_name,
			binary_name = EXCLUDED.binary_name,
			enabled = EXCLUDED.enabled,
			default_model = EXCLUDED.default_model,
			exec_args_json = EXCLUDED.exec_args_json,
			login_args_json = EXCLUDED.login_args_json,
			stdin_prompt = EXCLUDED.stdin_prompt,
			output_mode = EXCLUDED.output_mode,
			output_json_field = EXCLUDED.output_json_field,
			notes = EXCLUDED.notes,
			updated_at = NOW()
	`, spec.ID, spec.DisplayName, spec.BinaryName, spec.IsBuiltin, spec.Enabled, spec.DefaultModel,
		execJSON, loginJSON, spec.StdinPrompt, spec.OutputMode, spec.OutputJSONField, spec.Notes)
	if err != nil {
		return ProviderStatusView{}, err
	}

	updated, err := s.GetProvider(ctx, spec.ID)
	if err != nil {
		return ProviderStatusView{}, err
	}
	return DetectProviderStatus(ctx, s.cliHome, updated), nil
}

func (s *Service) SaveCredentials(ctx context.Context, providerID string, envVars map[string]string, authFileContent string) (ProviderStatusView, error) {
	spec, err := s.GetProvider(ctx, providerID)
	if err != nil {
		return ProviderStatusView{}, err
	}

	// Merge env vars (empty string removes a key).
	merged := map[string]string{}
	for k, v := range spec.SavedEnv {
		merged[k] = v
	}
	for rawK, rawV := range envVars {
		k := strings.ToUpper(strings.TrimSpace(rawK))
		if !validEnvKeyRe.MatchString(k) {
			return ProviderStatusView{}, fmt.Errorf("tên biến môi trường %q không hợp lệ", rawK)
		}
		v := strings.TrimSpace(rawV)
		if v == "" {
			delete(merged, k)
		} else {
			merged[k] = v
		}
	}

	// Optional JSON credential file write into CLI_HOME with 0600 permissions.
	if strings.TrimSpace(authFileContent) != "" {
		if spec.AuthFileRelPath == "" {
			return ProviderStatusView{}, fmt.Errorf("%s không dùng file JSON xác thực — hãy lưu qua biến môi trường", spec.DisplayName)
		}
		var js any
		if err := json.Unmarshal([]byte(authFileContent), &js); err != nil {
			return ProviderStatusView{}, fmt.Errorf("nội dung file xác thực phải là JSON hợp lệ: %w", err)
		}
		absHome, err := EnsureCLIHome(s.cliHome)
		if err != nil {
			return ProviderStatusView{}, err
		}
		target := filepath.Join(absHome, spec.AuthFileRelPath)
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return ProviderStatusView{}, err
		}
		if err := os.WriteFile(target, []byte(strings.TrimSpace(authFileContent)+"\n"), 0o600); err != nil {
			return ProviderStatusView{}, fmt.Errorf("không thể ghi file xác thực: %w", err)
		}
		if spec.ID == "gemini" {
			_ = EnsureGeminiOAuthSettings(absHome)
		}
	}

	if spec.ID == "antigravity" {
		if absHome, err := EnsureCLIHome(s.cliHome); err == nil {
			useAPIKey := strings.TrimSpace(merged["GEMINI_API_KEY"]) != ""
			_ = EnsureAntigravitySettings(absHome, useAPIKey)
		}
	}

	execJSON, _ := json.Marshal(spec.ExecArgs)
	loginJSON, _ := json.Marshal(spec.LoginArgs)
	envJSON, _ := json.Marshal(merged)

	_, err = s.pool.Exec(ctx, `
		INSERT INTO cli_providers (
			id, display_name, binary_name, is_builtin, enabled, default_model,
			exec_args_json, login_args_json, stdin_prompt, output_mode, output_json_field,
			env_vars_json, notes
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		ON CONFLICT (id) DO UPDATE SET
			env_vars_json = EXCLUDED.env_vars_json,
			updated_at = NOW()
	`, spec.ID, spec.DisplayName, spec.BinaryName, spec.IsBuiltin, spec.Enabled, spec.DefaultModel,
		execJSON, loginJSON, spec.StdinPrompt, spec.OutputMode, spec.OutputJSONField, envJSON, spec.Notes)
	if err != nil {
		return ProviderStatusView{}, err
	}

	updated, err := s.GetProvider(ctx, spec.ID)
	if err != nil {
		return ProviderStatusView{}, err
	}
	return DetectProviderStatus(ctx, s.cliHome, updated), nil
}

func (s *Service) LogoutProvider(ctx context.Context, providerID string) (ProviderStatusView, error) {
	spec, err := s.GetProvider(ctx, providerID)
	if err != nil {
		return ProviderStatusView{}, err
	}
	absHome, err := filepath.Abs(s.cliHome)
	if err == nil && spec.AuthFileRelPath != "" {
		_ = os.Remove(filepath.Join(absHome, spec.AuthFileRelPath))
	}
	if err == nil && spec.ID == "claude" {
		for _, rel := range []string{".claude/.credentials.json", ".claude/credentials.json", ".claude.json"} {
			_ = os.Remove(filepath.Join(absHome, rel))
		}
	}
	if err == nil && spec.ID == "antigravity" {
		_ = os.Remove(filepath.Join(absHome, ".gemini/antigravity-cli/antigravity-oauth-token"))
		_ = os.RemoveAll(filepath.Join(absHome, ".gemini/antigravity-cli/accounts"))
		_ = EnsureAntigravitySettings(absHome, false)
	}
	_, _ = s.pool.Exec(ctx, `UPDATE cli_providers SET env_vars_json = '{}'::jsonb, updated_at = NOW() WHERE id = $1`, spec.ID)

	updated, err := s.GetProvider(ctx, spec.ID)
	if err != nil {
		return ProviderStatusView{}, err
	}
	return DetectProviderStatus(ctx, s.cliHome, updated), nil
}

// StartRun queues and runs the specified CLI asynchronously against a pending
// Handoff job, streaming progress to cli_runs and auto-importing on exit 0.
func (s *Service) StartRun(ctx context.Context, handoffJobID uuid.UUID, providerID, modelOverride string, createdBy pgtype.UUID) (CLIRun, error) {
	spec, err := s.GetProvider(ctx, providerID)
	if err != nil {
		return CLIRun{}, err
	}
	if !spec.Enabled {
		return CLIRun{}, fmt.Errorf("%s đang bị tắt", spec.DisplayName)
	}
	var binPath string
	if !spec.IsHTTPAPI() {
		binPath, err = exec.LookPath(spec.BinaryName)
		if err != nil {
			return CLIRun{}, fmt.Errorf("chưa cài đặt CLI %q trên máy chủ (%s)", spec.BinaryName, spec.InstallHint)
		}
	} else if s.resolveAPIKey(spec) == "" {
		return CLIRun{}, fmt.Errorf("chưa nhập API Key (%s) cho %s tại /admin/cli", strings.Join(spec.TokenEnvKeys, " / "), spec.DisplayName)
	}

	var jobStatus, jobStep, promptPack string
	err = s.pool.QueryRow(ctx, `
		SELECT status, step, prompt_pack_markdown FROM llm_handoff_jobs WHERE id = $1
	`, handoffJobID).Scan(&jobStatus, &jobStep, &promptPack)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CLIRun{}, errors.New("không tìm thấy Handoff job")
		}
		return CLIRun{}, err
	}
	if jobStatus != "pending" && jobStatus != "failed" {
		return CLIRun{}, fmt.Errorf("handoff job đang ở trạng thái %q (chỉ chạy được khi pending hoặc failed)", jobStatus)
	}

	modelUsed := strings.TrimSpace(modelOverride)
	if modelUsed == "" {
		modelUsed = strings.TrimSpace(spec.DefaultModel)
	}
	cmdSummary := spec.BinaryName
	if modelUsed != "" {
		cmdSummary = fmt.Sprintf("%s (%s)", spec.BinaryName, modelUsed)
	}

	runID := uuid.New()
	var run CLIRun
	err = s.pool.QueryRow(ctx, `
		INSERT INTO cli_runs (id, handoff_job_id, provider_id, model_used, status, command_summary, log_output, created_by)
		VALUES ($1, $2, $3, $4, 'queued', $5, $6, $7)
		RETURNING id, handoff_job_id, article_id, provider_id, model_used, status, command_summary, log_output, raw_output, error_message, started_at, finished_at, created_at
	`, runID, handoffJobID, spec.ID, modelUsed, cmdSummary, "Đang xếp hàng chạy CLI...\n", createdBy).Scan(
		&run.ID, &run.HandoffJobID, &run.ArticleID, &run.ProviderID, &run.ModelUsed, &run.Status,
		&run.CommandSummary, &run.LogOutput, &run.RawOutput, &run.ErrorMessage,
		&run.StartedAt, &run.FinishedAt, &run.CreatedAt,
	)
	if err != nil {
		return CLIRun{}, err
	}

	timeoutMins := s.GetLoopConfig(ctx).StageTimeoutMinutes
	var runCtx context.Context
	var cancel context.CancelFunc
	if timeoutMins > 0 {
		runCtx, cancel = context.WithTimeout(context.Background(), time.Duration(timeoutMins)*time.Minute)
	} else {
		runCtx, cancel = context.WithCancel(context.Background())
	}
	s.mu.Lock()
	s.activeRuns[runID] = cancel
	s.mu.Unlock()

	go s.executeRun(runCtx, cancel, runID, handoffJobID, jobStep, spec, binPath, modelUsed, promptPack, createdBy)
	return run, nil
}

func (s *Service) executeRun(
	ctx context.Context,
	cancel context.CancelFunc,
	runID uuid.UUID,
	handoffJobID uuid.UUID,
	jobStep string,
	spec ProviderSpec,
	binPath string,
	modelUsed string,
	promptPack string,
	createdBy pgtype.UUID,
) {
	defer func() {
		cancel()
		s.mu.Lock()
		delete(s.activeRuns, runID)
		s.mu.Unlock()
	}()

	logSink := &cappedLogBuffer{maxBytes: maxRunLogBytes}
	var finalOutput string

	if spec.IsHTTPAPI() {
		_, _ = s.pool.Exec(context.Background(), `
			UPDATE cli_runs SET status = 'running', started_at = NOW(), log_output = $2 WHERE id = $1
		`, runID, fmt.Sprintf("▶ Đang gọi %s...\n", spec.DisplayName))
		flush := func(text string) {
			_, _ = s.pool.Exec(context.Background(), `UPDATE cli_runs SET log_output = $2 WHERE id = $1`, runID, text)
		}
		allowWeb := jobStep == handoff.StepResearch
		out, err := s.runHTTPAPISync(ctx, spec, modelUsed, promptPack, allowWeb, logSink, flush)
		if err != nil {
			st := "failed"
			if errors.Is(err, context.Canceled) {
				st = "canceled"
			}
			logSink.WriteString("\n✖ " + err.Error() + "\n")
			s.markRunFailed(runID, st, err.Error(), logSink.String(), "")
			return
		}
		finalOutput = out
	} else {
		release, err := s.acquireSlot(ctx, false)
		if err != nil {
			s.markRunFailed(runID, "canceled", "Đã hủy trước khi chạy", "", "")
			return
		}
		defer release()

		absHome, err := EnsureCLIHome(s.cliHome)
		if err != nil {
			s.markRunFailed(runID, "failed", err.Error(), "", "")
			return
		}
		if spec.ID == "gemini" && strings.TrimSpace(spec.SavedEnv["GEMINI_API_KEY"]) == "" && strings.TrimSpace(spec.SavedEnv["GOOGLE_API_KEY"]) == "" && strings.TrimSpace(os.Getenv("GEMINI_API_KEY")) == "" {
			_ = EnsureGeminiOAuthSettings(absHome)
		}
		if spec.ID == "antigravity" {
			useAPIKey := strings.TrimSpace(spec.SavedEnv["GEMINI_API_KEY"]) != ""
			_ = EnsureAntigravitySettings(absHome, useAPIKey)
		}

		workDir, err := os.MkdirTemp("", "qf-cli-run-*")
		if err != nil {
			s.markRunFailed(runID, "failed", "không tạo được thư mục tạm: "+err.Error(), "", "")
			return
		}
		defer os.RemoveAll(workDir)

		cleanPrompt := prepareCLIPrompt(promptPack)
		promptFile := filepath.Join(workDir, "prompt.md")
		outputFile := filepath.Join(workDir, "output.txt")
		if err := os.WriteFile(promptFile, []byte(cleanPrompt), 0o600); err != nil {
			s.markRunFailed(runID, "failed", "không ghi được prompt file: "+err.Error(), "", "")
			return
		}

		args := buildExecArgs(spec, cleanPrompt, promptFile, outputFile, modelUsed)
		cmd := exec.CommandContext(ctx, binPath, args...)
		cmd.Dir = workDir
		cmd.Env = BuildCLIEnv(absHome, spec.SavedEnv)
		if spec.StdinPrompt {
			cmd.Stdin = strings.NewReader(cleanPrompt)
		}

		var stdoutBuf bytes.Buffer
		logSink.WriteString(fmt.Sprintf("▶ Đang chạy %s...\n", spec.DisplayName))

		cmd.Stdout = &multiWriter{primary: &stdoutBuf, mirror: logSink, mirrorEnabled: spec.OutputMode == "stdout"}
		cmd.Stderr = logSink

		_, _ = s.pool.Exec(context.Background(), `
			UPDATE cli_runs SET status = 'running', started_at = NOW(), log_output = $2 WHERE id = $1
		`, runID, logSink.String())

		if err := cmd.Start(); err != nil {
			s.markRunFailed(runID, "failed", fmt.Sprintf("không thể khởi chạy %s: %v", spec.BinaryName, err), logSink.String(), "")
			return
		}

		doneFlush := make(chan struct{})
		go func() {
			ticker := time.NewTicker(1500 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					_, _ = s.pool.Exec(context.Background(), `UPDATE cli_runs SET log_output = $2 WHERE id = $1`, runID, logSink.String())
				case <-doneFlush:
					return
				}
			}
		}()

		waitErr := cmd.Wait()
		close(doneFlush)

		if waitErr != nil {
			status := "failed"
			msg := fmt.Sprintf("CLI thoát với lỗi: %v", waitErr)
			if errors.Is(ctx.Err(), context.Canceled) {
				status = "canceled"
				msg = "Người dùng đã hủy tiến trình CLI."
			} else if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				msg = "CLI vượt quá thời gian chờ đã cấu hình."
			}
			logSink.WriteString("\n✖ " + msg + "\n")
			s.markRunFailed(runID, status, msg, logSink.String(), strings.TrimSpace(stdoutBuf.String()))
			return
		}

		extracted, err := ExtractOutput(spec, stdoutBuf.String(), outputFile)
		if err != nil {
			logSink.WriteString("\n✖ " + err.Error() + "\n")
			s.markRunFailed(runID, "failed", err.Error(), logSink.String(), strings.TrimSpace(stdoutBuf.String()))
			return
		}
		finalOutput = extracted
	}

	logSink.WriteString("\n✓ CLI đã hoàn tất. Đang tự động kiểm tra và nhập kết quả vào Handoff...\n")
	_, _ = s.pool.Exec(context.Background(), `
		UPDATE cli_runs SET status = 'importing', log_output = $2, raw_output = $3 WHERE id = $1
	`, runID, logSink.String(), finalOutput)

	importCtx, importCancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer importCancel()

	if s.importer == nil {
		s.markRunFailed(runID, "failed", "handoff importer chưa được cấu hình", logSink.String(), finalOutput)
		return
	}

	res, err := s.importer.ImportResult(importCtx, handoffJobID, finalOutput, createdBy)
	if err != nil {
		var naErr *handoff.NeedsAttentionError
		if errors.As(err, &naErr) {
			msg := naErr.Error()
			logSink.WriteString("⚠️ " + msg + "\n")
			s.markRunFailed(runID, "needs_attention", msg, logSink.String(), finalOutput)
			return
		}
		msg := fmt.Sprintf("CLI đã sinh xong kết quả nhưng kiểm tra định dạng Handoff thất bại: %v", err)
		logSink.WriteString("✖ " + msg + "\n")
		s.markRunFailed(runID, "failed", msg, logSink.String(), finalOutput)
		return
	}

	summaryJSON, _ := json.Marshal(res.Summary)
	logSink.WriteString(fmt.Sprintf("✓ Hoàn tất! Đã tự động nhập kết quả vào hệ thống (%s).\n", string(summaryJSON)))
	_, _ = s.pool.Exec(context.Background(), `
		UPDATE cli_runs
		SET status = 'completed', log_output = $2, raw_output = $3, error_message = '', finished_at = NOW()
		WHERE id = $1
	`, runID, logSink.String(), finalOutput)
}

func (s *Service) markRunFailed(runID uuid.UUID, status, errMsg, logOut, rawOut string) {
	_, _ = s.pool.Exec(context.Background(), `
		UPDATE cli_runs
		SET status = $2, error_message = $3, log_output = $4, raw_output = $5, finished_at = NOW()
		WHERE id = $1
	`, runID, status, errMsg, logOut, rawOut)
}

func (s *Service) CancelRun(ctx context.Context, runID uuid.UUID) error {
	s.mu.Lock()
	cancel, ok := s.activeRuns[runID]
	s.mu.Unlock()
	if ok && cancel != nil {
		cancel()
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE cli_runs SET status = 'canceled', error_message = 'Đã hủy', finished_at = NOW()
		WHERE id = $1 AND status IN ('queued', 'running')
	`, runID)
	return err
}

func (s *Service) GetRun(ctx context.Context, runID uuid.UUID) (CLIRun, error) {
	var run CLIRun
	err := s.pool.QueryRow(ctx, `
		SELECT id, handoff_job_id, article_id, provider_id, model_used, status, command_summary,
		       log_output, raw_output, error_message, started_at, finished_at, created_at
		FROM cli_runs WHERE id = $1
	`, runID).Scan(
		&run.ID, &run.HandoffJobID, &run.ArticleID, &run.ProviderID, &run.ModelUsed, &run.Status,
		&run.CommandSummary, &run.LogOutput, &run.RawOutput, &run.ErrorMessage,
		&run.StartedAt, &run.FinishedAt, &run.CreatedAt,
	)
	return run, err
}

func (s *Service) ListRunsForJob(ctx context.Context, handoffJobID uuid.UUID) ([]CLIRun, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, handoff_job_id, article_id, provider_id, model_used, status, command_summary,
		       log_output, raw_output, error_message, started_at, finished_at, created_at
		FROM cli_runs
		WHERE handoff_job_id = $1
		ORDER BY created_at DESC
		LIMIT 10
	`, handoffJobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]CLIRun, 0)
	for rows.Next() {
		var run CLIRun
		if err := rows.Scan(
			&run.ID, &run.HandoffJobID, &run.ArticleID, &run.ProviderID, &run.ModelUsed, &run.Status,
			&run.CommandSummary, &run.LogOutput, &run.RawOutput, &run.ErrorMessage,
			&run.StartedAt, &run.FinishedAt, &run.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

// prepareCLIPrompt strips any legacy human-facing Handoff UI instructions from
// previously created packs and prepends a concise non-interactive CLI directive
// so coding agents (Codex/Claude/Gemini) return pure output without touching files.
func prepareCLIPrompt(raw string) string {
	lines := strings.Split(raw, "\n")
	filtered := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "> **Handoff Mode (Zero API Key):**") ||
			strings.Contains(trimmed, "Copy prompt pack này vào ứng dụng chat cá nhân") {
			continue
		}
		filtered = append(filtered, line)
	}
	cleaned := strings.TrimSpace(strings.Join(filtered, "\n"))
	if strings.HasPrefix(cleaned, "# QueryForge Prompt Pack") {
		return "CHẾ ĐỘ THỰC THI TRỰC TIẾP: Không đọc/tạo/sửa tệp cục bộ hay chạy lệnh shell. Được phép dùng công cụ tìm kiếm web (web search) để tra cứu tài liệu chính thức khi bước yêu cầu nghiên cứu. Chỉ in ra duy nhất kết quả cuối cùng đúng theo định dạng yêu cầu bên dưới.\n\n" + cleaned
	}
	return cleaned
}

func buildExecArgs(spec ProviderSpec, promptText, promptFile, outputFile, model string) []string {
	args := make([]string, 0, len(spec.ExecArgs)+2)
	modelInjected := false
	for _, a := range spec.ExecArgs {
		switch a {
		case "{prompt}":
			args = append(args, promptText)
		case "{prompt_file}":
			args = append(args, promptFile)
		case "{output_file}":
			args = append(args, outputFile)
		case "{model}":
			if model != "" {
				args = append(args, model)
				modelInjected = true
			}
		default:
			replaced := strings.ReplaceAll(a, "{prompt_file}", promptFile)
			replaced = strings.ReplaceAll(replaced, "{output_file}", outputFile)
			args = append(args, replaced)
		}
	}
	if model != "" && !modelInjected && strings.TrimSpace(spec.ModelFlag) != "" {
		// Insert model flag right after subcommand for codex/opencode, or at front for flag-based CLIs.
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			withModel := make([]string, 0, len(args)+2)
			withModel = append(withModel, args[0], spec.ModelFlag, model)
			withModel = append(withModel, args[1:]...)
			return withModel
		}
		return append([]string{spec.ModelFlag, model}, args...)
	}
	return args
}

// --- HTTP Handlers ---

func (s *Service) HandleListProviders(w http.ResponseWriter, r *http.Request) {
	views, err := s.ListProviders(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	absHome, _ := EnsureCLIHome(s.cliHome)
	skills := SyncInstalledSkills(absHome)
	writeJSON(w, http.StatusOK, map[string]any{
		"providers":        views,
		"settings":         s.GetSettings(r.Context()),
		"installed_skills": skills,
	})
}

func (s *Service) HandleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AutoRunCLI         bool   `json:"auto_run_cli"`
		DefaultCLIProvider string `json:"default_cli_provider"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON không hợp lệ"})
		return
	}
	updated, err := s.UpdateSettings(r.Context(), body.AutoRunCLI, body.DefaultCLIProvider)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": updated})
}

func (s *Service) HandleUpsertProvider(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID              string   `json:"id"`
		DisplayName     string   `json:"display_name"`
		BinaryName      string   `json:"binary_name"`
		Enabled         *bool    `json:"enabled"`
		DefaultModel    string   `json:"default_model"`
		ExecArgs        []string `json:"exec_args"`
		LoginArgs       []string `json:"login_args"`
		StdinPrompt     *bool    `json:"stdin_prompt"`
		OutputMode      string   `json:"output_mode"`
		OutputJSONField string   `json:"output_json_field"`
		Notes           string   `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON không hợp lệ"})
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	stdinPrompt := true
	if body.StdinPrompt != nil {
		stdinPrompt = *body.StdinPrompt
	}
	view, err := s.UpsertProvider(r.Context(), ProviderSpec{
		ID:              body.ID,
		DisplayName:     body.DisplayName,
		BinaryName:      body.BinaryName,
		Enabled:         enabled,
		DefaultModel:    body.DefaultModel,
		ExecArgs:        body.ExecArgs,
		LoginArgs:       body.LoginArgs,
		StdinPrompt:     stdinPrompt,
		OutputMode:      body.OutputMode,
		OutputJSONField: body.OutputJSONField,
		Notes:           body.Notes,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"provider": view})
}

func (s *Service) HandleDeleteProvider(w http.ResponseWriter, r *http.Request) {
	id := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "id")))
	for _, b := range BuiltinProviders() {
		if b.ID == id {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "không thể xóa CLI tích hợp sẵn"})
			return
		}
	}
	_, err := s.pool.Exec(r.Context(), `DELETE FROM cli_providers WHERE id = $1 AND is_builtin = FALSE`, id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Service) HandleSaveCredentials(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		EnvVars         map[string]string `json:"env_vars"`
		AuthFileContent string            `json:"auth_file_content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON không hợp lệ"})
		return
	}
	view, err := s.SaveCredentials(r.Context(), id, body.EnvVars, body.AuthFileContent)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"provider": view})
}

func (s *Service) HandleLogoutProvider(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	view, err := s.LogoutProvider(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"provider": view})
}

func (s *Service) HandleStartAuth(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	spec, err := s.GetProvider(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	sess, err := s.authMgr.Start(spec)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": sess})
}

func (s *Service) HandleGetAuthSession(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")
	sess, ok := s.authMgr.Get(sessionID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "không tìm thấy phiên đăng nhập"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": sess})
}

func (s *Service) HandleAuthSessionInput(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")
	var body struct {
		Input string `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON không hợp lệ"})
		return
	}
	sess, err := s.authMgr.SendInput(sessionID, body.Input)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error(), "session": sess.ID})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": sess})
}

func (s *Service) HandleCancelAuthSession(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")
	sess, err := s.authMgr.Cancel(sessionID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": sess})
}

func (s *Service) HandleRunHandoffJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "job id không hợp lệ"})
		return
	}
	var body struct {
		ProviderID string `json:"provider_id"`
		Model      string `json:"model"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON không hợp lệ"})
		return
	}
	var createdBy pgtype.UUID
	if adm, ok := auth.FromContext(r.Context()); ok {
		createdBy = pgtype.UUID{Bytes: adm.ID, Valid: true}
	}
	run, err := s.StartRun(r.Context(), jobID, body.ProviderID, body.Model, createdBy)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"run": run})
}

func (s *Service) HandleListJobRuns(w http.ResponseWriter, r *http.Request) {
	jobID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "job id không hợp lệ"})
		return
	}
	runs, err := s.ListRunsForJob(r.Context(), jobID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Service) HandleGetRun(w http.ResponseWriter, r *http.Request) {
	runID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "run id không hợp lệ"})
		return
	}
	run, err := s.GetRun(r.Context(), runID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "không tìm thấy CLI run"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run})
}

func (s *Service) HandleCancelRun(w http.ResponseWriter, r *http.Request) {
	runID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "run id không hợp lệ"})
		return
	}
	if err := s.CancelRun(r.Context(), runID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	run, _ := s.GetRun(r.Context(), runID)
	writeJSON(w, http.StatusOK, map[string]any{"run": run})
}

// --- Helpers ---

type cappedLogBuffer struct {
	mu       sync.Mutex
	buf      strings.Builder
	maxBytes int
}

func (c *cappedLogBuffer) Write(p []byte) (int, error) {
	c.WriteString(cleanTerminalOutput(string(p)))
	return len(p), nil
}

func (c *cappedLogBuffer) WriteString(s string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.buf.Len()+len(s) > c.maxBytes {
		keep := c.buf.String()
		if len(keep) > c.maxBytes/2 {
			keep = keep[len(keep)-c.maxBytes/2:]
		}
		c.buf.Reset()
		c.buf.WriteString(keep)
	}
	c.buf.WriteString(s)
}

func (c *cappedLogBuffer) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.String()
}

type multiWriter struct {
	primary       *bytes.Buffer
	mirror        *cappedLogBuffer
	mirrorEnabled bool
}

func (m *multiWriter) Write(p []byte) (int, error) {
	n, err := m.primary.Write(p)
	if m.mirrorEnabled && m.mirror != nil {
		_, _ = m.mirror.Write(p)
	}
	return n, err
}

func sortedNonEmptyKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		if strings.TrimSpace(v) != "" {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
