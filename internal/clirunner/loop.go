package clirunner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/orca/query-forge/internal/ai"
	"github.com/orca/query-forge/internal/auth"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/handoff"
	"github.com/orca/query-forge/internal/media"
	"github.com/orca/query-forge/internal/pipeline"
	"github.com/orca/query-forge/internal/scoring"
)

type LoopConfig struct {
	AutoApproveTopic         bool   `json:"auto_approve_topic"`
	RunResearch              bool   `json:"run_research"`
	RunDraft                 bool   `json:"run_draft"`
	RunQA                    bool   `json:"run_qa"`
	AutoReviseOnQAFail       bool   `json:"auto_revise_on_qa_fail"`
	MaxQAAutoRevisions       int    `json:"max_qa_auto_revisions"`
	AllowWebSearchOnRevision bool   `json:"allow_web_search_on_revision"`
	StageTimeoutMinutes      int    `json:"stage_timeout_minutes"` // 0 = unlimited
	MaxConcurrentRuns        int    `json:"max_concurrent_runs"`   // 1..10 (default 3)
	QAProviderID             string `json:"qa_provider_id"`
	QAModel                  string `json:"qa_model"`
	EnforceCrossVendorQA     bool   `json:"enforce_cross_vendor_qa"`
	AutoPublishNoIndex       bool   `json:"auto_publish_noindex"`
	ResearchPrompt           string `json:"research_prompt"`
	DraftPrompt              string `json:"draft_prompt"`
	QAPrompt                 string `json:"qa_prompt"`
	RevisionPrompt           string `json:"revision_prompt"`
}

func DefaultLoopConfig() LoopConfig {
	return LoopConfig{
		AutoApproveTopic:         true,
		RunResearch:              true,
		RunDraft:                 true,
		RunQA:                    true,
		AutoReviseOnQAFail:       false,
		MaxQAAutoRevisions:       1,
		AllowWebSearchOnRevision: true,
		StageTimeoutMinutes:      0, // unlimited unless admin sets a positive limit
		MaxConcurrentRuns:        3,
		QAProviderID:             "",
		QAModel:                  "",
		EnforceCrossVendorQA:     true,
		AutoPublishNoIndex:       true,
		ResearchPrompt:           "Ưu tiên tài liệu chính hãng mới nhất (Google Workspace Help, Microsoft Learn, Cloudflare Docs, IETF RFC, Payoneer/Stripe/Etsy Help). Nêu rõ giới hạn kỹ thuật bằng con số cụ thể, khuyến cáo SHOULD NOT / deprecated và trích dẫn nguyên văn từ nguồn gốc.",
		DraftPrompt:              "Áp dụng skill vietnamizer đã cài (hồ sơ enterprise-technical, card technical-guide): tiếng Việt tự nhiên, trung tính, hướng hành động, không bị động thừa hay dịch sát tiếng Anh; điều kiện trước hành động, mỗi bước một thao tác rõ ràng, có ví dụ cấu hình copy-paste được; giữ nguyên lệnh, nhãn UI, frontmatter và URL. Bắt buộc điền đầy đủ bảng Claims-to-Sources 3 cột kèm trích dẫn nguyên văn liên tục từ trang nguồn (KHÔNG ghép câu bằng dấu … và KHÔNG thêm markdown backtick trong ô trích dẫn).",
		QAPrompt:                 "Kiểm tra nghiêm tính chính xác kỹ thuật, cú pháp lệnh/DNS, đối chiếu chặt với nguồn chính thức, kiểm tra khuyến cáo SHOULD/SHOULD NOT/deprecated và rà soát lỗi dịch máy/câu gượng theo chuẩn vietnamizer.",
		RevisionPrompt:           "Áp dụng skill vietnamizer (card technical-guide) và thực hiện chính xác mọi yêu cầu chỉnh sửa của biên tập viên. Giữ nguyên ảnh minh họa (/uploads/...) và cập nhật đầy đủ bảng Claims-to-Sources 3 cột kèm trích dẫn nguyên văn liên tục từ trang nguồn (KHÔNG ghép câu bằng dấu … và KHÔNG thêm markdown backtick trong ô trích dẫn).",
	}
}

type E2EStageRecord struct {
	Stage   string `json:"stage"`  // approve | research | draft | qa | auto_revise
	Label   string `json:"label"`
	Status  string `json:"status"` // pending | running | completed | needs_attention | failed | skipped
	Summary string `json:"summary,omitempty"`
}

type E2ERun struct {
	ID           uuid.UUID        `json:"id"`
	TopicID      uuid.UUID        `json:"topic_id"`
	ArticleID    *uuid.UUID       `json:"article_id,omitempty"`
	ProviderID   string           `json:"provider_id"`
	Status       string           `json:"status"` // running | completed | needs_attention | failed | canceled
	CurrentStage string           `json:"current_stage"`
	Stages       []E2EStageRecord `json:"stages"`
	LogOutput    string           `json:"log_output"`
	ErrorMessage string           `json:"error_message"`
	StartedAt    time.Time        `json:"started_at"`
	FinishedAt   *time.Time       `json:"finished_at,omitempty"`
	CreatedAt    time.Time        `json:"created_at"`
}

func (s *Service) GetLoopConfig(ctx context.Context) LoopConfig {
	def := DefaultLoopConfig()
	if s.pool == nil {
		return def
	}
	var cfg LoopConfig
	var maxRev, maxConc int16
	var stageTimeout int32
	err := s.pool.QueryRow(ctx, `
		SELECT auto_approve_topic, run_research, run_draft, run_qa,
		       auto_revise_on_qa_fail, max_qa_auto_revisions, allow_web_search_on_revision,
		       stage_timeout_minutes, max_concurrent_runs,
		       qa_provider_id, qa_model, enforce_cross_vendor_qa, auto_publish_noindex,
		       research_prompt, draft_prompt, qa_prompt, revision_prompt
		FROM cli_loop_config WHERE id = 1
	`).Scan(
		&cfg.AutoApproveTopic, &cfg.RunResearch, &cfg.RunDraft, &cfg.RunQA,
		&cfg.AutoReviseOnQAFail, &maxRev, &cfg.AllowWebSearchOnRevision,
		&stageTimeout, &maxConc,
		&cfg.QAProviderID, &cfg.QAModel, &cfg.EnforceCrossVendorQA, &cfg.AutoPublishNoIndex,
		&cfg.ResearchPrompt, &cfg.DraftPrompt, &cfg.QAPrompt, &cfg.RevisionPrompt,
	)
	if err != nil {
		return def
	}
	cfg.MaxQAAutoRevisions = int(maxRev)
	cfg.StageTimeoutMinutes = int(stageTimeout)
	if maxConc < 1 {
		maxConc = 3
	}
	cfg.MaxConcurrentRuns = int(maxConc)
	return cfg
}

