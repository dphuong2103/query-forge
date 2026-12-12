package clirunner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/orca/query-forge/internal/ai"
	"github.com/orca/query-forge/internal/auth"
	"github.com/orca/query-forge/internal/handoff"
	"github.com/orca/query-forge/internal/pipeline"
)

// AutoPublisher publishes an article live once QA completes with zero unresolved blocking flags.
type AutoPublisher interface {
	AutoPublishNoIndex(ctx context.Context, articleID uuid.UUID, publisherID pgtype.UUID) error
	AutoPublishIndex(ctx context.Context, articleID uuid.UUID, publisherID pgtype.UUID) error
}

// InferModelVendor determines the underlying LLM vendor ("openai", "anthropic",
// "google", "deepseek", etc.) from provider ID + model identifier so cross-vendor
// QA can be enforced accurately across both direct providers and OpenRouter.
func InferModelVendor(providerID, model string) string {
	m := strings.ToLower(strings.TrimSpace(model))
	if idx := strings.IndexByte(m, '/'); idx > 0 {
		prefix := m[:idx]
		switch prefix {
		case "openai":
			return "openai"
		case "anthropic":
			return "anthropic"
		case "google":
			return "google"
		case "deepseek":
			return "deepseek"
		case "perplexity":
			return "perplexity"
		case "meta-llama", "meta":
			return "meta"
		case "x-ai", "xai":
			return "xai"
		case "mistralai", "mistral":
			return "mistral"
		case "qwen":
			return "qwen"
		default:
			return prefix
		}
	}
	switch {
	case strings.Contains(m, "claude"):
		return "anthropic"
	case strings.Contains(m, "gemini"):
		return "google"
	case strings.Contains(m, "deepseek"):
		return "deepseek"
	case strings.Contains(m, "sonar"):
		return "perplexity"
	case strings.Contains(m, "llama"):
		return "meta"
	case strings.Contains(m, "grok"):
		return "xai"
	case strings.Contains(m, "mistral"):
		return "mistral"
	case strings.Contains(m, "qwen"):
		return "qwen"
	case strings.HasPrefix(m, "gpt-") || strings.HasPrefix(m, "o1") || strings.HasPrefix(m, "o3") || strings.HasPrefix(m, "o4") || strings.Contains(m, "codex"):
		return "openai"
	}

	switch strings.ToLower(strings.TrimSpace(providerID)) {
	case "openai_api", "codex":
		return "openai"
	case "claude":
		return "anthropic"
	case "gemini_api", "gemini", "antigravity":
		return "google"
	case "deepseek_api":
		return "deepseek"
	case "copilot":
		return "github"
	case "openrouter":
		return "openai" // OpenRouter default model is openai/gpt-5
	default:
		return strings.ToLower(strings.TrimSpace(providerID))
	}
}

func pickCrossVendorOpenRouterModel(draftVendor string) string {
	switch strings.ToLower(strings.TrimSpace(draftVendor)) {
	case "anthropic":
		return "openai/gpt-5"
	case "openai":
		return "anthropic/claude-sonnet-4.5"
	case "google":
		return "anthropic/claude-sonnet-4.5"
	case "deepseek":
		return "anthropic/claude-sonnet-4.5"
	default:
		return "anthropic/claude-sonnet-4.5"
	}
}

type ResolvedQAProvider struct {
	Spec        ProviderSpec
	BinPath     string
	Model       string
	Vendor      string
	DraftVendor string
}

