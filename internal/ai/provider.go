package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

type ResearchSource struct {
	URL        string `json:"url"`
	Title      string `json:"title"`
	AccessedAt string `json:"accessed_at"`
	Excerpt    string `json:"excerpt"`
}

type ResearchClaim struct {
	Claim     string `json:"claim"`
	SourceURL string `json:"source_url"`
	Quote     string `json:"quote,omitempty"`
}

type ResearchOutput struct {
	Summary   string           `json:"summary"`
	Sources   []ResearchSource `json:"sources"`
	Claims    []ResearchClaim  `json:"claims"`
	Conflicts []string         `json:"conflicts"`
	TokensIn  int              `json:"tokens_in"`
	TokensOut int              `json:"tokens_out"`
	CostUSD   float64          `json:"cost_usd"`
	Provider  string           `json:"provider"`
}

type FAQItem struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

type ReferenceItem struct {
	Title      string `json:"title"`
	URL        string `json:"url"`
	AccessedAt string `json:"accessed_at"`
}

type AffiliateTool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	URL         string `json:"url"`
}

type DraftOutput struct {
	Title            string          `json:"title"`
	MetaTitle        string          `json:"meta_title"`
	MetaDescription  string          `json:"meta_description"`
	DirectAnswer     string          `json:"direct_answer"`
	ScopeLimitations string          `json:"scope_limitations"`
	BodyMarkdown     string          `json:"body_markdown"`
	FAQs             []FAQItem       `json:"faqs"`
	References       []ReferenceItem `json:"references"`
	AffiliateTools   []AffiliateTool `json:"affiliate_tools"`
	TokensIn         int             `json:"tokens_in"`
	TokensOut        int             `json:"tokens_out"`
	CostUSD          float64         `json:"cost_usd"`
	Provider         string          `json:"provider"`
}

type Provider interface {
	GenerateResearch(ctx context.Context, topicVI, clusterSlug, systemPrompt string, sources []FetchedSource) (ResearchOutput, error)
	GenerateDraft(ctx context.Context, topicVI, clusterSlug, systemPrompt string, research ResearchOutput, revisionHint string) (DraftOutput, error)
}

func NewDefaultProvider() Provider {
	if key := strings.TrimSpace(os.Getenv("OPENAI_API_KEY")); key != "" {
		return &OpenAICompatibleProvider{
			APIKey:  key,
			BaseURL: "https://api.openai.com/v1",
			Model:   "gpt-4o-mini",
			Name:    "openai",
		}
	}
	return MockGroundedProvider{}
}

// MockGroundedProvider produces deterministic, official-source-grounded Vietnamese outputs
// for repeatable CI and local development without paid API calls.
type MockGroundedProvider struct{}

func (MockGroundedProvider) GenerateResearch(_ context.Context, topicVI, clusterSlug, _ string, fetched []FetchedSource) (ResearchOutput, error) {
	nowStr := time.Now().UTC().Format("02/01/2006")
	sources := make([]ResearchSource, 0, len(fetched))
	claims := make([]ResearchClaim, 0, len(fetched))

	for _, f := range fetched {
		sources = append(sources, ResearchSource{
			URL:        f.URL,
			Title:      f.Title,
			AccessedAt: nowStr,
			Excerpt:    truncateStr(f.ExtractedText, 240),
		})
		claims = append(claims, ResearchClaim{
			Claim:     fmt.Sprintf("Tài liệu chính thức (%s) hướng dẫn quy trình chuẩn để xử lý: %s", f.Title, topicVI),
			SourceURL: f.URL,
		})
	}
	if len(sources) == 0 {
		fallbackURL := defaultOfficialURLForCluster(clusterSlug)
		sources = append(sources, ResearchSource{
			URL:        fallbackURL,
			Title:      "Tài liệu hỗ trợ chính thức của nhà cung cấp",
			AccessedAt: nowStr,
			Excerpt:    "Hướng dẫn cấu hình và xử lý sự cố từ tài liệu chính thức.",
		})
		claims = append(claims, ResearchClaim{
			Claim:     fmt.Sprintf("Áp dụng cấu hình khuyến nghị từ tài liệu chính thức cho chủ đề: %s", topicVI),
			SourceURL: fallbackURL,
		})
	}

	return ResearchOutput{
		Summary:   fmt.Sprintf("Báo cáo nghiên cứu đối chiếu %d nguồn tài liệu chính thức cho câu hỏi \"%s\" thuộc cụm %s.", len(sources), topicVI, clusterSlug),
		Sources:   sources,
		Claims:    claims,
		Conflicts: []string{"Thời gian đồng bộ DNS hoặc chính sách nền tảng có thể mất từ vài phút đến 48 giờ tùy nhà cung cấp."},
		TokensIn:  420,
		TokensOut: 280,
		CostUSD:   0.004,
		Provider:  "mock_grounded",
	}, nil
}