func (s *Service) UpdateLoopConfig(ctx context.Context, cfg LoopConfig) (LoopConfig, error) {
	if cfg.MaxQAAutoRevisions < 0 {
		cfg.MaxQAAutoRevisions = 0
	}
	if cfg.MaxQAAutoRevisions > 2 {
		cfg.MaxQAAutoRevisions = 2
	}
	if cfg.StageTimeoutMinutes < 0 {
		cfg.StageTimeoutMinutes = 0
	}
	if cfg.MaxConcurrentRuns < 1 {
		cfg.MaxConcurrentRuns = 1
	}
	if cfg.MaxConcurrentRuns > 10 {
		cfg.MaxConcurrentRuns = 10
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO cli_loop_config (
			id, auto_approve_topic, run_research, run_draft, run_qa,
			auto_revise_on_qa_fail, max_qa_auto_revisions, allow_web_search_on_revision,
			stage_timeout_minutes, max_concurrent_runs,
			qa_provider_id, qa_model, enforce_cross_vendor_qa, auto_publish_noindex,
			research_prompt, draft_prompt, qa_prompt, revision_prompt, updated_at
		) VALUES (1,$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,NOW())
		ON CONFLICT (id) DO UPDATE SET
			auto_approve_topic = EXCLUDED.auto_approve_topic,
			run_research = EXCLUDED.run_research,
			run_draft = EXCLUDED.run_draft,
			run_qa = EXCLUDED.run_qa,
			auto_revise_on_qa_fail = EXCLUDED.auto_revise_on_qa_fail,
			max_qa_auto_revisions = EXCLUDED.max_qa_auto_revisions,
			allow_web_search_on_revision = EXCLUDED.allow_web_search_on_revision,
			stage_timeout_minutes = EXCLUDED.stage_timeout_minutes,
			max_concurrent_runs = EXCLUDED.max_concurrent_runs,
			qa_provider_id = EXCLUDED.qa_provider_id,
			qa_model = EXCLUDED.qa_model,
			enforce_cross_vendor_qa = EXCLUDED.enforce_cross_vendor_qa,
			auto_publish_noindex = EXCLUDED.auto_publish_noindex,
			research_prompt = EXCLUDED.research_prompt,
			draft_prompt = EXCLUDED.draft_prompt,
			qa_prompt = EXCLUDED.qa_prompt,
			revision_prompt = EXCLUDED.revision_prompt,
			updated_at = NOW()
	`,
		cfg.AutoApproveTopic, cfg.RunResearch, cfg.RunDraft, cfg.RunQA,
		cfg.AutoReviseOnQAFail, int16(cfg.MaxQAAutoRevisions), cfg.AllowWebSearchOnRevision,
		int32(cfg.StageTimeoutMinutes), int16(cfg.MaxConcurrentRuns),
		strings.TrimSpace(cfg.QAProviderID), strings.TrimSpace(cfg.QAModel),
		cfg.EnforceCrossVendorQA, cfg.AutoPublishNoIndex,
		strings.TrimSpace(cfg.ResearchPrompt), strings.TrimSpace(cfg.DraftPrompt),
		strings.TrimSpace(cfg.QAPrompt), strings.TrimSpace(cfg.RevisionPrompt),
	)
	if err != nil {
		return LoopConfig{}, err
	}
	return s.GetLoopConfig(ctx), nil
}

func (s *Service) resolveProviderForLoop(ctx context.Context, requestedID string) (ProviderSpec, string, error) {
	id := strings.ToLower(strings.TrimSpace(requestedID))
	if id == "" {
		cfg := s.GetSettings(ctx)
		id = cfg.DefaultCLIProvider
	}
	views, err := s.ListProviders(ctx)
	if err != nil {
		return ProviderSpec{}, "", err
	}
	if id != "" {
		for _, v := range views {
			if v.ID == id {
				if v.IsHTTPAPI() {
					if !v.Authenticated {
						return ProviderSpec{}, "", fmt.Errorf("chưa nhập API Key cho %s tại /admin/cli", v.DisplayName)
					}
					return v.ProviderSpec, "", nil
				}
				if !v.Installed {
					return ProviderSpec{}, "", fmt.Errorf("CLI %s chưa được cài đặt trên máy chủ", v.DisplayName)
				}
				return v.ProviderSpec, v.BinaryPath, nil
			}
		}
		return ProviderSpec{}, "", fmt.Errorf("không tìm thấy AI provider %q", id)
	}
	for _, v := range views {
		if v.Enabled && v.Installed && v.Authenticated {
			return v.ProviderSpec, v.BinaryPath, nil
		}
	}
	for _, v := range views {
		if v.Enabled && v.Installed && !v.IsHTTPAPI() {
			return v.ProviderSpec, v.BinaryPath, nil
		}
	}
	return ProviderSpec{}, "", errors.New("chưa có AI API hoặc AI CLI nào được kết nối — vào /admin/cli nhập API Key (OpenRouter / OpenAI / Google AI Studio / DeepSeek) hoặc đăng nhập CLI trước")
}

// runCLISync executes a single CLI or HTTP API invocation safely (respecting
// configurable parallel concurrency and timeout) and streams progress to logSink.
func (s *Service) runCLISync(
	ctx context.Context,
	spec ProviderSpec,
	binPath string,
	modelOverride string,
	prompt string,
	allowWebSearch bool,
	logSink *cappedLogBuffer,
	onFlush func(string),
) (string, error) {
	if spec.IsHTTPAPI() {
		return s.runHTTPAPISync(ctx, spec, modelOverride, prompt, allowWebSearch, logSink, onFlush)
	}

	release, err := s.acquireSlot(ctx, false)
	if err != nil {
		return "", err
	}
	defer release()

	absHome, err := EnsureCLIHome(s.cliHome)
	if err != nil {
		return "", err
	}
	if spec.ID == "gemini" && strings.TrimSpace(spec.SavedEnv["GEMINI_API_KEY"]) == "" && strings.TrimSpace(spec.SavedEnv["GOOGLE_API_KEY"]) == "" && strings.TrimSpace(os.Getenv("GEMINI_API_KEY")) == "" {
		_ = EnsureGeminiOAuthSettings(absHome)
	}
	if spec.ID == "antigravity" {
		useAPIKey := strings.TrimSpace(spec.SavedEnv["GEMINI_API_KEY"]) != ""
		_ = EnsureAntigravitySettings(absHome, useAPIKey)
	}
	workDir, err := os.MkdirTemp("", "qf-cli-loop-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(workDir)

	effectiveSpec := spec
	if !allowWebSearch {
		effectiveSpec.ExecArgs = stripWebSearchFlags(spec.ExecArgs)
	}

	cleanPrompt := prepareCLIPrompt(prompt)
	promptFile := filepath.Join(workDir, "prompt.md")
	outputFile := filepath.Join(workDir, "output.txt")
	if err := os.WriteFile(promptFile, []byte(cleanPrompt), 0o600); err != nil {
		return "", err
	}

	modelUsed := strings.TrimSpace(modelOverride)
	if modelUsed == "" {
		modelUsed = strings.TrimSpace(effectiveSpec.DefaultModel)
	}

	timeoutMins := s.GetLoopConfig(ctx).StageTimeoutMinutes
	var stageCtx context.Context
	var stageCancel context.CancelFunc
	if timeoutMins > 0 {
		stageCtx, stageCancel = context.WithTimeout(ctx, time.Duration(timeoutMins)*time.Minute)
	} else {
		stageCtx, stageCancel = context.WithCancel(ctx)
	}
	defer stageCancel()

	args := buildExecArgs(effectiveSpec, cleanPrompt, promptFile, outputFile, modelUsed)
	cmd := exec.CommandContext(stageCtx, binPath, args...)
	cmd.Dir = workDir
	cmd.Env = BuildCLIEnv(absHome, effectiveSpec.SavedEnv)
	if effectiveSpec.StdinPrompt {
		cmd.Stdin = strings.NewReader(cleanPrompt)
	}

	var stdoutBuf bytes.Buffer
	cmd.Stdout = &multiWriter{primary: &stdoutBuf, mirror: logSink, mirrorEnabled: effectiveSpec.OutputMode == "stdout"}
	cmd.Stderr = logSink

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("không khởi chạy được %s: %w", effectiveSpec.BinaryName, err)
	}

	doneFlush := make(chan struct{})
	go func() {
		ticker := time.NewTicker(1500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if onFlush != nil {
					onFlush(logSink.String())
				}
			case <-doneFlush:
				return
			}
		}
	}()

	waitErr := cmd.Wait()
	close(doneFlush)
	if onFlush != nil {
		onFlush(logSink.String())
	}
	if waitErr != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return "", context.Canceled
		}
		if timeoutMins > 0 && errors.Is(stageCtx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("bước CLI vượt quá thời gian chờ %d phút (có thể tăng hoặc để trống = không giới hạn tại /admin/cli)", timeoutMins)
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("quá thời gian chờ CLI (%s)", s.timeout)
		}
		return "", fmt.Errorf("CLI thoát với lỗi: %w", waitErr)
	}
	return ExtractOutput(effectiveSpec, stdoutBuf.String(), outputFile)
}

func stripWebSearchFlags(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "-c" && i+1 < len(args) && strings.Contains(args[i+1], "web_search") {
			i++
			continue
		}
		if args[i] == "--search" {
			continue
		}
		if args[i] == "--allowedTools" && i+1 < len(args) && strings.Contains(args[i+1], "WebSearch") {
			i++
			continue
		}
		out = append(out, args[i])
	}
	return out
}

// --- 1-Click E2E Orchestrator ---

func (s *Service) StartE2ERun(ctx context.Context, topicID uuid.UUID, providerID, modelOverride string, sourceURLs []string, createdBy pgtype.UUID) (E2ERun, error) {
	if s.factory == nil || s.importer == nil {
		return E2ERun{}, errors.New("handoff backend chưa được cấu hình")
	}
	spec, binPath, err := s.resolveProviderForLoop(ctx, providerID)
	if err != nil {
		return E2ERun{}, err
	}
	cfg := s.GetLoopConfig(ctx)

	stages := []E2EStageRecord{
		{Stage: "approve", Label: "1. Duyệt chủ đề", Status: "pending"},
		{Stage: "research", Label: "2. AI tự tìm tài liệu & Nghiên cứu", Status: pendingOrSkipped(cfg.RunResearch)},
		{Stage: "draft", Label: "3. AI viết bản nháp tiếng Việt", Status: pendingOrSkipped(cfg.RunDraft)},
		{Stage: "qa", Label: "4. Kiểm định chất lượng (QA)", Status: pendingOrSkipped(cfg.RunQA)},
	}
	if cfg.AutoReviseOnQAFail && cfg.MaxQAAutoRevisions > 0 {
		stages = append(stages, E2EStageRecord{
			Stage:  "auto_revise",
			Label:  "5. Tự sửa nếu QA chưa đạt",
			Status: "pending",
		})
	}
	stagesJSON, _ := json.Marshal(stages)

	effectiveModel := strings.TrimSpace(modelOverride)
	if effectiveModel == "" {
		effectiveModel = strings.TrimSpace(spec.DefaultModel)
	}
	modelLabel := ""
	if effectiveModel != "" {
		modelLabel = fmt.Sprintf(" · model %s", effectiveModel)
	}
	initLog := fmt.Sprintf("▶ Bắt đầu chạy trọn gói E2E bằng %s%s...\n", spec.DisplayName, modelLabel)
	queuedLog := fmt.Sprintf("⏳ Đang xếp hàng chờ lượt chạy bằng %s%s (tối đa %d luồng song song)...\n", spec.DisplayName, modelLabel, s.effectiveParallelLimit(ctx, spec.IsHTTPAPI()))

	runID := uuid.New()
	var run E2ERun
	var rawStages []byte
	err = s.pool.QueryRow(ctx, `
		INSERT INTO e2e_runs (id, topic_id, provider_id, status, current_stage, stages_json, log_output, created_by)
		VALUES ($1, $2, $3, 'queued', 'approve', $4, $5, $6)
		RETURNING id, topic_id, article_id, provider_id, status, current_stage, stages_json, log_output, error_message, started_at, finished_at, created_at
	`, runID, topicID, spec.ID, stagesJSON, queuedLog, createdBy).Scan(
		&run.ID, &run.TopicID, &run.ArticleID, &run.ProviderID, &run.Status,
		&run.CurrentStage, &rawStages, &run.LogOutput, &run.ErrorMessage,
		&run.StartedAt, &run.FinishedAt, &run.CreatedAt,
	)
	if err != nil {
		return E2ERun{}, err
	}
	_ = json.Unmarshal(rawStages, &run.Stages)

	// Unlimited outer E2E context; per-stage timeout is governed by cfg.StageTimeoutMinutes (0 = unlimited).
	e2eCtx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.activeE2E[runID] = cancel
	s.mu.Unlock()

	go s.executeE2E(e2eCtx, cancel, runID, topicID, spec, binPath, modelOverride, sourceURLs, cfg, stages, "approve", nil, initLog, createdBy)
	return run, nil
}

func e2eStageRank(stage string) int {
	switch stage {
	case "approve":
		return 1
	case "research":
		return 2
	case "draft":
		return 3
	case "qa", "auto_revise":
		return 4
	default:
		return 1
	}
}

func e2eStageDisplayName(stage string) string {
	switch stage {
	case "approve":
		return "1. Duyệt chủ đề"
	case "research":
		return "2. Nghiên cứu"
	case "draft":
		return "3. Viết bản nháp"
	case "qa", "auto_revise":
		return "4. Kiểm định QA"
	default:
		return stage
	}
}

// ResumeE2ERun creates a new E2E run continuing from the first uncompleted stage
// of a failed, canceled, or needs_attention E2E run — preserving completed stages
// and any already-generated article so tokens and time are not wasted.
func (s *Service) ResumeE2ERun(ctx context.Context, prevRunID uuid.UUID, providerID, modelOverride string, sourceURLs []string, createdBy pgtype.UUID) (E2ERun, error) {
	if s.factory == nil || s.importer == nil {
		return E2ERun{}, errors.New("handoff backend chưa được cấu hình")
	}
	prev, err := s.GetE2ERun(ctx, prevRunID)
	if err != nil {
		return E2ERun{}, fmt.Errorf("không tìm thấy phiên E2E cần chạy lại: %w", err)
	}
	if prev.Status == "running" || prev.Status == "queued" {
		return E2ERun{}, errors.New("phiên E2E này đang chạy hoặc đang trong hàng đợi")
	}
	if prev.Status == "completed" {
		return E2ERun{}, errors.New("phiên E2E này đã hoàn tất")
	}

	spec, binPath, err := s.resolveProviderForLoop(ctx, providerID)
	if err != nil {
		return E2ERun{}, err
	}
	cfg := s.GetLoopConfig(ctx)

	// Identify the first stage that did not succeed.
	resumeFrom := prev.CurrentStage
	for _, st := range prev.Stages {
		if st.Status != "completed" && st.Status != "skipped" {
			resumeFrom = st.Stage
			break
		}
	}
	if resumeFrom == "auto_revise" {
		resumeFrom = "qa"
	}
	if e2eStageRank(resumeFrom) < 1 {
		resumeFrom = "approve"
	}

	// Ensure article_id is available when resuming at QA.
	var carryArticleID *uuid.UUID
	if prev.ArticleID != nil {
		idCopy := *prev.ArticleID
		carryArticleID = &idCopy
	}
	if e2eStageRank(resumeFrom) >= e2eStageRank("qa") && carryArticleID == nil {
		var latestID uuid.UUID
		if err := s.pool.QueryRow(ctx, `SELECT id FROM articles WHERE topic_id = $1 ORDER BY updated_at DESC LIMIT 1`, prev.TopicID).Scan(&latestID); err == nil {
			carryArticleID = &latestID
		} else {
			resumeFrom = "draft"
		}
	}

	prevStageMap := make(map[string]E2EStageRecord, len(prev.Stages))
	for _, st := range prev.Stages {
		prevStageMap[st.Stage] = st
	}

	resumeRank := e2eStageRank(resumeFrom)
	buildStage := func(stage, label string, enabled bool) E2EStageRecord {
		if e2eStageRank(stage) < resumeRank {
			if old, ok := prevStageMap[stage]; ok && old.Status == "completed" {
				return E2EStageRecord{Stage: stage, Label: label, Status: "completed", Summary: old.Summary}
			}
			return E2EStageRecord{Stage: stage, Label: label, Status: "completed", Summary: "Đã hoàn tất trước đó"}
		}
		return E2EStageRecord{Stage: stage, Label: label, Status: pendingOrSkipped(enabled)}
	}

	stages := []E2EStageRecord{
		buildStage("approve", "1. Duyệt chủ đề", true),
		buildStage("research", "2. AI tự tìm tài liệu & Nghiên cứu", cfg.RunResearch),
		buildStage("draft", "3. AI viết bản nháp tiếng Việt", cfg.RunDraft),
		buildStage("qa", "4. Kiểm định chất lượng (QA)", cfg.RunQA),
	}
	if cfg.AutoReviseOnQAFail && cfg.MaxQAAutoRevisions > 0 {
		stages = append(stages, E2EStageRecord{
			Stage:  "auto_revise",
			Label:  "5. Tự sửa nếu QA chưa đạt",
			Status: "pending",
		})
	}
	stagesJSON, _ := json.Marshal(stages)

	effectiveModel := strings.TrimSpace(modelOverride)
	if effectiveModel == "" {
		effectiveModel = strings.TrimSpace(spec.DefaultModel)
	}
	modelLabel := ""
	if effectiveModel != "" {
		modelLabel = fmt.Sprintf(" · model %s", effectiveModel)
	}
	initLog := fmt.Sprintf("↻ Tiếp tục chạy lại E2E từ bước %s bằng %s%s (giữ nguyên các bước đã hoàn tất trước đó)...\n", e2eStageDisplayName(resumeFrom), spec.DisplayName, modelLabel)
	queuedLog := fmt.Sprintf("⏳ Đang xếp hàng chạy lại từ bước %s bằng %s%s (tối đa %d luồng song song)...\n", e2eStageDisplayName(resumeFrom), spec.DisplayName, modelLabel, s.effectiveParallelLimit(ctx, spec.IsHTTPAPI()))

	runID := uuid.New()
	var run E2ERun
	var rawStages []byte
	err = s.pool.QueryRow(ctx, `
		INSERT INTO e2e_runs (id, topic_id, article_id, provider_id, status, current_stage, stages_json, log_output, created_by)
		VALUES ($1, $2, $3, $4, 'queued', $5, $6, $7, $8)
		RETURNING id, topic_id, article_id, provider_id, status, current_stage, stages_json, log_output, error_message, started_at, finished_at, created_at
	`, runID, prev.TopicID, carryArticleID, spec.ID, resumeFrom, stagesJSON, queuedLog, createdBy).Scan(
		&run.ID, &run.TopicID, &run.ArticleID, &run.ProviderID, &run.Status,
		&run.CurrentStage, &rawStages, &run.LogOutput, &run.ErrorMessage,
		&run.StartedAt, &run.FinishedAt, &run.CreatedAt,
	)
	if err != nil {
		return E2ERun{}, err
	}
	_ = json.Unmarshal(rawStages, &run.Stages)

	e2eCtx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.activeE2E[runID] = cancel
	s.mu.Unlock()

	go s.executeE2E(e2eCtx, cancel, runID, prev.TopicID, spec, binPath, modelOverride, sourceURLs, cfg, stages, resumeFrom, carryArticleID, initLog, createdBy)
	return run, nil
}

func (s *Service) executeE2E(
	ctx context.Context,
	cancel context.CancelFunc,
	runID uuid.UUID,
	topicID uuid.UUID,
	spec ProviderSpec,
	binPath string,
	modelOverride string,
	sourceURLs []string,
	cfg LoopConfig,
	stages []E2EStageRecord,
	startStage string,
	initialArticleID *uuid.UUID,
	initLog string,
	createdBy pgtype.UUID,
) {
	defer func() {
		cancel()
		s.mu.Lock()
		delete(s.activeE2E, runID)
		s.mu.Unlock()
	}()

	// Wait in strict FIFO E2E queue until a parallel slot is free (e.g. 3 running, 7 queued).
	releaseE2E, qErr := s.acquireE2ESlot(ctx, runID, spec.IsHTTPAPI())
	if qErr != nil {
		_, _ = s.pool.Exec(context.Background(), `
			UPDATE e2e_runs
			SET status = 'canceled', error_message = 'Đã hủy khi đang chờ trong hàng đợi', finished_at = NOW()
			WHERE id = $1
		`, runID)
		return
	}
	defer releaseE2E()

	logSink := &cappedLogBuffer{maxBytes: maxRunLogBytes}
	if strings.TrimSpace(initLog) != "" {
		logSink.WriteString(initLog)
	} else {
		logSink.WriteString(fmt.Sprintf("▶ Bắt đầu chạy trọn gói E2E bằng %s...\n", spec.DisplayName))
	}

	_, _ = s.pool.Exec(context.Background(), `
		UPDATE e2e_runs SET status = 'running', started_at = NOW(), log_output = $2 WHERE id = $1
	`, runID, logSink.String())

	startRank := e2eStageRank(startStage)
	articleID := initialArticleID
	updateStage := func(stageName, status, summary string) {
		for i := range stages {
			if stages[i].Stage == stageName {
				stages[i].Status = status
				if summary != "" {
					stages[i].Summary = summary
				}
			}
		}
		sb, _ := json.Marshal(stages)
		_, _ = s.pool.Exec(context.Background(), `
			UPDATE e2e_runs SET current_stage = $2, stages_json = $3, log_output = $4, article_id = COALESCE($5, article_id)
			WHERE id = $1
		`, runID, stageName, sb, logSink.String(), articleID)
	}

	failE2E := func(stageName, runStatus, msg string) {
		updateStage(stageName, runStatus, msg)
		logSink.WriteString("\n" + msg + "\n")
		sb, _ := json.Marshal(stages)
		_, _ = s.pool.Exec(context.Background(), `
			UPDATE e2e_runs
			SET status = $2, current_stage = $3, stages_json = $4, log_output = $5, error_message = $6, article_id = COALESCE($7, article_id), finished_at = NOW()
			WHERE id = $1
		`, runID, runStatus, stageName, sb, logSink.String(), msg, articleID)
	}

	flushLogs := func(text string) {
		_, _ = s.pool.Exec(context.Background(), `UPDATE e2e_runs SET log_output = $2 WHERE id = $1`, runID, text)
	}

	// Stage 1: Approve topic if needed
	if startRank <= e2eStageRank("approve") {
		updateStage("approve", "running", "Kiểm tra trạng thái chủ đề")
		var topicStatus, origQ, canonVI string
		if err := s.pool.QueryRow(ctx, `SELECT status, original_question, canonical_query_vi FROM topics WHERE id = $1`, topicID).Scan(&topicStatus, &origQ, &canonVI); err != nil {
			failE2E("approve", "failed", "Không tìm thấy chủ đề: "+err.Error())
			return
		}
		if ymyl := scoring.CheckYMYLSafe(origQ, canonVI); !ymyl.Passed {
			failE2E("approve", "needs_attention", "Chủ đề bị chặn tự động theo chính sách YMYL: "+ymyl.Reason)
			return
		}
		if topicStatus != "approved" {
			if !cfg.AutoApproveTopic {
				failE2E("approve", "needs_attention", "Chủ đề chưa được duyệt (auto_approve_topic đang TẮT).")
				return
			}
			if _, err := s.pool.Exec(ctx, `UPDATE topics SET status = 'approved', updated_at = NOW() WHERE id = $1`, topicID); err != nil {
				failE2E("approve", "failed", "Không thể tự duyệt chủ đề: "+err.Error())
				return
			}
			logSink.WriteString("✓ Đã tự động duyệt chủ đề.\n")
		}
		updateStage("approve", "completed", "Đã duyệt")
	}

	// Stage 2: Research (with live web search!)
	if cfg.RunResearch && startRank <= e2eStageRank("research") {
		updateStage("research", "running", "Đang tạo gói nghiên cứu & gọi AI tìm tài liệu chính thức")
		logSink.WriteString("\n── Bước 2: AI tự tìm tài liệu chính thức & Nghiên cứu ──\n")
		job, err := s.factory.CreateResearchJobForTopic(ctx, topicID, sourceURLs, createdBy)
		if err != nil {
			failE2E("research", "failed", "Không tạo được gói Nghiên cứu: "+err.Error())
			return
		}
		res, err := s.runJobWithRetry(ctx, "Nghiên cứu", job.ID, job.PromptPackMarkdown, true, spec, binPath, modelOverride, createdBy, logSink, flushLogs)
		if err != nil {
			var naErr *handoff.NeedsAttentionError
			if errors.As(err, &naErr) {
				failE2E("research", "needs_attention", naErr.Error())
				return
			}
			st := "failed"
			if errors.Is(err, context.Canceled) {
				st = "canceled"
			}
			failE2E("research", st, "Lỗi bước Nghiên cứu: "+err.Error())
			return
		}
		logSink.WriteString(fmt.Sprintf("✓ Nghiên cứu xong (%v nguồn, %v luận điểm).\n", res.Summary["verified_sources"], res.Summary["claims_count"]))
		updateStage("research", "completed", fmt.Sprintf("%v nguồn · %v luận điểm", res.Summary["verified_sources"], res.Summary["claims_count"]))
	}

	// Stage 3: Draft
	if cfg.RunDraft && startRank <= e2eStageRank("draft") {
		updateStage("draft", "running", "Đang viết bản nháp tiếng Việt từ báo cáo nghiên cứu")
		logSink.WriteString("\n── Bước 3: AI viết bản nháp tiếng Việt ──\n")
		job, err := s.factory.CreateJobForTopic(ctx, handoff.StepDraft, topicID, createdBy)
		if err != nil {
			failE2E("draft", "failed", "Không tạo được gói Viết bài: "+err.Error())
			return
		}
		res, err := s.runJobWithRetry(ctx, "Viết bài", job.ID, job.PromptPackMarkdown, false, spec, binPath, modelOverride, createdBy, logSink, flushLogs)
		if err != nil {
			var naErr *handoff.NeedsAttentionError
			if errors.As(err, &naErr) {
				failE2E("draft", "needs_attention", naErr.Error())
				return
			}
			st := "failed"
			if errors.Is(err, context.Canceled) {
				st = "canceled"
			}
			failE2E("draft", st, "Lỗi bước Viết bài: "+err.Error())
			return
		}
		if aidStr, ok := res.Summary["article_id"].(string); ok {
			if parsedID, pErr := uuid.Parse(aidStr); pErr == nil {
				articleID = &parsedID
			}
		}
		if articleID == nil {
			var latestID uuid.UUID
			if err := s.pool.QueryRow(ctx, `SELECT id FROM articles WHERE topic_id = $1 ORDER BY updated_at DESC LIMIT 1`, topicID).Scan(&latestID); err == nil {
				articleID = &latestID
			}
		}
		logSink.WriteString("✓ Đã tạo xong bản nháp tiếng Việt.\n")
		if articleID != nil {
			effDraftModel := strings.TrimSpace(modelOverride)
			if effDraftModel == "" {
				effDraftModel = strings.TrimSpace(spec.DefaultModel)
			}
			_, _ = s.pool.Exec(ctx, `UPDATE articles SET draft_provider = $2, draft_model = $3 WHERE id = $1`, *articleID, spec.ID, effDraftModel)
		}
		if articleID != nil && s.mediaSvc != nil {
			if _, _, stepsCount, dErr := s.GenerateAndInsertDiagram(ctx, *articleID, createdBy); dErr == nil {
				logSink.WriteString(fmt.Sprintf("✓ Đã tự động tạo và chèn ảnh sơ đồ hướng dẫn (%d bước).\n", stepsCount))
			}
		}
		updateStage("draft", "completed", "Đã tạo bản nháp & sơ đồ")
	}

	// Stage 4: Cross-Vendor QA + Claim-Level Quote Verification + Recommendation Check + Auto-Publish NoIndex
	if cfg.RunQA && articleID != nil {
		effDraftModel := strings.TrimSpace(modelOverride)
		if effDraftModel == "" {
			effDraftModel = strings.TrimSpace(spec.DefaultModel)
		}
		runQAOnce := func() (UpgradedQAResult, error) {
			updateStage("qa", "running", "QA chéo hãng · đối chiếu quote nguyên văn · kiểm tra khuyến nghị nguồn")
			logSink.WriteString("\n── Bước 4: Kiểm định QA nâng cao (Chéo hãng + Quote + Khuyến nghị) ──\n")
			return s.RunUpgradedQAForArticle(ctx, *articleID, spec.ID, effDraftModel, "", "", createdBy, logSink, flushLogs)
		}

		qaRes, err := runQAOnce()
		if err != nil {
			var naErr *handoff.NeedsAttentionError
			if errors.As(err, &naErr) {
				failE2E("qa", "needs_attention", naErr.Error())
				return
			}
			st := "failed"
			if errors.Is(err, context.Canceled) {
				st = "canceled"
			}
			failE2E("qa", st, "Lỗi bước QA: "+err.Error())
			return
		}
		passed := qaRes.Passed
		score := qaRes.QualityScore
		revReq := qaRes.RevisionRequest
		qaSummary := fmt.Sprintf("QA %s (%s): %d/100 · Quote %d/%d · Cờ lỗi: %d", qaRes.QAProvider, qaRes.QAVendor, score, qaRes.VerifiedClaimsCount, qaRes.TotalClaimsCount, qaRes.BlockingFlagsCount)
		updateStage("qa", "completed", qaSummary)
		logSink.WriteString(fmt.Sprintf("✓ %s (passed=%v, index_status=%s).\n", qaSummary, passed, qaRes.IndexStatus))

		if cfg.AutoReviseOnQAFail && cfg.MaxQAAutoRevisions > 0 {
			if passed {
				updateStage("auto_revise", "skipped", "QA đã đạt ngay lần đầu")
			} else {
				for attempt := 1; attempt <= cfg.MaxQAAutoRevisions && !passed; attempt++ {
					updateStage("auto_revise", "running", fmt.Sprintf("Tự sửa lần %d theo góp ý QA & cờ khuyến nghị", attempt))
					logSink.WriteString(fmt.Sprintf("\n── Bước 5: Tự sửa bài theo QA (lần %d) ──\n", attempt))
					instr := revReq
					if strings.TrimSpace(instr) == "" {
						instr = "Sửa các điểm chưa đạt theo kiểm định QA, bổ sung trích dẫn nguyên văn khớp nguồn và xử lý toàn bộ cờ khuyến nghị."
					}
					if _, rErr := s.reviseArticleSync(ctx, *articleID, instr, spec, binPath, modelOverride, cfg.AllowWebSearchOnRevision, logSink, flushLogs); rErr != nil {
						var naErr *handoff.NeedsAttentionError
						if errors.As(rErr, &naErr) {
							failE2E("auto_revise", "needs_attention", naErr.Error())
							return
						}
						failE2E("auto_revise", "failed", "Lỗi tự sửa theo QA: "+rErr.Error())
						return
					}
					qaRes, err = runQAOnce()
					if err != nil {
						failE2E("qa", "failed", "Lỗi QA lại sau tự sửa: "+err.Error())
						return
					}
					passed = qaRes.Passed
					score = qaRes.QualityScore
					revReq = qaRes.RevisionRequest
					updateStage("qa", "completed", fmt.Sprintf("QA sau sửa: %d/100 · Quote %d/%d · Cờ lỗi: %d", score, qaRes.VerifiedClaimsCount, qaRes.TotalClaimsCount, qaRes.BlockingFlagsCount))
				}
				updateStage("auto_revise", "completed", "Đã tự sửa theo góp ý QA")
			}
		}
	}

	logSink.WriteString("\n✓ HOÀN TẤT TOÀN BỘ VÒNG LẶP! Bài viết đã sẵn sàng tại mục Bài viết & Duyệt.\n")
	sb, _ := json.Marshal(stages)
	_, _ = s.pool.Exec(context.Background(), `
		UPDATE e2e_runs
		SET status = 'completed', current_stage = 'done', stages_json = $2, log_output = $3, error_message = '', article_id = COALESCE($4, article_id), finished_at = NOW()
		WHERE id = $1
	`, runID, sb, logSink.String(), articleID)
}

func appendValidationRetryPrompt(basePrompt, errMsg string) string {
	return basePrompt + "\n\n## CẢNH BÁO SỬA LỖI ĐỊNH DẠNG (Lần thử lại tự động)\n\n" +
		"Lần xuất kết quả ngay trước đó bị hệ thống từ chối do lỗi kiểm định định dạng sau:\n" +
		"- " + strings.TrimSpace(errMsg) + "\n\n" +
		"Hãy khắc phục **chính xác** lỗi trên và CHỈ trả về đúng cấu trúc đầu ra bắt buộc (không kèm lời giải thích ngoài lề).\n"
}

// runJobWithRetry runs a handoff stage through the CLI and imports its output,
// automatically retrying once on transient CLI/timeout failures or output
// ValidationErrors (feeding the exact validation error back to the AI).
// User cancellations and NeedsAttentionError (insufficient_data / blocked) are
// never retried.
func (s *Service) runJobWithRetry(
	ctx context.Context,
	stageLabel string,
	jobID uuid.UUID,
	basePrompt string,
	enableWebSearch bool,
	spec ProviderSpec,
	binPath string,
	modelOverride string,
	createdBy pgtype.UUID,
	logSink *cappedLogBuffer,
	flushLogs func(string),
) (handoff.ImportResult, error) {
	const maxAttempts = 2
	prompt := basePrompt
	var lastErr error

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if attempt > 1 {
			flushLogs(logSink.String())
		}
		out, err := s.runCLISync(ctx, spec, binPath, modelOverride, prompt, enableWebSearch, logSink, flushLogs)
		if err != nil {
			lastErr = err
			if errors.Is(err, context.Canceled) || ctx.Err() != nil || attempt == maxAttempts {
				return handoff.ImportResult{}, err
			}
			logSink.WriteString(fmt.Sprintf("\n↻ Bước %s gặp lỗi tạm thời (%v) — tự động thử lại lần %d/%d...\n", stageLabel, err, attempt+1, maxAttempts))
			continue
		}

		res, err := s.importer.ImportResult(ctx, jobID, out, createdBy)
		if err == nil {
			return res, nil
		}
		lastErr = err

		var naErr *handoff.NeedsAttentionError
		if errors.As(err, &naErr) || attempt == maxAttempts {
			return handoff.ImportResult{}, err
		}

		logSink.WriteString(fmt.Sprintf("\n↻ Kết quả bước %s chưa đúng định dạng (%v) — tự động yêu cầu AI sửa lại (lần %d/%d)...\n", stageLabel, err, attempt+1, maxAttempts))
		prompt = appendValidationRetryPrompt(basePrompt, err.Error())
	}
	return handoff.ImportResult{}, lastErr
}

func (s *Service) GetE2ERun(ctx context.Context, runID uuid.UUID) (E2ERun, error) {
	var run E2ERun
	var rawStages []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, topic_id, article_id, provider_id, status, current_stage, stages_json, log_output, error_message, started_at, finished_at, created_at
		FROM e2e_runs WHERE id = $1
	`, runID).Scan(
		&run.ID, &run.TopicID, &run.ArticleID, &run.ProviderID, &run.Status,
		&run.CurrentStage, &rawStages, &run.LogOutput, &run.ErrorMessage,
		&run.StartedAt, &run.FinishedAt, &run.CreatedAt,
	)
	if err == nil {
		_ = json.Unmarshal(rawStages, &run.Stages)
	}
	return run, err
}