// ResolveCrossVendorQAProvider resolves the provider & model to use for QA,
// strictly enforcing that QA runs on a DIFFERENT vendor from the drafting model
// whenever LoopConfig.EnforceCrossVendorQA is true.
func (s *Service) ResolveCrossVendorQAProvider(
	ctx context.Context,
	draftProviderID, draftModel string,
	requestedQAProvider, requestedQAModel string,
) (ResolvedQAProvider, error) {
	cfg := s.GetLoopConfig(ctx)
	draftVendor := InferModelVendor(draftProviderID, draftModel)

	qaProvID := strings.TrimSpace(requestedQAProvider)
	qaModel := strings.TrimSpace(requestedQAModel)
	explicitRequest := qaProvID != "" || qaModel != ""
	if qaProvID == "" {
		qaProvID = strings.TrimSpace(cfg.QAProviderID)
	}
	if qaModel == "" {
		qaModel = strings.TrimSpace(cfg.QAModel)
	}

	views, err := s.ListProviders(ctx)
	if err != nil {
		return ResolvedQAProvider{}, err
	}

	findReady := func(id string) (ProviderStatusView, bool) {
		for _, v := range views {
			if v.ID == id && v.Enabled && v.Installed && v.Authenticated {
				return v, true
			}
		}
		return ProviderStatusView{}, false
	}

	// 1. If a QA provider is explicitly chosen (in request or LoopConfig), try it first.
	if qaProvID != "" {
		spec, binPath, rErr := s.resolveProviderForLoop(ctx, qaProvID)
		if rErr != nil {
			return ResolvedQAProvider{}, fmt.Errorf("không thể dùng QA provider %q: %w", qaProvID, rErr)
		}
		effModel := qaModel
		if effModel == "" {
			effModel = strings.TrimSpace(spec.DefaultModel)
		}
		qaVendor := InferModelVendor(spec.ID, effModel)
		if cfg.EnforceCrossVendorQA && draftVendor != "" && qaVendor == draftVendor {
			// If OpenRouter was chosen without a conflicting explicit model override, auto-pick a cross-vendor OpenRouter model.
			if spec.ID == "openrouter" && !explicitRequest {
				effModel = pickCrossVendorOpenRouterModel(draftVendor)
				qaVendor = InferModelVendor(spec.ID, effModel)
			} else {
				return ResolvedQAProvider{}, fmt.Errorf(
					"QA chéo hãng đang bật: bản nháp dùng hãng %q (%s / %s) nhưng mô hình QA cũng thuộc hãng %q (%s / %s). Hãy chọn mô hình QA từ hãng khác tại /admin/cli#loop-config",
					draftVendor, draftProviderID, draftModel, qaVendor, spec.ID, effModel,
				)
			}
		}
		return ResolvedQAProvider{
			Spec:        spec,
			BinPath:     binPath,
			Model:       effModel,
			Vendor:      qaVendor,
			DraftVendor: draftVendor,
		}, nil
	}

	// 2. Auto-select a cross-vendor QA provider/model.
	// If OpenRouter is authenticated, it supports multi-vendor models natively in 1 key.
	if orView, ok := findReady("openrouter"); ok {
		effModel := qaModel
		if effModel == "" || (cfg.EnforceCrossVendorQA && draftVendor != "" && InferModelVendor("openrouter", effModel) == draftVendor) {
			effModel = pickCrossVendorOpenRouterModel(draftVendor)
		}
		qaVendor := InferModelVendor("openrouter", effModel)
		if !cfg.EnforceCrossVendorQA || draftVendor == "" || qaVendor != draftVendor {
			return ResolvedQAProvider{
				Spec:        orView.ProviderSpec,
				BinPath:     "",
				Model:       effModel,
				Vendor:      qaVendor,
				DraftVendor: draftVendor,
			}, nil
		}
	}

	// Otherwise scan all other authenticated providers in priority order for a different vendor.
	priorityOrder := []string{"gemini_api", "claude", "openai_api", "deepseek_api", "antigravity", "codex", "gemini", "opencode", "copilot", "aider"}
	for _, pid := range priorityOrder {
		v, ok := findReady(pid)
		if !ok {
			continue
		}
		effModel := strings.TrimSpace(v.DefaultModel)
		qaVendor := InferModelVendor(v.ID, effModel)
		if !cfg.EnforceCrossVendorQA || draftVendor == "" || qaVendor != draftVendor {
			return ResolvedQAProvider{
				Spec:        v.ProviderSpec,
				BinPath:     v.BinaryPath,
				Model:       effModel,
				Vendor:      qaVendor,
				DraftVendor: draftVendor,
			}, nil
		}
	}

	// Fallback if enforcement is disabled: reuse draft provider.
	if !cfg.EnforceCrossVendorQA {
		spec, binPath, rErr := s.resolveProviderForLoop(ctx, draftProviderID)
		if rErr != nil {
			return ResolvedQAProvider{}, rErr
		}
		effModel := strings.TrimSpace(draftModel)
		if effModel == "" {
			effModel = strings.TrimSpace(spec.DefaultModel)
		}
		return ResolvedQAProvider{
			Spec:        spec,
			BinPath:     binPath,
			Model:       effModel,
			Vendor:      InferModelVendor(spec.ID, effModel),
			DraftVendor: draftVendor,
		}, nil
	}

	return ResolvedQAProvider{}, fmt.Errorf(
		"QA chéo hãng đang bật nhưng chưa có mô hình AI nào khác hãng %q (đã viết bản nháp). Hãy cấu hình thêm API key (OpenRouter / Google AI Studio / DeepSeek / OpenAI) hoặc đăng nhập CLI hãng khác tại /admin/cli",
		draftVendor,
	)
}

type UpgradedQAResult struct {
	ArticleID           uuid.UUID             `json:"article_id"`
	Passed              bool                  `json:"passed"`
	QualityScore        int                   `json:"quality_score"`
	DraftProvider       string                `json:"draft_provider"`
	DraftModel          string                `json:"draft_model"`
	DraftVendor         string                `json:"draft_vendor"`
	QAProvider          string                `json:"qa_provider"`
	QAModel             string                `json:"qa_model"`
	QAVendor            string                `json:"qa_vendor"`
	ClaimMap            []pipeline.ClaimEntry `json:"claim_map"`
	VerifiedClaimsCount int                   `json:"verified_claims_count"`
	TotalClaimsCount    int                   `json:"total_claims_count"`
	Flags               []pipeline.QAFlag     `json:"flags"`
	BlockingFlagsCount  int                   `json:"blocking_flags_count"`
	RecommendationCount int                   `json:"recommendation_flags_count"`
	GeneralFindings     []string              `json:"general_findings"`
	RevisionRequest     string                `json:"revision_request"`
	AutoPublished       bool                  `json:"auto_published_noindex"`
	IndexStatus         string                `json:"index_status"`
}

type extractedClaimsPayload struct {
	Claims []struct {
		Claim      string `json:"claim"`
		SourceURL  string `json:"source_url"`
		Quote      string `json:"quote"`
		Category   string `json:"category"`
		Importance int    `json:"importance"`
	} `json:"claims"`
}

type recommendationCheckPayload struct {
	ArticleID string `json:"article_id"`
	HasIssues bool   `json:"has_issues"`
	Flags     []struct {
		Kind           string `json:"kind"` // recommendation_omission | recommendation_contradiction
		Term           string `json:"term"`
		SourceURL      string `json:"source_url"`
		SourceQuote    string `json:"source_quote"`
		ExplanationVI  string `json:"explanation_vi"`
		SuggestedFixVI string `json:"suggested_fix_vi"`
	} `json:"flags"`
}

