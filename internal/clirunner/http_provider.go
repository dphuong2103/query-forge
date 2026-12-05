package clirunner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type httpAPIResult struct {
	Text      string
	Model     string
	TokensIn  int
	TokensOut int
	CostUSD   float64
}

func (s *Service) resolveAPIKey(spec ProviderSpec) string {
	for _, key := range spec.TokenEnvKeys {
		if v := strings.TrimSpace(spec.SavedEnv[key]); v != "" {
			return v
		}
	}
	for _, key := range spec.TokenEnvKeys {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

func detectSkillStage(prompt string) string {
	head := prompt
	if len(head) > 600 {
		head = head[:600]
	}
	lower := strings.ToLower(head)
	switch {
	case strings.Contains(lower, "phân loại câu hỏi kỹ thuật"):
		return "classify"
	case strings.Contains(lower, "(`claim_extract`)") || strings.Contains(lower, "claim map extraction"):
		return "claim_extract"
	case strings.Contains(lower, "(`qa_recommendation`)") || strings.Contains(lower, "recommendation & deprecation audit"):
		return "qa_recommendation"
	case strings.Contains(lower, "(`research`)") || strings.Contains(lower, "nghiên cứu tài liệu chính thức"):
		return "research"
	case strings.Contains(lower, "(`draft`)") || strings.Contains(lower, "viết bản nháp bài viết"):
		return "draft"
	case strings.Contains(lower, "(`article_revision`)") || strings.Contains(lower, "chỉnh sửa bài viết theo góp ý"):
		return "revision"
	case strings.Contains(lower, "(`qa`)") || strings.Contains(lower, "kiểm định chất lượng qa"):
		return "qa"
	default:
		return "general"
	}
}

func readSkillFile(relPath string) string {
	srcDir := findSkillsSourceDir()
	if srcDir == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(srcDir, relPath))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func buildHTTPAPISystemPrompt(stage string) (string, []string) {
	if stage == "classify" {
		return "Bạn là bộ phân loại chuyên mục kỹ thuật. Chỉ trả về duy nhất JSON hợp lệ dạng {\"cluster_slug\":\"...\"}, không giải thích thêm.", nil
	}
	if stage == "claim_extract" {
		return "You are a strict technical fact-verification extractor. Output ONLY valid JSON matching the requested schema. Copy supporting quotes VERBATIM word-for-word from the provided source text without paraphrasing; leave quote empty if not literally supported.", nil
	}
	if stage == "qa_recommendation" {
		return "You are an independent cross-vendor technical auditor specializing in RFC 2119 (MUST/SHOULD/SHOULD NOT/MUST NOT), deprecation notices, and official vendor security/usage recommendations. Output ONLY valid JSON matching the requested schema.", nil
	}

	var b strings.Builder
	b.WriteString("Bạn là biên tập viên kỹ thuật cao cấp cho chuyên trang Hỏi Đúng Chỗ (hoidungcho.com).\n")
	b.WriteString("Nguyên tắc bắt buộc:\n")
	b.WriteString("- Chỉ trả về DUY NHẤT nội dung đúng theo định dạng yêu cầu trong prompt (JSON hoặc Markdown front-matter), không thêm lời chào hay giải thích ngoài lề.\n")
	b.WriteString("- Mọi con số, giới hạn kỹ thuật, tên menu/nút bấm và trích dẫn phải dựa trên tài liệu chính thức xác thực; nếu thiếu nguồn đáng tin cậy, trả về đúng JSON status=\"insufficient_data\".\n")

	type skillSpec struct {
		label string
		rel   string
	}
	var toLoad []skillSpec
	switch stage {
	case "research":
		toLoad = []skillSpec{
			{"technical-research", "technical-research/SKILL.md"},
		}
	case "draft", "revision":
		toLoad = []skillSpec{
			{"vi-editorial-draft", "vi-editorial-draft/SKILL.md"},
			{"vietnamizer/technical-guide", "vietnamizer/profiles/enterprise-technical/styles/technical-guide.md"},
			{"vietnamizer/enterprise-technical-rules", "vietnamizer/profiles/enterprise-technical/rules.md"},
		}
	case "qa":
		toLoad = []skillSpec{
			{"vietnamizer/technical-guide", "vietnamizer/profiles/enterprise-technical/styles/technical-guide.md"},
			{"vietnamizer/terminology-consistency", "vietnamizer/references/terminology-consistency.md"},
		}
	default:
		toLoad = []skillSpec{
			{"vietnamizer/technical-guide", "vietnamizer/profiles/enterprise-technical/styles/technical-guide.md"},
		}
	}

	loaded := make([]string, 0, len(toLoad))
	for _, sk := range toLoad {
		if content := readSkillFile(sk.rel); content != "" {
			loaded = append(loaded, sk.label)
			b.WriteString("\n--- SKILL: " + sk.label + " ---\n")
			b.WriteString(content)
			b.WriteString("\n")
		}
	}
	return b.String(), loaded
}

// runHTTPAPISync executes a prompt directly against an HTTP LLM API provider
// (OpenRouter, OpenAI API, Google AI Studio Gemini API, or DeepSeek API).
func (s *Service) runHTTPAPISync(
	ctx context.Context,
	spec ProviderSpec,
	modelOverride string,
	prompt string,
	allowWebSearch bool,
	logSink *cappedLogBuffer,
	onFlush func(string),
) (string, error) {
	apiKey := s.resolveAPIKey(spec)
	if apiKey == "" {
		keyHint := strings.Join(spec.TokenEnvKeys, " / ")
		return "", fmt.Errorf("chưa cấu hình %s cho %s — vui lòng vào /admin/cli nhập API Key", keyHint, spec.DisplayName)
	}

	model := strings.TrimSpace(modelOverride)
	if model == "" {
		model = strings.TrimSpace(spec.DefaultModel)
	}
	if model == "" {
		if avail := SuggestedModelsForProvider(ctx, "", spec); len(avail) > 0 {
			model = avail[0]
		}
	}
	if model == "" {
		return "", fmt.Errorf("chưa chọn model cho %s", spec.DisplayName)
	}

	// Acquire dynamic parallel execution slot (default 3 concurrent API calls).
	release, err := s.acquireSlot(ctx, true)
	if err != nil {
		return "", err
	}
	defer release()

	timeoutMins := s.GetLoopConfig(ctx).StageTimeoutMinutes
	var stageCtx context.Context
	var stageCancel context.CancelFunc
	if timeoutMins > 0 {
		stageCtx, stageCancel = context.WithTimeout(ctx, time.Duration(timeoutMins)*time.Minute)
	} else {
		stageCtx, stageCancel = context.WithCancel(ctx)
	}
	defer stageCancel()

	cleanPrompt := prepareCLIPrompt(prompt)
	stage := detectSkillStage(cleanPrompt)
	sysPrompt, loadedSkills := buildHTTPAPISystemPrompt(stage)

	searchTag := ""
	if allowWebSearch {
		searchTag = " · web search ON"
	}
	skillsTag := ""
	if len(loadedSkills) > 0 {
		skillsTag = " · skills: " + strings.Join(loadedSkills, ", ")
	}
	if logSink != nil {
		logSink.WriteString(fmt.Sprintf("▶ Gọi %s (model: %s%s%s)...\n", spec.DisplayName, model, searchTag, skillsTag))
		if onFlush != nil {
			onFlush(logSink.String())
		}
	}

	start := time.Now()
	client := &http.Client{} // context controls cancellation/timeout (unlimited if timeoutMins == 0)

	var res httpAPIResult
	switch spec.ID {
	case "openrouter":
		res, err = callOpenRouterAPI(stageCtx, client, spec.APIBaseURL, apiKey, model, sysPrompt, cleanPrompt, allowWebSearch)
	case "openai_api":
		if allowWebSearch {
			res, err = callOpenAIResponsesAPI(stageCtx, client, spec.APIBaseURL, apiKey, model, sysPrompt, cleanPrompt, true)
		} else {
			res, err = callOpenAIChatAPI(stageCtx, client, spec.APIBaseURL, apiKey, model, sysPrompt, cleanPrompt, nil)
		}
	case "gemini_api":
		res, err = callGeminiNativeAPI(stageCtx, client, spec.APIBaseURL, apiKey, model, sysPrompt, cleanPrompt, allowWebSearch)
	default:
		// deepseek_api or any OpenAI-compatible HTTP API provider
		res, err = callOpenAIChatAPI(stageCtx, client, spec.APIBaseURL, apiKey, model, sysPrompt, cleanPrompt, nil)
	}

	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return "", context.Canceled
		}
		if timeoutMins > 0 && errors.Is(stageCtx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("bước API vượt quá thời gian chờ %d phút (có thể tăng hoặc để trống = không giới hạn tại /admin/cli)", timeoutMins)
		}
		return "", err
	}

	if res.CostUSD <= 0 && (res.TokensIn > 0 || res.TokensOut > 0) {
		res.CostUSD = estimateAPICostUSD(spec.ID, model, res.TokensIn, res.TokensOut, allowWebSearch)
	}
	elapsed := time.Since(start).Round(100 * time.Millisecond)
	if logSink != nil {
		logSink.WriteString(fmt.Sprintf("✓ %s phản hồi sau %s (%d in / %d out tokens · ~$%.4f).\n",
			spec.DisplayName, elapsed, res.TokensIn, res.TokensOut, res.CostUSD))
		if onFlush != nil {
			onFlush(logSink.String())
		}
	}
	s.recordAPISpend(spec.ID, model, res.TokensIn, res.TokensOut, res.CostUSD)
	return strings.TrimSpace(res.Text), nil
}