func (s *Service) ListTopicE2ERuns(ctx context.Context, topicID uuid.UUID) ([]E2ERun, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, topic_id, article_id, provider_id, status, current_stage, stages_json, log_output, error_message, started_at, finished_at, created_at
		FROM e2e_runs WHERE topic_id = $1 ORDER BY created_at DESC LIMIT 5
	`, topicID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]E2ERun, 0)
	for rows.Next() {
		var run E2ERun
		var rawStages []byte
		if err := rows.Scan(
			&run.ID, &run.TopicID, &run.ArticleID, &run.ProviderID, &run.Status,
			&run.CurrentStage, &rawStages, &run.LogOutput, &run.ErrorMessage,
			&run.StartedAt, &run.FinishedAt, &run.CreatedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(rawStages, &run.Stages)
		out = append(out, run)
	}
	return out, rows.Err()
}

func (s *Service) CancelE2ERun(ctx context.Context, runID uuid.UUID) error {
	s.mu.Lock()
	cancel, ok := s.activeE2E[runID]
	s.mu.Unlock()
	if ok && cancel != nil {
		cancel()
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE e2e_runs SET status = 'canceled', error_message = 'Đã hủy', finished_at = NOW()
		WHERE id = $1 AND status IN ('queued', 'running')
	`, runID)
	return err
}