// BuildClaimExtractionPrompt asks an AI model to extract factual claims (numbers,
// limits, menu paths, deadlines, commands, DNS mechanisms) from an article and
// map each to a verbatim quote copied word-for-word from the fetched source pages.
func BuildClaimExtractionPrompt(
	articleID uuid.UUID,
	title, directAnswer, bodyMarkdown string,
	pages map[string]ai.FetchedSource,
	orderedURLs []string,
) string {
	var b strings.Builder
	b.WriteString("# QueryForge Claim Map Extraction (`claim_extract`)\n\n")
	b.WriteString("> **Yêu cầu đầu ra:** CHỈ trả về DUY NHẤT JSON hợp lệ, không thêm lời mở đầu hay giải thích.\n\n")
	fmt.Fprintf(&b, "- **Article ID:** `%s`\n- **Tiêu đề:** %s\n\n", articleID.String(), title)
	b.WriteString("## Nhiệm vụ\n")
	b.WriteString("Trích xuất 5–12 khẳng định sự thật quan trọng nhất trong bài viết (con số, giới hạn kỹ thuật, đường dẫn menu, thời hạn, câu lệnh, cơ chế DNS/API).\n")
	b.WriteString("Với MỖI khẳng định:\n")
	b.WriteString("1. `claim`: tóm tắt ngắn gọn khẳng định sự thật trong bài (tiếng Việt).\n")
	b.WriteString("2. `source_url`: URL chính xác từ danh sách tài liệu nguồn bên dưới.\n")
	b.WriteString("3. `quote`: **trích dẫn NGUYÊN VĂN copy chính xác từng chữ** từ văn bản nguồn được cung cấp bên dưới chứng minh luận điểm đó (giữ nguyên ngôn ngữ gốc, KHÔNG tự diễn giải hay dịch). Nếu KHÔNG tìm thấy câu chứng minh trong văn bản nguồn bên dưới, đặt `\"quote\": \"\"` — TUYỆT ĐỐI không bịa quote.\n")
	b.WriteString("4. `category`: một trong `number`, `limit`, `menu_path`, `deadline`, `command`, `guidance`.\n")
	b.WriteString("5. `importance`: điểm tầm quan trọng từ 1 đến 10 (10 = thông số/giới hạn cốt lõi người đọc phải dựa vào để làm theo).\n\n")

	b.WriteString("## Nội dung bài viết\n\n")
	fmt.Fprintf(&b, "**Trả lời nhanh:** %s\n\n%s\n\n", directAnswer, bodyMarkdown)

	b.WriteString("## Văn bản tài liệu chính thức đã tải\n\n")
	fullArticle := title + "\n" + directAnswer + "\n" + bodyMarkdown
	for _, rawURL := range orderedURLs {
		norm := strings.TrimRight(strings.ToLower(strings.TrimSpace(rawURL)), "/")
		page, ok := pages[norm]
		if !ok || strings.TrimSpace(page.ExtractedText) == "" {
			continue
		}
		snippet := pipeline.ExtractNormativeSnippets(page.ExtractedText, fullArticle, 10000)
		fmt.Fprintf(&b, "### Nguồn: %s\n- **URL:** `%s`\n\n%s\n\n",
			page.Title, page.URL, ai.FrameUntrustedContent(page.URL, snippet))
	}

	b.WriteString("## Định dạng JSON BẮT BUỘC\n\n```json\n")
	b.WriteString(`{
  "claims": [
    {
      "claim": "Giới hạn tối đa 10 lần tra cứu DNS khi đánh giá bản ghi SPF",
      "source_url": "https://datatracker.ietf.org/doc/html/rfc7208",
      "quote": "SPF implementations MUST limit the total number of those terms to 10 during SPF evaluation",
      "category": "limit",
      "importance": 10
    }
  ]
}
`)
	b.WriteString("```\n")
	return b.String()
}

// BuildRecommendationCheckPrompt builds the dedicated, separate QA prompt asking
// whether official sources contain SHOULD / SHOULD NOT / MUST NOT / deprecated /
// not recommended / warning guidance relevant to the article that the draft
// omits or contradicts.
func BuildRecommendationCheckPrompt(
	articleID uuid.UUID,
	title, directAnswer, scopeLimitations, bodyMarkdown string,
	pages map[string]ai.FetchedSource,
	orderedURLs []string,
) string {
	var b strings.Builder
	b.WriteString("# QueryForge Separate QA Prompt — Recommendation & Deprecation Audit (`qa_recommendation`)\n\n")
	b.WriteString("> **Yêu cầu đầu ra:** CHỈ trả về DUY NHẤT JSON hợp lệ, không thêm lời giải thích ngoài lề.\n\n")
	fmt.Fprintf(&b, "- **Article ID:** `%s`\n- **Tiêu đề:** %s\n\n", articleID.String(), title)

	b.WriteString("## Nhiệm vụ kiểm định chuyên biệt (Recommendation Check)\n")
	b.WriteString("Đối chiếu bài viết tiếng Việt bên dưới với các trích đoạn tài liệu chính thức đã tải. Kiểm tra xem trong các tài liệu nguồn có chứa khuyến nghị/cảnh báo chuẩn mực dạng:\n")
	b.WriteString("- `SHOULD` / `SHOULD NOT` / `MUST NOT` / `MUST`\n")
	b.WriteString("- `deprecated` / `obsolete` / `not recommended` / `do not use` / `discouraged` / `no longer supported` / `legacy`\n")
	b.WriteString("- Cảnh báo bảo mật, giới hạn bắt buộc hoặc khuyến cáo quan trọng (ví dụ: cơ chế `ptr` trong RFC 7208 có khuyến cáo `SHOULD NOT be published`, hoặc `WP_ALLOW_REPAIR` phải xóa sau khi sửa xong, hoặc API/cài đặt đã ngừng khuyến nghị)\n\n")
	b.WriteString("Liên quan trực tiếp đến bất kỳ cơ chế, tham số, câu lệnh, bản ghi, hàm, menu hay bước cấu hình nào được bài viết nhắc tới mà bản nháp:\n")
	b.WriteString("1. **Bỏ sót (`recommendation_omission`)** — ví dụ: nhắc đến một cơ chế/tùy chọn ngang hàng với các tùy chọn chuẩn mà không cảnh báo rằng tài liệu gốc khuyên `SHOULD NOT` / `deprecated` / `not recommended` / phải gỡ bỏ sau khi dùng.\n")
	b.WriteString("2. **Mâu thuẫn (`recommendation_contradiction`)** — ví dụ: khuyên người dùng làm ngược lại khuyến nghị `SHOULD NOT` / `MUST NOT` hoặc nêu sai điều kiện áp dụng trong tài liệu gốc.\n\n")
	b.WriteString("**Lưu ý nghiêm ngặt:**\n")
	b.WriteString("- Chỉ gắn cờ khi nguồn chính thức thực sự có khuyến nghị đó (kèm `source_quote` copy nguyên văn từ văn bản nguồn bên dưới).\n")
	b.WriteString("- Nếu bài viết đã nêu đầy đủ và trung thực mọi khuyến nghị/cảnh báo quan trọng từ nguồn, trả về `\"has_issues\": false, \"flags\": []`.\n\n")

	b.WriteString("## Nội dung bài viết cần kiểm tra\n\n")
	fmt.Fprintf(&b, "- **Trả lời nhanh:** %s\n- **Phạm vi & Giới hạn:** %s\n\n### Thân bài\n\n%s\n\n", directAnswer, scopeLimitations, bodyMarkdown)

	b.WriteString("## Trích đoạn khuyến nghị từ tài liệu chính thức đã tải\n\n")
	fullArticle := title + "\n" + directAnswer + "\n" + scopeLimitations + "\n" + bodyMarkdown
	for _, rawURL := range orderedURLs {
		norm := strings.TrimRight(strings.ToLower(strings.TrimSpace(rawURL)), "/")
		page, ok := pages[norm]
		if !ok || strings.TrimSpace(page.ExtractedText) == "" {
			continue
		}
		snippet := pipeline.ExtractNormativeSnippets(page.ExtractedText, fullArticle, 14000)
		fmt.Fprintf(&b, "### Nguồn: %s\n- **URL:** `%s`\n\n%s\n\n",
			page.Title, page.URL, ai.FrameUntrustedContent(page.URL, snippet))
	}

	b.WriteString("## Định dạng đầu ra BẮT BUỘC (CHỈ TRẢ VỀ JSON HỢP LỆ)\n\n```json\n")
	fmt.Fprintf(&b, `{
  "article_id": "%s",
  "has_issues": true,
  "flags": [
    {
      "kind": "recommendation_omission",
      "term": "ptr",
      "source_url": "https://datatracker.ietf.org/doc/html/rfc7208",
      "source_quote": "This mechanism SHOULD NOT be published.",
      "explanation_vi": "Bài viết liệt kê cơ chế ptr cùng với include/a/mx như một cơ chế thông thường mà bỏ sót cảnh báo của RFC 7208 rằng ptr không nên dùng (SHOULD NOT).",
      "suggested_fix_vi": "Ghi rõ RFC 7208 khuyến cáo KHÔNG NÊN (SHOULD NOT) dùng cơ chế ptr và hướng dẫn gỡ bỏ ptr khỏi bản ghi SPF."
    }
  ]
}
`, articleID.String())
	b.WriteString("```\n")
	return b.String()
}