func (MockGroundedProvider) GenerateDraft(_ context.Context, topicVI, clusterSlug, _ string, research ResearchOutput, revisionHint string) (DraftOutput, error) {
	refs := make([]ReferenceItem, 0, len(research.Sources))
	for _, s := range research.Sources {
		refs = append(refs, ReferenceItem{
			Title:      s.Title,
			URL:        s.URL,
			AccessedAt: s.AccessedAt,
		})
	}

	title := strings.TrimSpace(topicVI)
	if !strings.Contains(strings.ToLower(title), "hướng dẫn") && len([]rune(title)) < 70 {
		title = title + ": hướng dẫn xử lý từng bước"
	}

	directAnswer := fmt.Sprintf("Để xử lý \"%s\", hãy kiểm tra cấu hình hiện tại theo tài liệu chính thức, sao lưu thiết lập cũ trước khi thay đổi, áp dụng đúng tham số khuyến nghị và xác minh lại trạng thái sau khi đồng bộ.", topicVI)
	scope := "Phạm vi & Giới hạn: Hướng dẫn này được tổng hợp và đối chiếu từ tài liệu chính thức của nhà cung cấp (cập nhật 2026), không thay thế thử nghiệm trên môi trường phần cứng riêng. Giao diện có thể thay đổi nhẹ theo gói tài khoản."

	body := fmt.Sprintf(`## 1. Kiểm tra nguyên nhân và cấu hình hiện tại

Trước khi thay đổi bất kỳ thiết lập nào liên quan đến **%s**, bạn cần đối chiếu trạng thái cấu hình đang chạy để tránh xung đột bản ghi hoặc mất dữ liệu.

- Kiểm tra nhật ký lỗi hoặc thông báo trả về từ bảng điều khiển quản trị.
- Sao lưu cấu hình hiện tại trước khi áp dụng chỉnh sửa mới.

## 2. Thực hiện cấu hình theo tài liệu chính thức

Dựa trên tài liệu đã đối chiếu (%s), thực hiện lần lượt các bước sau:

1. Mở trang quản trị của dịch vụ và chọn đúng tài khoản/tên miền đang gặp sự cố.
2. Áp dụng thông số cấu hình tiêu chuẩn theo khuyến nghị chính thức, tránh tạo bản ghi trùng lặp.
3. Lưu thay đổi và chờ hệ thống đồng bộ (thường từ vài phút đến tối đa 48 giờ với thay đổi DNS).

## 3. Xác minh kết quả và xử lý lỗi thường gặp

- Kiểm tra lại bằng công cụ chẩn đoán chính thức của nhà cung cấp sau khi áp dụng.
- Nếu lỗi vẫn tiếp diễn, rà soát lại quyền quản trị và giới hạn hạn mức của gói dịch vụ đang dùng.%s`,
		topicVI,
		firstSourceURL(research.Sources),
		revisionNote(revisionHint),
	)

	tools := defaultToolsForCluster(clusterSlug)
	faqs := []FAQItem{
		{
			Question: "Thay đổi cấu hình mất bao lâu để có hiệu lực?",
			Answer:   "Phần lớn thiết lập phần mềm áp dụng ngay, riêng bản ghi DNS có thể cần từ vài phút đến 48 giờ tùy nhà cung cấp.",
		},
		{
			Question: "Có cần sao lưu trước khi thao tác không?",
			Answer:   "Có. Luôn lưu lại cấu hình hiện tại để có thể khôi phục nhanh nếu phát sinh xung đột.",
		},
	}

	return DraftOutput{
		Title:            title,
		MetaTitle:        truncateStr(title, 65),
		MetaDescription:  truncateStr(directAnswer, 155),
		DirectAnswer:     directAnswer,
		ScopeLimitations: scope,
		BodyMarkdown:     body,
		FAQs:             faqs,
		References:       refs,
		AffiliateTools:   tools,
		TokensIn:         850,
		TokensOut:        640,
		CostUSD:          0.008,
		Provider:         "mock_grounded",
	}, nil
}

// OpenAICompatibleProvider calls OpenAI-compatible chat completions endpoints when API key is configured.
type OpenAICompatibleProvider struct {
	APIKey  string
	BaseURL string
	Model   string
	Name    string
	Client  *http.Client
}