// --- In-Article AI Revision Loop ---

func (s *Service) StartArticleRevision(
	ctx context.Context,
	articleID uuid.UUID,
	instruction string,
	providerID string,
	modelOverride string,
	allowWebSearch *bool,
	createdBy pgtype.UUID,
) (CLIRun, error) {
	instruction = strings.TrimSpace(instruction)
	if instruction == "" {
		return CLIRun{}, errors.New("vui lòng nhập yêu cầu chỉnh sửa cho AI")
	}
	spec, binPath, err := s.resolveProviderForLoop(ctx, providerID)
	if err != nil {
		return CLIRun{}, err
	}
	cfg := s.GetLoopConfig(ctx)
	useWebSearch := cfg.AllowWebSearchOnRevision
	if allowWebSearch != nil {
		useWebSearch = *allowWebSearch
	}

	modelUsed := strings.TrimSpace(modelOverride)
	if modelUsed == "" {
		modelUsed = strings.TrimSpace(spec.DefaultModel)
	}
	cmdSummary := fmt.Sprintf("Sửa bài (%s)", spec.BinaryName)
	if modelUsed != "" {
		cmdSummary = fmt.Sprintf("Sửa bài (%s / %s)", spec.BinaryName, modelUsed)
	}

	runID := uuid.New()
	var run CLIRun
	err = s.pool.QueryRow(ctx, `
		INSERT INTO cli_runs (id, article_id, provider_id, model_used, status, command_summary, log_output, created_by)
		VALUES ($1, $2, $3, $4, 'queued', $5, $6, $7)
		RETURNING id, handoff_job_id, article_id, provider_id, model_used, status, command_summary, log_output, raw_output, error_message, started_at, finished_at, created_at
	`, runID, articleID, spec.ID, modelUsed, cmdSummary, "Đang gửi yêu cầu sửa bài tới AI...\n", createdBy).Scan(
		&run.ID, &run.HandoffJobID, &run.ArticleID, &run.ProviderID, &run.ModelUsed, &run.Status,
		&run.CommandSummary, &run.LogOutput, &run.RawOutput, &run.ErrorMessage,
		&run.StartedAt, &run.FinishedAt, &run.CreatedAt,
	)
	if err != nil {
		return CLIRun{}, err
	}

	var runCtx context.Context
	var cancel context.CancelFunc
	if cfg.StageTimeoutMinutes > 0 {
		runCtx, cancel = context.WithTimeout(context.Background(), time.Duration(cfg.StageTimeoutMinutes)*time.Minute)
	} else {
		runCtx, cancel = context.WithCancel(context.Background())
	}
	s.mu.Lock()
	s.activeRuns[runID] = cancel
	s.mu.Unlock()

	go func() {
		defer func() {
			cancel()
			s.mu.Lock()
			delete(s.activeRuns, runID)
			s.mu.Unlock()
		}()
		logSink := &cappedLogBuffer{maxBytes: maxRunLogBytes}
		logSink.WriteString(fmt.Sprintf("▶ %s đang chỉnh sửa bài viết theo góp ý của bạn...\n", spec.DisplayName))
		flush := func(text string) {
			_, _ = s.pool.Exec(context.Background(), `UPDATE cli_runs SET status = 'running', log_output = $2 WHERE id = $1`, runID, text)
		}
		flush(logSink.String())

		rawOut, rErr := s.reviseArticleSync(runCtx, articleID, instruction, spec, binPath, modelUsed, useWebSearch, logSink, flush)
		if rErr != nil {
			var naErr *handoff.NeedsAttentionError
			if errors.As(rErr, &naErr) {
				msg := naErr.Error()
				logSink.WriteString("⚠️ " + msg + "\n")
				s.markRunFailed(runID, "needs_attention", msg, logSink.String(), rawOut)
				return
			}
			st := "failed"
			if errors.Is(rErr, context.Canceled) {
				st = "canceled"
			}
			logSink.WriteString("✖ " + rErr.Error() + "\n")
			s.markRunFailed(runID, st, rErr.Error(), logSink.String(), rawOut)
			return
		}
		logSink.WriteString("✓ Đã cập nhật bài viết trực tiếp trong trình biên tập!\n")
		_, _ = s.pool.Exec(context.Background(), `
			UPDATE cli_runs SET status = 'completed', log_output = $2, raw_output = $3, error_message = '', finished_at = NOW()
			WHERE id = $1
		`, runID, logSink.String(), rawOut)
	}()

	return run, nil
}