func stripJSONCodeFence(raw string) string {
	s := strings.TrimSpace(raw)
	if idx := strings.Index(s, "```"); idx >= 0 {
		rest := s[idx+3:]
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
			rest = rest[nl+1:]
		}
		if end := strings.LastIndex(rest, "```"); end >= 0 {
			s = strings.TrimSpace(rest[:end])
		}
	}
	if first := strings.IndexByte(s, '{'); first >= 0 {
		if last := strings.LastIndexByte(s, '}'); last > first {
			return s[first : last+1]
		}
	}
	return strings.TrimSpace(s)
}

// RunUpgradedQAForArticle runs the full upgraded QA pipeline on an article:
// 1. Cross-vendor QA provider resolution (must differ from drafting vendor)
// 2. Full source-page fetching + claim-level verbatim quote verification
// 3. Cross-vendor general QA
// 4. Separate cross-vendor Recommendation Check (SHOULD / SHOULD NOT / deprecated)
// 5. Persists claim_map_json, qa_flags_json, qa_provider, qa_model, qa_reviews
// 6. Blocks publish / reverts to noindex when unresolved flags exist, or auto-publishes as noindex when clean.
func (s *Service) RunUpgradedQAForArticle(
	ctx context.Context,
	articleID uuid.UUID,
	draftProviderOverride, draftModelOverride string,
	qaProviderOverride, qaModelOverride string,
	createdBy pgtype.UUID,
	logSink *cappedLogBuffer,
	flush func(string),
) (UpgradedQAResult, error) {
	if s.pool == nil {
		return UpgradedQAResult{}, errors.New("database pool unavailable")
	}
	writeLog := func(line string) {
		if logSink != nil {
			logSink.WriteString(line)
			if flush != nil {
				flush(logSink.String())
			}
		}
	}

	var (
		topicID                                                            uuid.UUID
		slug, title, directAnswer, scopeLim, bodyMD, artStatus, indexStat  string
		savedDraftProv, savedDraftModel                                    string
		refsRaw, claimMapRaw                                               []byte
		revCount                                                           int32
	)
	err := s.pool.QueryRow(ctx, `
		SELECT topic_id, slug, title, direct_answer, scope_limitations, body_markdown,
		       status, index_status, draft_provider, draft_model, references_json, claim_map_json, revision_count
		FROM articles WHERE id = $1
	`, articleID).Scan(
		&topicID, &slug, &title, &directAnswer, &scopeLim, &bodyMD,
		&artStatus, &indexStat, &savedDraftProv, &savedDraftModel, &refsRaw, &claimMapRaw, &revCount,
	)
	if err != nil {
		return UpgradedQAResult{}, fmt.Errorf("không tìm thấy bài viết: %w", err)
	}

	draftProv := strings.TrimSpace(draftProviderOverride)
	if draftProv == "" {
		draftProv = strings.TrimSpace(savedDraftProv)
	}
	draftModel := strings.TrimSpace(draftModelOverride)
	if draftModel == "" {
		draftModel = strings.TrimSpace(savedDraftModel)
	}
	// If legacy article has no recorded draft_provider, infer from latest E2E run or default CLI provider.
	if draftProv == "" {
		var e2eProv string
		if s.pool.QueryRow(ctx, `SELECT provider_id FROM e2e_runs WHERE article_id = $1 OR topic_id = $2 ORDER BY created_at DESC LIMIT 1`, articleID, topicID).Scan(&e2eProv) == nil && strings.TrimSpace(e2eProv) != "" {
			draftProv = strings.TrimSpace(e2eProv)
		} else {
			draftProv = s.GetSettings(ctx).DefaultCLIProvider
		}
	}

	resolvedQA, err := s.ResolveCrossVendorQAProvider(ctx, draftProv, draftModel, qaProviderOverride, qaModelOverride)
	if err != nil {
		return UpgradedQAResult{}, err
	}
	writeLog(fmt.Sprintf("▶ QA chéo hãng: Draft=%s/%s (hãng: %s) → QA=%s/%s (hãng: %s)\n",
		draftProv, draftModel, resolvedQA.DraftVendor, resolvedQA.Spec.ID, resolvedQA.Model, resolvedQA.Vendor))

	var refs []ai.ReferenceItem
	_ = json.Unmarshal(refsRaw, &refs)

	var researchSources []ai.ResearchSource
	var researchSourcesRaw []byte
	if err := s.pool.QueryRow(ctx, `SELECT sources_json FROM research_reports WHERE topic_id = $1 ORDER BY updated_at DESC LIMIT 1`, topicID).Scan(&researchSourcesRaw); err == nil {
		_ = json.Unmarshal(researchSourcesRaw, &researchSources)
	}

	existingClaims := pipeline.ParseClaimMap(claimMapRaw)

	// Collect all unique official source URLs for full-text fetching.
	orderedURLs := make([]string, 0, len(refs)+len(researchSources)+len(existingClaims))
	seenURL := map[string]bool{}
	addURL := func(raw string) {
		u := strings.TrimSpace(raw)
		norm := strings.TrimRight(strings.ToLower(u), "/")
		if u == "" || seenURL[norm] {
			return
		}
		seenURL[norm] = true
		orderedURLs = append(orderedURLs, u)
	}
	for _, r := range refs {
		addURL(r.URL)
	}
	for _, rs := range researchSources {
		addURL(rs.URL)
	}
	for _, c := range existingClaims {
		addURL(c.SourceURL)
	}

	writeLog(fmt.Sprintf("▶ Tải toàn văn %d tài liệu nguồn chính thức để đối chiếu nguyên văn...\n", len(orderedURLs)))
	fetcher := ai.NewSafeFetcher()
	fetcher.RequestTimeout = 18 * time.Second
	pages, fetchErrs := pipeline.FetchSourcesFull(ctx, fetcher, orderedURLs)
	writeLog(fmt.Sprintf("✓ Tải thành công %d/%d trang nguồn.\n", len(pages), len(orderedURLs)))
	for u, fErr := range fetchErrs {
		writeLog(fmt.Sprintf("  ⚠ Không tải được %s: %v\n", u, fErr))
	}

	// Ensure we have a claim map with quotes. If missing (e.g. legacy articles without quotes), extract it from article + fetched pages.
	hasQuotes := false
	for _, c := range existingClaims {
		if len(strings.TrimSpace(c.Quote)) >= 10 {
			hasQuotes = true
			break
		}
	}
	claimsToVerify := existingClaims
	if len(claimsToVerify) == 0 || !hasQuotes {
		writeLog("▶ Trích xuất bảng đối chiếu luận điểm (Claim Map + trích dẫn nguyên văn từ nguồn)...\n")
		extractPrompt := BuildClaimExtractionPrompt(articleID, title, directAnswer, bodyMD, pages, orderedURLs)
		rawExtract, exErr := s.runCLISync(ctx, resolvedQA.Spec, resolvedQA.BinPath, resolvedQA.Model, extractPrompt, false, logSink, flush)
		if exErr != nil {
			return UpgradedQAResult{}, fmt.Errorf("lỗi trích xuất Claim Map: %w", exErr)
		}
		var ep extractedClaimsPayload
		if uErr := json.Unmarshal([]byte(stripJSONCodeFence(rawExtract)), &ep); uErr != nil {
			return UpgradedQAResult{}, fmt.Errorf("JSON Claim Map không hợp lệ: %w", uErr)
		}
		extracted := make([]pipeline.ClaimEntry, 0, len(ep.Claims))
		for idx, c := range ep.Claims {
			if strings.TrimSpace(c.Claim) == "" {
				continue
			}
			extracted = append(extracted, pipeline.ClaimEntry{
				ID:         fmt.Sprintf("claim-%d", idx+1),
				Claim:      strings.TrimSpace(c.Claim),
				SourceURL:  strings.TrimSpace(c.SourceURL),
				Quote:      strings.TrimSpace(c.Quote),
				Category:   strings.TrimSpace(c.Category),
				Importance: c.Importance,
			})
		}
		if len(extracted) > 0 {
			claimsToVerify = extracted
		}
	}

	// Step A: Deterministic claim-level quote verification against fetched source pages.
	writeLog(fmt.Sprintf("▶ So khớp tự động %d trích dẫn nguyên văn trên trang nguồn...\n", len(claimsToVerify)))
	verifiedClaims, verifiedPages, claimFlags := pipeline.VerifyClaimMap(ctx, fetcher, claimsToVerify, orderedURLs...)
	// Merge any newly fetched pages
	for k, v := range verifiedPages {
		if _, exists := pages[k]; !exists {
			pages[k] = v
		}
	}
	verifiedCount := 0
	for _, c := range verifiedClaims {
		if c.Verified {
			verifiedCount++
		}
	}
	writeLog(fmt.Sprintf("✓ Đối chiếu quote: %d/%d luận điểm khớp nguyên văn (%d cờ lỗi).\n", verifiedCount, len(verifiedClaims), len(claimFlags)))

	// Step B: Cross-vendor General QA (reusing handoff StepQA when available).
	generalPassed := true
	generalScore := 85
	var generalFindings []string
	generalRevReq := ""
	if s.factory != nil && s.importer != nil {
		writeLog("▶ Chạy kiểm định QA tổng thể bằng mô hình khác hãng...\n")
		qaJob, jErr := s.factory.CreateJob(ctx, handoff.CreateJobInput{
			Step:      handoff.StepQA,
			EntityIDs: []uuid.UUID{articleID},
			CreatedBy: createdBy,
		})
		if jErr == nil {
			res, qErr := s.runJobWithRetry(ctx, "QA tổng thể (chéo hãng)", qaJob.ID, qaJob.PromptPackMarkdown, false, resolvedQA.Spec, resolvedQA.BinPath, resolvedQA.Model, createdBy, logSink, flush)
			if qErr != nil {
				return UpgradedQAResult{}, fmt.Errorf("lỗi QA tổng thể: %w", qErr)
			}
			if p, ok := res.Summary["qa_passed"].(bool); ok {
				generalPassed = p
			} else if p, ok := res.Summary["passed"].(bool); ok {
				generalPassed = p
			}
			if sc, ok := res.Summary["quality_score"].(int); ok {
				generalScore = sc
			}
			if rr, ok := res.Summary["revision_request"].(string); ok {
				generalRevReq = strings.TrimSpace(rr)
			}
		}
	}

	// Step C: Separate Cross-Vendor Recommendation Check (SHOULD / SHOULD NOT / deprecated / not recommended).
	writeLog("▶ Chạy bước kiểm tra riêng về khuyến nghị nguồn (SHOULD / SHOULD NOT / deprecated)...\n")
	recPrompt := BuildRecommendationCheckPrompt(articleID, title, directAnswer, scopeLim, bodyMD, pages, orderedURLs)
	rawRec, recErr := s.runCLISync(ctx, resolvedQA.Spec, resolvedQA.BinPath, resolvedQA.Model, recPrompt, false, logSink, flush)
	if recErr != nil {
		return UpgradedQAResult{}, fmt.Errorf("lỗi kiểm tra khuyến nghị (Recommendation Check): %w", recErr)
	}
	var recPayload recommendationCheckPayload
	if uErr := json.Unmarshal([]byte(stripJSONCodeFence(rawRec)), &recPayload); uErr != nil {
		// Retry once with explicit format error
		retryPrompt := appendValidationRetryPrompt(recPrompt, "JSON không hợp lệ: "+uErr.Error())
		rawRec2, recErr2 := s.runCLISync(ctx, resolvedQA.Spec, resolvedQA.BinPath, resolvedQA.Model, retryPrompt, false, logSink, flush)
		if recErr2 != nil {
			return UpgradedQAResult{}, fmt.Errorf("lỗi kiểm tra khuyến nghị (lần thử lại): %w", recErr2)
		}
		if uErr2 := json.Unmarshal([]byte(stripJSONCodeFence(rawRec2)), &recPayload); uErr2 != nil {
			return UpgradedQAResult{}, fmt.Errorf("JSON Recommendation Check không hợp lệ: %w", uErr2)
		}
	}

	recFlags := make([]pipeline.QAFlag, 0, len(recPayload.Flags))
	for i, rf := range recPayload.Flags {
		kind := strings.TrimSpace(rf.Kind)
		if kind != "recommendation_contradiction" {
			kind = "recommendation_omission"
		}
		normURL := strings.TrimRight(strings.ToLower(strings.TrimSpace(rf.SourceURL)), "/")
		qVerified := false
		if page, ok := pages[normURL]; ok && strings.TrimSpace(rf.SourceQuote) != "" {
			qVerified, _ = pipeline.MatchQuoteInSource(page.ExtractedText, rf.SourceQuote)
		}
		msg := strings.TrimSpace(rf.ExplanationVI)
		if msg == "" {
			msg = fmt.Sprintf("Nguồn %s có khuyến nghị/cảnh báo quan trọng liên quan đến «%s» bị bỏ sót hoặc mâu thuẫn.", rf.SourceURL, rf.Term)
		}
		recFlags = append(recFlags, pipeline.QAFlag{
			ID:            fmt.Sprintf("rec-%d", i+1),
			Type:          kind,
			Severity:      "blocking",
			Term:          strings.TrimSpace(rf.Term),
			SourceURL:     strings.TrimSpace(rf.SourceURL),
			Quote:         strings.TrimSpace(rf.SourceQuote),
			QuoteVerified: qVerified,
			Message:       msg,
			SuggestedFix:  strings.TrimSpace(rf.SuggestedFixVI),
		})
	}
	writeLog(fmt.Sprintf("✓ Kiểm tra khuyến nghị xong: phát hiện %d cờ khuyến nghị (SHOULD/SHOULD NOT/deprecated).\n", len(recFlags)))

	// Combine all flags + deterministic baseline checks.
	// Include any source URLs verified via HTTP 200 + verbatim quote matching (e.g. added during revision web search).
	effectiveSources := append([]ai.ResearchSource(nil), researchSources...)
	for _, vc := range verifiedClaims {
		if vc.Verified && strings.TrimSpace(vc.SourceURL) != "" {
			effectiveSources = append(effectiveSources, ai.ResearchSource{URL: vc.SourceURL})
		}
	}
	detQA := pipeline.RunDeterministicQA(directAnswer, scopeLim, bodyMD, refs, effectiveSources)
	allFlags := make([]pipeline.QAFlag, 0, len(claimFlags)+len(recFlags))
	allFlags = append(allFlags, claimFlags...)
	allFlags = append(allFlags, recFlags...)

	blockingCount := 0
	for _, f := range allFlags {
		if !f.Resolved && (f.Severity == "" || f.Severity == "blocking") {
			blockingCount++
		}
	}

	overallPassed := generalPassed && detQA.Passed && blockingCount == 0
	finalScore := generalScore
	if blockingCount > 0 {
		penalty := blockingCount * 15
		if finalScore-penalty < 30 {
			finalScore = 30
		} else {
			finalScore -= penalty
		}
	}
	if !detQA.Passed && detQA.QualityScore < finalScore {
		finalScore = detQA.QualityScore
	}

	allFindings := make([]string, 0, len(allFlags)+len(detQA.Findings)+len(generalFindings))
	for _, f := range allFlags {
		prefix := "[Quote chưa khớp]"
		if f.Type == "recommendation_omission" {
			prefix = "[Bỏ sót khuyến nghị nguồn]"
		} else if f.Type == "recommendation_contradiction" {
			prefix = "[Mâu thuẫn khuyến nghị nguồn]"
		}
		if f.Term != "" {
			allFindings = append(allFindings, fmt.Sprintf("%s (%s): %s", prefix, f.Term, f.Message))
		} else {
			allFindings = append(allFindings, fmt.Sprintf("%s: %s", prefix, f.Message))
		}
	}
	allFindings = append(allFindings, detQA.Findings...)
	allFindings = append(allFindings, generalFindings...)

	revParts := []string{}
	if generalRevReq != "" {
		revParts = append(revParts, generalRevReq)
	}
	for _, f := range allFlags {
		if f.SuggestedFix != "" {
			revParts = append(revParts, fmt.Sprintf("- %s: %s", f.Message, f.SuggestedFix))
		} else {
			revParts = append(revParts, "- "+f.Message)
		}
	}
	combinedRevReq := strings.Join(revParts, "\n")

	claimMapBytes, _ := json.Marshal(verifiedClaims)
	flagsBytes, _ := json.Marshal(allFlags)
	findingsBytes, _ := json.Marshal(allFindings)
	metaChecksBytes, _ := json.Marshal(map[string]any{
		"origin":                 "cross_vendor_qa",
		"draft_provider":         draftProv,
		"draft_model":            draftModel,
		"draft_vendor":           resolvedQA.DraftVendor,
		"qa_provider":            resolvedQA.Spec.ID,
		"qa_model":               resolvedQA.Model,
		"qa_vendor":              resolvedQA.Vendor,
		"verified_claims":        verifiedCount,
		"total_claims":           len(verifiedClaims),
		"recommendation_flags":   len(recFlags),
		"unresolved_blocking":    blockingCount,
		"deterministic_passed":   detQA.Passed,
		"deterministic_checks":   detQA.Checks,
	})

	nextIndexStatus := indexStat
	nextArtStatus := artStatus
	if blockingCount > 0 || !overallPassed {
		nextIndexStatus = "noindex"
		if nextArtStatus != "published" {
			nextArtStatus = "needs_revision"
		}
	} else if nextArtStatus != "published" && nextArtStatus != "ready_to_publish" && nextArtStatus != "scheduled" {
		nextArtStatus = "reviewing"
	}

	_, err = s.pool.Exec(ctx, `
		UPDATE articles
		SET draft_provider = CASE WHEN draft_provider = '' THEN $2 ELSE draft_provider END,
		    draft_model = CASE WHEN draft_model = '' THEN $3 ELSE draft_model END,
		    qa_provider = $4,
		    qa_model = $5,
		    claim_map_json = $6,
		    qa_flags_json = $7,
		    index_status = $8,
		    status = $9,
		    human_claim_checks_json = CASE WHEN $8 = 'noindex' THEN '[]'::jsonb ELSE human_claim_checks_json END,
		    updated_at = NOW()
		WHERE id = $1
	`, articleID, draftProv, draftModel, resolvedQA.Spec.ID, resolvedQA.Model, claimMapBytes, flagsBytes, nextIndexStatus, nextArtStatus)
	if err != nil {
		return UpgradedQAResult{}, fmt.Errorf("không lưu được kết quả QA vào DB: %w", err)
	}

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO qa_reviews (
			article_id, revision_number, reviewer_type, passed, quality_score,
			deterministic_checks_json, findings_json, revision_request
		) VALUES ($1, $2, 'cross_vendor_qa', $3, $4, $5, $6, $7)
	`, articleID, revCount, overallPassed, int32(finalScore), metaChecksBytes, findingsBytes, combinedRevReq)

	// Step D: Auto-publish when QA passes with 0 unresolved blocking flags!
	// If automation_settings.auto_publish_index is TRUE -> publish directly as public INDEX.
	// Otherwise if cli_loop_config.auto_publish_noindex is TRUE -> publish as NOINDEX awaiting owner approval.
	autoPublished := false
	cfg := s.GetLoopConfig(ctx)
	autoPublishIndex := false
	_ = s.pool.QueryRow(ctx, `SELECT COALESCE(auto_publish_index, FALSE) FROM automation_settings WHERE id = 1`).Scan(&autoPublishIndex)

	if overallPassed && blockingCount == 0 && s.autoPublisher != nil {
		if autoPublishIndex && (nextArtStatus != "published" || nextIndexStatus != "index") {
			if apErr := s.autoPublisher.AutoPublishIndex(ctx, articleID, createdBy); apErr == nil {
				autoPublished = true
				nextIndexStatus = "index"
				writeLog("✓ Đã tự động xuất bản & lập chỉ mục công khai (INDEX) sau khi QA chéo hãng đạt 0 cờ chặn.\n")
			} else {
				writeLog(fmt.Sprintf("⚠ Không thể tự động xuất bản index: %v\n", apErr))
			}
		} else if !autoPublishIndex && cfg.AutoPublishNoIndex && nextArtStatus != "published" {
			if apErr := s.autoPublisher.AutoPublishNoIndex(ctx, articleID, createdBy); apErr == nil {
				autoPublished = true
				nextIndexStatus = "noindex"
				writeLog("✓ Đã tự động xuất bản bài viết ở chế độ NOINDEX (chờ biên tập viên kiểm tra 3 luận điểm chính để chuyển sang INDEX).\n")
			} else {
				writeLog(fmt.Sprintf("⚠ Không thể tự động xuất bản noindex: %v\n", apErr))
			}
		}
	}

	return UpgradedQAResult{
		ArticleID:           articleID,
		Passed:              overallPassed,
		QualityScore:        finalScore,
		DraftProvider:       draftProv,
		DraftModel:          draftModel,
		DraftVendor:         resolvedQA.DraftVendor,
		QAProvider:          resolvedQA.Spec.ID,
		QAModel:             resolvedQA.Model,
		QAVendor:            resolvedQA.Vendor,
		ClaimMap:            verifiedClaims,
		VerifiedClaimsCount: verifiedCount,
		TotalClaimsCount:    len(verifiedClaims),
		Flags:               allFlags,
		BlockingFlagsCount:  blockingCount,
		RecommendationCount: len(recFlags),
		GeneralFindings:     allFindings,
		RevisionRequest:     combinedRevReq,
		AutoPublished:       autoPublished,
		IndexStatus:         nextIndexStatus,
	}, nil
}

// StartArticleFullQA launches the upgraded QA pipeline (cross-vendor QA +
// claim-level quote verification + recommendation check) in a tracked cli_run.
func (s *Service) StartArticleFullQA(
	ctx context.Context,
	articleID uuid.UUID,
	qaProviderID, qaModel string,
	createdBy pgtype.UUID,
) (CLIRun, error) {
	var draftProv, draftModel string
	if err := s.pool.QueryRow(ctx, `SELECT draft_provider, draft_model FROM articles WHERE id = $1`, articleID).Scan(&draftProv, &draftModel); err != nil {
		return CLIRun{}, fmt.Errorf("không tìm thấy bài viết: %w", err)
	}
	if draftProv == "" {
		draftProv = s.GetSettings(ctx).DefaultCLIProvider
	}
	resolved, err := s.ResolveCrossVendorQAProvider(ctx, draftProv, draftModel, qaProviderID, qaModel)
	if err != nil {
		return CLIRun{}, err
	}

	cmdSummary := fmt.Sprintf("QA chéo hãng (%s / %s)", resolved.Spec.ID, resolved.Model)
	runID := uuid.New()
	var run CLIRun
	err = s.pool.QueryRow(ctx, `
		INSERT INTO cli_runs (id, article_id, provider_id, model_used, status, command_summary, log_output, created_by)
		VALUES ($1, $2, $3, $4, 'queued', $5, $6, $7)
		RETURNING id, handoff_job_id, article_id, provider_id, model_used, status, command_summary, log_output, raw_output, error_message, started_at, finished_at, created_at
	`, runID, articleID, resolved.Spec.ID, resolved.Model, cmdSummary, "Đang khởi chạy kiểm định QA nâng cao...\n", createdBy).Scan(
		&run.ID, &run.HandoffJobID, &run.ArticleID, &run.ProviderID, &run.ModelUsed, &run.Status,
		&run.CommandSummary, &run.LogOutput, &run.RawOutput, &run.ErrorMessage,
		&run.StartedAt, &run.FinishedAt, &run.CreatedAt,
	)
	if err != nil {
		return CLIRun{}, err
	}

	runCtx, cancel := context.WithCancel(context.Background())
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
		flush := func(text string) {
			_, _ = s.pool.Exec(context.Background(), `UPDATE cli_runs SET status = 'running', log_output = $2 WHERE id = $1`, runID, text)
		}
		res, qErr := s.RunUpgradedQAForArticle(runCtx, articleID, draftProv, draftModel, qaProviderID, qaModel, createdBy, logSink, flush)
		if qErr != nil {
			st := "failed"
			if errors.Is(qErr, context.Canceled) {
				st = "canceled"
			}
			logSink.WriteString("✖ " + qErr.Error() + "\n")
			s.markRunFailed(runID, st, qErr.Error(), logSink.String(), "")
			return
		}
		rawRes, _ := json.Marshal(res)
		logSink.WriteString(fmt.Sprintf("✓ QA nâng cao hoàn tất: %d/100 · Quote khớp %d/%d · Cờ lỗi %d (khuyến nghị: %d) · index_status=%s\n",
			res.QualityScore, res.VerifiedClaimsCount, res.TotalClaimsCount, res.BlockingFlagsCount, res.RecommendationCount, res.IndexStatus))
		_, _ = s.pool.Exec(context.Background(), `
			UPDATE cli_runs SET status = 'completed', log_output = $2, raw_output = $3, error_message = '', finished_at = NOW()
			WHERE id = $1
		`, runID, logSink.String(), string(rawRes))
	}()

	return run, nil
}

// HandleRunArticleFullQA handles POST /api/admin/articles/{id}/run-full-qa.
func (s *Service) HandleRunArticleFullQA(w http.ResponseWriter, r *http.Request) {
	articleID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "article id không hợp lệ"})
		return
	}
	var body struct {
		QAProviderID string `json:"qa_provider_id"`
		QAModel      string `json:"qa_model"`
		Sync         bool   `json:"sync"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	var createdBy pgtype.UUID
	if adm, ok := auth.FromContext(r.Context()); ok {
		createdBy = pgtype.UUID{Bytes: adm.ID, Valid: true}
	}

	if body.Sync || r.URL.Query().Get("sync") == "true" {
		logSink := &cappedLogBuffer{maxBytes: maxRunLogBytes}
		res, qErr := s.RunUpgradedQAForArticle(r.Context(), articleID, "", "", body.QAProviderID, body.QAModel, createdBy, logSink, nil)
		if qErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": qErr.Error(), "log_output": logSink.String()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"qa": res, "log_output": logSink.String()})
		return
	}

	run, err := s.StartArticleFullQA(r.Context(), articleID, body.QAProviderID, body.QAModel, createdBy)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"run": run})
}