func callOpenRouterAPI(ctx context.Context, client *http.Client, baseURL, apiKey, model, sysPrompt, userPrompt string, allowWebSearch bool) (httpAPIResult, error) {
	effectiveModel := model
	if allowWebSearch && !strings.HasSuffix(effectiveModel, ":online") && !strings.HasPrefix(strings.ToLower(effectiveModel), "perplexity/") {
		effectiveModel += ":online"
	}
	headers := map[string]string{
		"HTTP-Referer": "https://hoidungcho.com",
		"X-Title":      "Hoi Dung Cho (QueryForge)",
	}
	return callOpenAIChatAPI(ctx, client, baseURL, apiKey, effectiveModel, sysPrompt, userPrompt, headers)
}

func callOpenAIChatAPI(ctx context.Context, client *http.Client, baseURL, apiKey, model, sysPrompt, userPrompt string, extraHeaders map[string]string) (httpAPIResult, error) {
	endpoint := strings.TrimRight(baseURL, "/") + "/chat/completions"
	payload := map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": sysPrompt},
			{"role": "user", "content": userPrompt},
		},
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return httpAPIResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return httpAPIResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return httpAPIResult{}, fmt.Errorf("lỗi kết nối API: %w", err)
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return httpAPIResult{}, fmt.Errorf("lỗi đọc phản hồi API: %w", err)
	}
	if resp.StatusCode >= 400 {
		return httpAPIResult{}, fmt.Errorf("API trả lỗi HTTP %d: %s", resp.StatusCode, extractAPIErrorMessage(rawBody))
	}

	var parsed struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int     `json:"prompt_tokens"`
			CompletionTokens int     `json:"completion_tokens"`
			Cost             float64 `json:"cost"`
		} `json:"usage"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rawBody, &parsed); err != nil {
		return httpAPIResult{}, fmt.Errorf("phản hồi JSON API không hợp lệ: %w", err)
	}
	if parsed.Error != nil && strings.TrimSpace(parsed.Error.Message) != "" {
		return httpAPIResult{}, fmt.Errorf("API báo lỗi: %s", parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return httpAPIResult{}, errors.New("API trả về nội dung rỗng")
	}
	return httpAPIResult{
		Text:      parsed.Choices[0].Message.Content,
		Model:     parsed.Model,
		TokensIn:  parsed.Usage.PromptTokens,
		TokensOut: parsed.Usage.CompletionTokens,
		CostUSD:   parsed.Usage.Cost,
	}, nil
}

func callOpenAIResponsesAPI(ctx context.Context, client *http.Client, baseURL, apiKey, model, sysPrompt, userPrompt string, webSearch bool) (httpAPIResult, error) {
	endpoint := strings.TrimRight(baseURL, "/") + "/responses"
	payload := map[string]any{
		"model":        model,
		"instructions": sysPrompt,
		"input":        userPrompt,
	}
	if webSearch {
		payload["tools"] = []map[string]string{{"type": "web_search_preview"}}
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return httpAPIResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return httpAPIResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := client.Do(req)
	if err != nil {
		return httpAPIResult{}, fmt.Errorf("lỗi kết nối OpenAI API: %w", err)
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return httpAPIResult{}, fmt.Errorf("lỗi đọc phản hồi OpenAI API: %w", err)
	}
	if resp.StatusCode >= 400 {
		return httpAPIResult{}, fmt.Errorf("OpenAI API trả lỗi HTTP %d: %s", resp.StatusCode, extractAPIErrorMessage(rawBody))
	}

	var parsed struct {
		OutputText string `json:"output_text"`
		Output     []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(rawBody, &parsed); err != nil {
		return httpAPIResult{}, fmt.Errorf("phản hồi OpenAI Responses JSON không hợp lệ: %w", err)
	}
	text := strings.TrimSpace(parsed.OutputText)
	if text == "" {
		var parts []string
		for _, item := range parsed.Output {
			for _, c := range item.Content {
				if strings.TrimSpace(c.Text) != "" {
					parts = append(parts, c.Text)
				}
			}
		}
		text = strings.TrimSpace(strings.Join(parts, "\n"))
	}
	if text == "" {
		return httpAPIResult{}, errors.New("OpenAI API trả về nội dung rỗng")
	}
	return httpAPIResult{
		Text:      text,
		Model:     model,
		TokensIn:  parsed.Usage.InputTokens,
		TokensOut: parsed.Usage.OutputTokens,
	}, nil
}

func callGeminiNativeAPI(ctx context.Context, client *http.Client, baseURL, apiKey, model, sysPrompt, userPrompt string, webSearch bool) (httpAPIResult, error) {
	cleanModel := strings.TrimPrefix(strings.TrimSpace(model), "models/")
	endpoint := fmt.Sprintf("%s/models/%s:generateContent", strings.TrimRight(baseURL, "/"), cleanModel)
	payload := map[string]any{
		"system_instruction": map[string]any{
			"parts": []map[string]string{{"text": sysPrompt}},
		},
		"contents": []map[string]any{
			{
				"role":  "user",
				"parts": []map[string]string{{"text": userPrompt}},
			},
		},
	}
	if webSearch {
		payload["tools"] = []map[string]any{{"google_search": map[string]any{}}}
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return httpAPIResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return httpAPIResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", apiKey)

	resp, err := client.Do(req)
	if err != nil {
		return httpAPIResult{}, fmt.Errorf("lỗi kết nối Google Gemini API: %w", err)
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return httpAPIResult{}, fmt.Errorf("lỗi đọc phản hồi Gemini API: %w", err)
	}
	if resp.StatusCode >= 400 {
		return httpAPIResult{}, fmt.Errorf("Gemini API trả lỗi HTTP %d: %s", resp.StatusCode, extractAPIErrorMessage(rawBody))
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(rawBody, &parsed); err != nil {
		return httpAPIResult{}, fmt.Errorf("phản hồi Gemini JSON không hợp lệ: %w", err)
	}
	var parts []string
	if len(parsed.Candidates) > 0 {
		for _, p := range parsed.Candidates[0].Content.Parts {
			if strings.TrimSpace(p.Text) != "" {
				parts = append(parts, p.Text)
			}
		}
	}
	text := strings.TrimSpace(strings.Join(parts, "\n"))
	if text == "" {
		return httpAPIResult{}, errors.New("Google Gemini API trả về nội dung rỗng")
	}
	return httpAPIResult{
		Text:      text,
		Model:     cleanModel,
		TokensIn:  parsed.UsageMetadata.PromptTokenCount,
		TokensOut: parsed.UsageMetadata.CandidatesTokenCount,
	}, nil
}

func extractAPIErrorMessage(raw []byte) string {
	var obj struct {
		Error any `json:"error"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil && obj.Error != nil {
		switch ev := obj.Error.(type) {
		case string:
			return strings.TrimSpace(ev)
		case map[string]any:
			if m, ok := ev["message"].(string); ok && strings.TrimSpace(m) != "" {
				return strings.TrimSpace(m)
			}
		}
	}
	s := strings.TrimSpace(string(raw))
	if len(s) > 300 {
		s = s[:300] + "..."
	}
	return s
}