func (s *Service) reviseArticleSync(
	ctx context.Context,
	articleID uuid.UUID,
	instruction string,
	spec ProviderSpec,
	binPath string,
	modelOverride string,
	allowWebSearch bool,
	logSink *cappedLogBuffer,
	flush func(string),
) (string, error) {
	var (
		slug, title, metaTitle, metaDesc, directAnswer, scopeLim, bodyMD string
		tags                                                             []string
		refsRaw                                                          []byte
		researchReportID                                                 uuid.UUID
	)
	err := s.pool.QueryRow(ctx, `
		SELECT slug, title, meta_title, meta_description, direct_answer, scope_limitations,
		       body_markdown, tags, references_json, research_report_id
		FROM articles WHERE id = $1
	`, articleID).Scan(
		&slug, &title, &metaTitle, &metaDesc, &directAnswer, &scopeLim,
		&bodyMD, &tags, &refsRaw, &researchReportID,
	)
	if err != nil {
		return "", fmt.Errorf("không tìm thấy bài viết: %w", err)
	}

	var existingRefs []ai.ReferenceItem
	_ = json.Unmarshal(refsRaw, &existingRefs)

	var researchSources []ai.ResearchSource
	var sourcesRaw []byte
	if err := s.pool.QueryRow(ctx, `SELECT sources_json FROM research_reports WHERE id = $1`, researchReportID).Scan(&sourcesRaw); err == nil {
		_ = json.Unmarshal(sourcesRaw, &researchSources)
	}

	allowedURLs := make([]string, 0, len(researchSources)+len(existingRefs))
	seen := map[string]bool{}
	for _, rs := range researchSources {
		if u := strings.TrimSpace(rs.URL); u != "" && !seen[u] {
			seen[u] = true
			allowedURLs = append(allowedURLs, u)
		}
	}
	for _, ref := range existingRefs {
		if u := strings.TrimSpace(ref.URL); u != "" && !seen[u] {
			seen[u] = true
			allowedURLs = append(allowedURLs, u)
		}
	}

	cfg := s.GetLoopConfig(ctx)
	revPrompt := buildRevisionPrompt(cfg.RevisionPrompt, instruction, allowWebSearch, slug, title, metaTitle, metaDesc, directAnswer, scopeLim, tags, bodyMD, researchSources, existingRefs)

	rawOut, err := s.runCLISync(ctx, spec, binPath, modelOverride, revPrompt, allowWebSearch, logSink, flush)
	if err != nil {
		return rawOut, err
	}

	parsed, err := handoff.ParseArticleRevisionMarkdown(rawOut, allowWebSearch, allowedURLs)
	if err != nil {
		return rawOut, err
	}

	// Preserve existing fields when omitted
	nextSlug := slug
	if parsed.Slug != "" {
		nextSlug = parsed.Slug
	}
	nextMetaTitle := metaTitle
	if parsed.MetaTitle != "" {
		nextMetaTitle = parsed.MetaTitle
	}
	nextMetaDesc := metaDesc
	if parsed.MetaDescription != "" {
		nextMetaDesc = parsed.MetaDescription
	}
	nextScope := scopeLim
	if parsed.ScopeLimitations != "" {
		nextScope = parsed.ScopeLimitations
	}
	nextTags := tags
	if len(parsed.Tags) > 0 {
		nextTags = parsed.Tags
	}

	// Merge any newly cited official URLs into references_json
	refByURL := map[string]ai.ReferenceItem{}
	for _, r := range existingRefs {
		refByURL[strings.TrimSpace(r.URL)] = r
	}
	nowStr := time.Now().UTC().Format("02/01/2006")
	for _, u := range parsed.CitedURLs {
		if _, ok := refByURL[u]; !ok {
			titleForURL := u
			for _, rs := range researchSources {
				if strings.TrimSpace(rs.URL) == u && rs.Title != "" {
					titleForURL = rs.Title
					break
				}
			}
			refByURL[u] = ai.ReferenceItem{Title: titleForURL, URL: u, AccessedAt: nowStr}
		}
	}
	mergedRefs := make([]ai.ReferenceItem, 0, len(refByURL))
	for _, r := range refByURL {
		mergedRefs = append(mergedRefs, r)
	}
	mergedRefsBytes, _ := json.Marshal(mergedRefs)

	_, err = s.pool.Exec(ctx, `
		UPDATE articles
		SET slug = $2,
		    title = $3,
		    meta_title = $4,
		    meta_description = $5,
		    direct_answer = $6,
		    scope_limitations = $7,
		    body_markdown = $8,
		    tags = $9,
		    references_json = $10,
		    revision_count = revision_count + 1,
		    updated_at = NOW()
		WHERE id = $1
	`, articleID, nextSlug, parsed.Title, nextMetaTitle, nextMetaDesc, parsed.DirectAnswer, nextScope, parsed.BodyMarkdown, nextTags, mergedRefsBytes)
	if err != nil {
		return rawOut, fmt.Errorf("không lưu được bản sửa vào DB: %w", err)
	}
	if len(parsed.ClaimsToSources) > 0 {
		claimEntries := make([]pipeline.ClaimEntry, 0, len(parsed.ClaimsToSources))
		for idx, c := range parsed.ClaimsToSources {
			claimEntries = append(claimEntries, pipeline.ClaimEntry{
				ID:        fmt.Sprintf("claim-%d", idx+1),
				Claim:     strings.TrimSpace(c.Claim),
				SourceURL: strings.TrimSpace(c.SourceURL),
				Quote:     strings.TrimSpace(c.Quote),
			})
		}
		if claimBytes, mErr := json.Marshal(claimEntries); mErr == nil {
			_, _ = s.pool.Exec(ctx, `UPDATE articles SET claim_map_json = $2 WHERE id = $1`, articleID, claimBytes)
		}
	}
	return rawOut, nil
}