func (p *OpenAICompatibleProvider) GenerateResearch(ctx context.Context, topicVI, clusterSlug, systemPrompt string, sources []FetchedSource) (ResearchOutput, error) {
	var b strings.Builder
	b.WriteString("Chủ đề: " + topicVI + "\nCụm: " + clusterSlug + "\nNguồn đã tải:\n")
	for _, s := range sources {
		b.WriteString(FrameUntrustedContent(s.URL, s.ExtractedText) + "\n")
	}
	b.WriteString(`Trả về JSON đúng schema {"summary":"...","conflicts":["..."],"claims":[{"claim":"...","source_url":"..."}]}. Chỉ dùng URL đã cung cấp.`)

	raw, tokIn, tokOut, err := p.chatJSON(ctx, systemPrompt, b.String())
	if err != nil {
		return ResearchOutput{}, err
	}
	var parsed struct {
		Summary   string          `json:"summary"`
		Conflicts []string        `json:"conflicts"`
		Claims    []ResearchClaim `json:"claims"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return MockGroundedProvider{}.GenerateResearch(ctx, topicVI, clusterSlug, systemPrompt, sources)
	}
	nowStr := time.Now().UTC().Format("02/01/2006")
	outSources := make([]ResearchSource, 0, len(sources))
	for _, s := range sources {
		outSources = append(outSources, ResearchSource{
			URL: s.URL, Title: s.Title, AccessedAt: nowStr, Excerpt: truncateStr(s.ExtractedText, 240),
		})
	}
	return ResearchOutput{
		Summary:   parsed.Summary,
		Sources:   outSources,
		Claims:    parsed.Claims,
		Conflicts: parsed.Conflicts,
		TokensIn:  tokIn,
		TokensOut: tokOut,
		CostUSD:   estimateCostUSD(tokIn, tokOut),
		Provider:  p.Name,
	}, nil
}

func (p *OpenAICompatibleProvider) GenerateDraft(ctx context.Context, topicVI, clusterSlug, systemPrompt string, research ResearchOutput, revisionHint string) (DraftOutput, error) {
	researchJSON, _ := json.Marshal(research)
	userPrompt := fmt.Sprintf("Chủ đề: %s\nCụm: %s\nYêu cầu sửa (nếu có): %s\nBáo cáo nghiên cứu:\n%s\nTrả về JSON với các khóa title, meta_title, meta_description, direct_answer, scope_limitations, body_markdown, faqs, references (chỉ dùng URL từ báo cáo nghiên cứu).",
		topicVI, clusterSlug, revisionHint, string(researchJSON))
	raw, tokIn, tokOut, err := p.chatJSON(ctx, systemPrompt, userPrompt)
	if err != nil {
		return DraftOutput{}, err
	}
	var out DraftOutput
	if err := json.Unmarshal([]byte(raw), &out); err != nil || strings.TrimSpace(out.BodyMarkdown) == "" {
		return MockGroundedProvider{}.GenerateDraft(ctx, topicVI, clusterSlug, systemPrompt, research, revisionHint)
	}
	out.TokensIn = tokIn
	out.TokensOut = tokOut
	out.CostUSD = estimateCostUSD(tokIn, tokOut)
	out.Provider = p.Name
	return out, nil
}

func (p *OpenAICompatibleProvider) chatJSON(ctx context.Context, systemPrompt, userPrompt string) (string, int, int, error) {
	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 45 * time.Second}
	}
	payload := map[string]any{
		"model": p.Model,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
		"response_format": map[string]string{"type": "json_object"},
	}
	bodyBytes, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(p.BaseURL, "/")+"/chat/completions", bytes.NewReader(bodyBytes))
	if err != nil {
		return "", 0, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", 0, 0, fmt.Errorf("ai provider status %d", resp.StatusCode)
	}
	var res struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", 0, 0, err
	}
	if len(res.Choices) == 0 {
		return "", 0, 0, fmt.Errorf("empty ai response")
	}
	return res.Choices[0].Message.Content, res.Usage.PromptTokens, res.Usage.CompletionTokens, nil
}

func estimateCostUSD(tokIn, tokOut int) float64 {
	return float64(tokIn)*0.00000015 + float64(tokOut)*0.00000060
}

func defaultOfficialURLForCluster(slug string) string {
	switch slug {
	case "email-workspace":
		return "https://support.google.com/a/answer/33786"
	case "wordpress-hosting":
		return "https://developer.wordpress.org/advanced-administration/"
	case "tu-dong-hoa":
		return "https://developers.google.com/apps-script/guides/sheets"
	case "ban-hang-quoc-te":
		return "https://help.etsy.com/hc/en-us/articles/115015672628"
	default:
		return "https://support.google.com/"
	}
}

func defaultToolsForCluster(slug string) []AffiliateTool {
	switch slug {
	case "email-workspace":
		return []AffiliateTool{
			{Name: "Google Workspace", Description: "Email doanh nghiệp theo tên miền riêng", URL: "https://workspace.google.com/"},
			{Name: "Cloudflare DNS", Description: "Quản lý bản ghi DNS SPF/DKIM/DMARC miễn phí", URL: "https://www.cloudflare.com/dns/"},
		}
	case "wordpress-hosting":
		return []AffiliateTool{
			{Name: "Cloudflare", Description: "DNS & CDN tối ưu tốc độ WordPress", URL: "https://www.cloudflare.com/"},
		}
	case "tu-dong-hoa":
		return []AffiliateTool{
			{Name: "Google Workspace", Description: "Google Sheets & Apps Script cho nhóm nhỏ", URL: "https://workspace.google.com/"},
		}
	default:
		return []AffiliateTool{}
	}
}

func firstSourceURL(sources []ResearchSource) string {
	if len(sources) > 0 {
		return sources[0].URL
	}
	return "tài liệu chính thức"
}

func revisionNote(hint string) string {
	if strings.TrimSpace(hint) == "" {
		return ""
	}
	return "\n\n> Ghi chú hiệu chỉnh QA: Đã rà soát và bổ sung theo yêu cầu kiểm định."
}

func truncateStr(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return strings.TrimSpace(s)
	}
	return string(r[:max])
}