func estimateAPICostUSD(providerID, model string, tokensIn, tokensOut int, webSearch bool) float64 {
	m := strings.ToLower(model)
	var inPerM, outPerM float64
	switch {
	case strings.Contains(m, "gpt-5-mini") || strings.Contains(m, "4o-mini"):
		inPerM, outPerM = 0.25, 2.00
	case strings.Contains(m, "gpt-5"):
		inPerM, outPerM = 1.25, 10.00
	case strings.Contains(m, "gpt-4.1-mini"):
		inPerM, outPerM = 0.40, 1.60
	case strings.Contains(m, "gpt-4.1") || strings.Contains(m, "gpt-4o"):
		inPerM, outPerM = 2.00, 8.00
	case strings.Contains(m, "claude-opus"):
		inPerM, outPerM = 5.00, 25.00
	case strings.Contains(m, "claude-sonnet"):
		inPerM, outPerM = 3.00, 15.00
	case strings.Contains(m, "deepseek-reasoner") || strings.Contains(m, "deepseek-pro"):
		inPerM, outPerM = 0.66, 1.98
	case strings.Contains(m, "deepseek"):
		inPerM, outPerM = 0.15, 0.60
	case strings.Contains(m, "gemini") && strings.Contains(m, "pro"):
		inPerM, outPerM = 1.25, 10.00
	case strings.Contains(m, "gemini"):
		inPerM, outPerM = 0.30, 2.50
	default:
		inPerM, outPerM = 1.00, 5.00
	}
	cost := (float64(tokensIn)/1_000_000.0)*inPerM + (float64(tokensOut)/1_000_000.0)*outPerM
	if webSearch && (providerID == "openrouter" || providerID == "openai_api") {
		cost += 0.02
	}
	return cost
}