func buildRevisionPrompt(
	baseRevisionPrompt, instruction string,
	allowWebSearch bool,
	slug, title, metaTitle, metaDesc, directAnswer, scopeLim string,
	tags []string,
	bodyMD string,
	sources []ai.ResearchSource,
	refs []ai.ReferenceItem,
) string {
	var b strings.Builder
	b.WriteString("# QueryForge Prompt Pack — Chỉnh sửa bài viết theo góp ý biên tập viên (`article_revision`)\n\n")
	b.WriteString("> **Yêu cầu đầu ra:** Chỉ trả về đúng toàn bộ bài viết sau khi sửa theo định dạng YAML front-matter + Markdown + bảng `## Claims-to-Sources` (không thêm lời giải thích ngoài lề). Nếu yêu cầu cần dữ liệu mới mà không có tài liệu chính thức đáng tin cậy để kiểm chứng, KHÔNG bịa đặt — hãy trả về JSON `{\"status\":\"insufficient_data\",\"reason\":\"...\",\"suggested_action\":\"...\"}`.\n\n")

	if strings.TrimSpace(baseRevisionPrompt) != "" {
		b.WriteString("## Nguyên tắc biên tập (Loop Config)\n\n" + strings.TrimSpace(baseRevisionPrompt) + "\n\n")
	}

	b.WriteString("## Yêu cầu chỉnh sửa từ biên tập viên (ƯU TIÊN CAO NHẤT)\n\n")
	b.WriteString(instruction + "\n\n")
	b.WriteString("- **Văn phong tiếng Việt:** Áp dụng skill `vietnamizer` (hồ sơ `enterprise-technical` / `technical-guide`) để câu chữ tự nhiên, gọn, hướng hành động, không dịch sát tiếng Anh.\n")

	if allowWebSearch {
		b.WriteString("- **Tìm kiếm web:** Được phép tra cứu thêm **tài liệu chính thức** nếu yêu cầu sửa cần bổ sung thông tin mới; ghi thêm URL chính thức đó vào bảng `## Claims-to-Sources`.\n\n")
	} else {
		b.WriteString("- **Nguồn dữ liệu:** Chỉ sử dụng thông tin từ các nguồn đã xác minh bên dưới, không thêm URL ngoài danh sách.\n\n")
	}

	b.WriteString("## Nguồn chính thức hiện có\n")
	seen := map[string]bool{}
	for _, s := range sources {
		if !seen[s.URL] {
			seen[s.URL] = true
			fmt.Fprintf(&b, "- %s (`%s`)\n", s.Title, s.URL)
		}
	}
	for _, r := range refs {
		if !seen[r.URL] {
			seen[r.URL] = true
			fmt.Fprintf(&b, "- %s (`%s`)\n", r.Title, r.URL)
		}
	}

	b.WriteString("\n## Bài viết hiện tại cần chỉnh sửa\n\n````markdown\n---\n")
	fmt.Fprintf(&b, "slug: %s\ntitle: %s\nmeta_title: %s\nmeta_description: %s\ndirect_answer: %s\nscope_limitations: %s\ntags: [%s]\n---\n\n%s\n````\n\n",
		slug, title, metaTitle, metaDesc, directAnswer, scopeLim, strings.Join(tags, ", "), bodyMD)

	b.WriteString("## Định dạng đầu ra BẮT BUỘC\n")
	b.WriteString("Trả về đầy đủ bài viết đã chỉnh sửa bắt đầu bằng `---` (YAML front-matter gồm `slug`, `title`, `meta_title`, `meta_description`, `direct_answer`, `scope_limitations`, `tags`), thân bài Markdown (giữ nguyên mọi ảnh `![...](/uploads/...)` hiện có trừ khi được yêu cầu xóa), và kết thúc bằng bảng 3 cột `## Claims-to-Sources` (`| Claim | Source URL | Supporting Quote |` — cột `Supporting Quote` PHẢI là trích dẫn nguyên văn copy chính xác từng chữ từ trang nguồn gốc).\n")
	return b.String()
}