// HandleResolveArticleQAFlag handles PATCH /api/admin/articles/{id}/qa-flags/{flagId}
// allowing an editor to mark a flag resolved (e.g. after manually removing an unverified claim).
func (s *Service) HandleResolveArticleQAFlag(w http.ResponseWriter, r *http.Request) {
	articleID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "article id không hợp lệ"})
		return
	}
	flagID := strings.TrimSpace(chi.URLParam(r, "flagId"))
	var body struct {
		Resolved       bool   `json:"resolved"`
		ResolutionNote string `json:"resolution_note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON không hợp lệ"})
		return
	}

	var flagsRaw []byte
	if err := s.pool.QueryRow(ctxFromReq(r), `SELECT qa_flags_json FROM articles WHERE id = $1`, articleID).Scan(&flagsRaw); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "không tìm thấy bài viết"})
		return
	}
	flags := pipeline.ParseQAFlags(flagsRaw)
	found := false
	for i := range flags {
		if flags[i].ID == flagID {
			flags[i].Resolved = body.Resolved
			flags[i].ResolutionNote = strings.TrimSpace(body.ResolutionNote)
			found = true
			break
		}
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "không tìm thấy cờ QA"})
		return
	}
	nextBytes, _ := json.Marshal(flags)
	if _, err := s.pool.Exec(ctxFromReq(r), `UPDATE articles SET qa_flags_json = $2, updated_at = NOW() WHERE id = $1`, articleID, nextBytes); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"qa_flags":                flags,
		"unresolved_blocking_cnt": pipeline.CountUnresolvedBlockingFlags(nextBytes),
	})
}

func ctxFromReq(r *http.Request) context.Context {
	return r.Context()
}