func (s *Service) recordAPISpend(providerID, model string, tokensIn, tokensOut int, costUSD float64) {
	if s.pool == nil || (tokensIn == 0 && tokensOut == 0 && costUSD <= 0) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var siteID string
	if err := s.pool.QueryRow(ctx, `SELECT id FROM sites LIMIT 1`).Scan(&siteID); err != nil || siteID == "" {
		return
	}
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO api_spend_logs (site_id, category, provider, operation, cost_usd, tokens_in, tokens_out, ref_id)
		VALUES ($1::uuid, 'ai', $2, $3, $4, $5, $6, '')
	`, siteID, providerID, model, costUSD, tokensIn, tokensOut)
}

// ClassifyClusterSlug uses the admin's active AI provider (HTTP API or CLI) to
// classify a manually submitted question + optional real-world example into the
// single best matching cluster slug. Returns ("", false) cleanly if no AI
// provider is connected or on timeout so callers can fall back gracefully.
func (s *Service) ClassifyClusterSlug(ctx context.Context, question, userExample string, clusters map[string]string) (string, bool) {
	if len(clusters) == 0 {
		return "", false
	}
	spec, binPath, err := s.resolveProviderForLoop(ctx, "")
	if err != nil {
		return "", false
	}

	var b strings.Builder
	b.WriteString("Phân loại câu hỏi kỹ thuật sau vào ĐÚNG 1 cụm chuyên mục phù hợp nhất trong danh sách bên dưới.\n")
	b.WriteString("CHỈ trả về duy nhất JSON hợp lệ dạng {\"cluster_slug\":\"<slug>\"} (không giải thích thêm).\n\n")
	b.WriteString("Danh sách cụm chuyên mục hợp lệ:\n")
	for slug, desc := range clusters {
		fmt.Fprintf(&b, "- `%s`: %s\n", slug, desc)
	}
	b.WriteString("\nCâu hỏi: " + strings.TrimSpace(question) + "\n")
	if ex := strings.TrimSpace(userExample); ex != "" {
		b.WriteString("Ví dụ thực tế từ người dùng:\n" + ex + "\n")
	}

	classifyCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	raw, err := s.runCLISync(classifyCtx, spec, binPath, "", b.String(), false, &cappedLogBuffer{maxBytes: 4096}, nil)
	if err != nil {
		return "", false
	}

	// Parse {"cluster_slug":"..."} first, then fallback to matching any valid slug mentioned.
	cleaned := strings.TrimSpace(raw)
	if start, end := strings.IndexByte(cleaned, '{'), strings.LastIndexByte(cleaned, '}'); start >= 0 && end > start {
		var parsed struct {
			ClusterSlug string `json:"cluster_slug"`
		}
		if json.Unmarshal([]byte(cleaned[start:end+1]), &parsed) == nil {
			slug := strings.ToLower(strings.TrimSpace(parsed.ClusterSlug))
			if _, ok := clusters[slug]; ok {
				return slug, true
			}
		}
	}
	lower := strings.ToLower(cleaned)
	for slug := range clusters {
		if strings.Contains(lower, strings.ToLower(slug)) {
			return slug, true
		}
	}
	return "", false
}