func (s *Service) ListRunsForArticle(ctx context.Context, articleID uuid.UUID) ([]CLIRun, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, handoff_job_id, article_id, provider_id, model_used, status, command_summary,
		       log_output, raw_output, error_message, started_at, finished_at, created_at
		FROM cli_runs WHERE article_id = $1 ORDER BY created_at DESC LIMIT 10
	`, articleID)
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

// --- HTTP Handlers ---

func (s *Service) HandleGetLoopConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"config":   s.GetLoopConfig(r.Context()),
		"defaults": DefaultLoopConfig(),
	})
}

func (s *Service) HandleUpdateLoopConfig(w http.ResponseWriter, r *http.Request) {
	var body LoopConfig
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON không hợp lệ"})
		return
	}
	updated, err := s.UpdateLoopConfig(r.Context(), body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"config": updated})
}

func (s *Service) HandleStartE2ERun(w http.ResponseWriter, r *http.Request) {
	topicID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "topic id không hợp lệ"})
		return
	}
	var body struct {
		ProviderID string   `json:"provider_id"`
		Model      string   `json:"model"`
		SourceURLs []string `json:"source_urls"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	var createdBy pgtype.UUID
	if adm, ok := auth.FromContext(r.Context()); ok {
		createdBy = pgtype.UUID{Bytes: adm.ID, Valid: true}
	}
	run, err := s.StartE2ERun(r.Context(), topicID, body.ProviderID, body.Model, body.SourceURLs, createdBy)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"e2e_run": run})
}

func (s *Service) HandleGetE2ERun(w http.ResponseWriter, r *http.Request) {
	runID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "e2e run id không hợp lệ"})
		return
	}
	run, err := s.GetE2ERun(r.Context(), runID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "không tìm thấy e2e run"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"e2e_run": run})
}

func (s *Service) HandleListTopicE2ERuns(w http.ResponseWriter, r *http.Request) {
	topicID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "topic id không hợp lệ"})
		return
	}
	runs, err := s.ListTopicE2ERuns(r.Context(), topicID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"e2e_runs": runs})
}

func (s *Service) HandleCancelE2ERun(w http.ResponseWriter, r *http.Request) {
	runID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "e2e run id không hợp lệ"})
		return
	}
	if err := s.CancelE2ERun(r.Context(), runID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	run, _ := s.GetE2ERun(r.Context(), runID)
	writeJSON(w, http.StatusOK, map[string]any{"e2e_run": run})
}

func (s *Service) HandleResumeE2ERun(w http.ResponseWriter, r *http.Request) {
	runID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "e2e run id không hợp lệ"})
		return
	}
	var body struct {
		ProviderID string   `json:"provider_id"`
		Model      string   `json:"model"`
		SourceURLs []string `json:"source_urls"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	var createdBy pgtype.UUID
	if adm, ok := auth.FromContext(r.Context()); ok {
		createdBy = pgtype.UUID{Bytes: adm.ID, Valid: true}
	}
	run, err := s.ResumeE2ERun(r.Context(), runID, body.ProviderID, body.Model, body.SourceURLs, createdBy)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"e2e_run": run})
}

func (s *Service) HandleStartArticleRevision(w http.ResponseWriter, r *http.Request) {
	articleID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "article id không hợp lệ"})
		return
	}
	var body struct {
		Instruction    string `json:"instruction"`
		ProviderID     string `json:"provider_id"`
		Model          string `json:"model"`
		AllowWebSearch *bool  `json:"allow_web_search"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON không hợp lệ"})
		return
	}
	var createdBy pgtype.UUID
	if adm, ok := auth.FromContext(r.Context()); ok {
		createdBy = pgtype.UUID{Bytes: adm.ID, Valid: true}
	}
	run, err := s.StartArticleRevision(r.Context(), articleID, body.Instruction, body.ProviderID, body.Model, body.AllowWebSearch, createdBy)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"run": run})
}

func (s *Service) HandleListArticleRuns(w http.ResponseWriter, r *http.Request) {
	articleID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "article id không hợp lệ"})
		return
	}
	runs, err := s.ListRunsForArticle(r.Context(), articleID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func pendingOrSkipped(enabled bool) string {
	if enabled {
		return "pending"
	}
	return "skipped"
}

// GenerateAndInsertDiagram creates a crisp step-by-step editorial SVG diagram
// from an article's H2 sections, stores it via media.Service, and inserts or
// replaces the top diagram image inside articles.body_markdown.
func (s *Service) GenerateAndInsertDiagram(ctx context.Context, articleID uuid.UUID, uploadedBy pgtype.UUID) (sqlc.MediaAsset, string, int, error) {
	if s.mediaSvc == nil {
		return sqlc.MediaAsset{}, "", 0, errors.New("media service chưa được cấu hình")
	}
	var title, bodyMD string
	if err := s.pool.QueryRow(ctx, `SELECT title, body_markdown FROM articles WHERE id = $1`, articleID).Scan(&title, &bodyMD); err != nil {
		return sqlc.MediaAsset{}, "", 0, fmt.Errorf("không tìm thấy bài viết: %w", err)
	}
	steps := media.ExtractArticleSteps(bodyMD)
	if len(steps) == 0 {
		return sqlc.MediaAsset{}, "", 0, errors.New("bài viết chưa có các mục tiêu đề ## để tạo sơ đồ các bước")
	}
	svgBytes, w, h := media.RenderStepDiagramSVG(title, steps)
	alt := "Sơ đồ quy trình: " + strings.TrimSpace(title)
	caption := fmt.Sprintf("Tóm tắt %d bước thực hiện chính trong bài hướng dẫn", len(steps))

	asset, mdSnippet, err := s.mediaSvc.SaveGeneratedSVG(ctx, articleID, alt, caption, svgBytes, w, h, uploadedBy)
	if err != nil {
		return sqlc.MediaAsset{}, "", 0, err
	}

	updatedBody := upsertTopDiagramMarkdown(bodyMD, mdSnippet)
	if _, err := s.pool.Exec(ctx, `UPDATE articles SET body_markdown = $2, updated_at = NOW() WHERE id = $1`, articleID, updatedBody); err != nil {
		return sqlc.MediaAsset{}, "", 0, err
	}
	return asset, updatedBody, len(steps), nil
}

func upsertTopDiagramMarkdown(body, snippet string) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	filtered := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "![Sơ đồ quy trình:") {
			continue
		}
		filtered = append(filtered, line)
	}
	clean := strings.TrimSpace(strings.Join(filtered, "\n"))
	if clean == "" {
		return snippet + "\n"
	}
	return snippet + "\n\n" + clean
}

func (s *Service) HandleGenerateArticleDiagram(w http.ResponseWriter, r *http.Request) {
	articleID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "article id không hợp lệ"})
		return
	}
	var uploadedBy pgtype.UUID
	if adm, ok := auth.FromContext(r.Context()); ok {
		uploadedBy = pgtype.UUID{Bytes: adm.ID, Valid: true}
	}
	asset, updatedBody, stepsCount, err := s.GenerateAndInsertDiagram(r.Context(), articleID, uploadedBy)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"asset":         asset,
		"body_markdown": updatedBody,
		"steps_count":   stepsCount,
	})
}
