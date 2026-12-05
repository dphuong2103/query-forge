package handoff

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/orca/query-forge/internal/ai"
)

const (
	StepQueryMapping       = "query_mapping"
	StepScoringClassifiers = "scoring_classifiers"
	StepResearch           = "research"
	StepDraft              = "draft"
	StepQA                 = "qa"

	FormatJSON                = "json"
	FormatMarkdownFrontmatter = "markdown_frontmatter"

	MaxBatchSize = 20
)

func ExpectedFormatForStep(step string) string {
	if step == StepDraft {
		return FormatMarkdownFrontmatter
	}
	return FormatJSON
}

func IsValidStep(step string) bool {
	switch step {
	case StepQueryMapping, StepScoringClassifiers, StepResearch, StepDraft, StepQA:
		return true
	default:
		return false
	}
}

type QueryMappingTopicItem struct {
	TopicID          uuid.UUID `json:"topic_id"`
	OriginalQuestion string    `json:"original_question"`
	CurrentQueryVI   string    `json:"current_query_vi"`
	ClusterSlug      string    `json:"cluster_slug"`
}

type ScoringTopicItem struct {
	TopicID          uuid.UUID `json:"topic_id"`
	OriginalQuestion string    `json:"original_question"`
	CanonicalQueryVI string    `json:"canonical_query_vi"`
	ClusterSlug      string    `json:"cluster_slug"`
	HasAIOverview    bool      `json:"has_ai_overview"`
	SERPSummary      string    `json:"serp_summary"`
	OfficialURL      string    `json:"official_url"`
}

type DraftContext struct {
	TopicID          uuid.UUID           `json:"topic_id"`
	CanonicalQueryVI string              `json:"canonical_query_vi"`
	UserExample      string              `json:"user_example,omitempty"`
	ClusterSlug      string              `json:"cluster_slug"`
	ClusterName      string              `json:"cluster_name"`
	Summary          string              `json:"summary"`
	Sources          []ai.ResearchSource `json:"sources"`
	Claims           []ai.ResearchClaim  `json:"claims"`
	Conflicts        []string            `json:"conflicts"`
	InternalLinks    []map[string]string `json:"internal_links"`
}

type QAContext struct {
	ArticleID        uuid.UUID           `json:"article_id"`
	Title            string              `json:"title"`
	Slug             string              `json:"slug"`
	DirectAnswer     string              `json:"direct_answer"`
	ScopeLimitations string              `json:"scope_limitations"`
	BodyMarkdown     string              `json:"body_markdown"`
	References       []ai.ReferenceItem  `json:"references"`
	AllowedSources   []ai.ResearchSource `json:"allowed_sources"`
}

const llmOutputDirective = "> **Yêu cầu đầu ra:** Chỉ trả về đúng kết quả theo định dạng bắt buộc ở cuối yêu cầu này — không thêm lời mở đầu, không giải thích ngoài lề, không đọc hay chỉnh sửa tệp cục bộ."

func BuildQueryMappingPack(jobID uuid.UUID, systemPrompt string, clusterSlugs []string, items []QueryMappingTopicItem) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# QueryForge Prompt Pack — Bước 1: Ánh xạ truy vấn Tiếng Việt (`query_mapping`)\n\n")
	fmt.Fprintf(&b, "- **Job ID (Bắt buộc giữ nguyên):** `%s`\n", jobID.String())
	fmt.Fprintf(&b, "- **Số lượng mục trong batch:** %d (tối đa %d mục/pack)\n", len(items), MaxBatchSize)
	fmt.Fprintf(&b, "- **Các cụm chủ đề hợp lệ:** `%s`\n\n", strings.Join(clusterSlugs, "`, `"))
	b.WriteString(llmOutputDirective + "\n\n")

	if strings.TrimSpace(systemPrompt) != "" {
		b.WriteString("## Hướng dẫn hệ thống\n\n" + strings.TrimSpace(systemPrompt) + "\n\n")
	}

	b.WriteString("## Nhiệm vụ\n\n")
	b.WriteString("Chuẩn hóa từng câu hỏi gốc sang truy vấn tìm kiếm tiếng Việt tự nhiên (`canonical_query_vi`), chọn `search_intent` (`troubleshooting`, `configuration`, `how_to`, hoặc `comparison`) và chọn `cluster_slug` phù hợp nhất.\n\n")

	b.WriteString("## Danh sách câu hỏi cần ánh xạ\n\n")
	for i, it := range items {
		fmt.Fprintf(&b, "### Mục %d\n- `topic_id`: `%s`\n- Câu hỏi gốc: %s\n- Truy vấn hiện tại: %s\n- Cụm gợi ý: `%s`\n\n",
			i+1, it.TopicID.String(), it.OriginalQuestion, it.CurrentQueryVI, it.ClusterSlug)
	}

	b.WriteString("## Định dạng đầu ra BẮT BUỘC (CHỈ TRẢ VỀ JSON HỢP LỆ)\n\n```json\n")
	sampleID := uuid.Nil.String()
	if len(items) > 0 {
		sampleID = items[0].TopicID.String()
	}
	fmt.Fprintf(&b, `{
  "job_id": "%s",
  "items": [
    {
      "topic_id": "%s",
      "canonical_query_vi": "truy vấn tiếng Việt tự nhiên người dùng gõ trên Google",
      "search_intent": "troubleshooting",
      "cluster_slug": "email-workspace"
    }
  ]
}
`, jobID.String(), sampleID)
	b.WriteString("```\n")
	return b.String()
}

func BuildScoringClassifiersPack(jobID uuid.UUID, systemPrompt string, items []ScoringTopicItem) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# QueryForge Prompt Pack — Bước 2: Phân loại & Chấm điểm [AI Est] (`scoring_classifiers`)\n\n")
	fmt.Fprintf(&b, "- **Job ID (Bắt buộc giữ nguyên):** `%s`\n", jobID.String())
	fmt.Fprintf(&b, "- **Số lượng mục trong batch:** %d (tối đa %d mục/pack)\n", len(items), MaxBatchSize)
	fmt.Fprintf(&b, "- **Lưu ý nguồn gốc dữ liệu:** Mọi điểm số bạn xuất ra sẽ được gắn nhãn **`[AI Est]`** (ước tính AI), KHÔNG thay thế dữ liệu SERP đo lường từ DataForSEO.\n\n")
	b.WriteString(llmOutputDirective + "\n\n")

	if strings.TrimSpace(systemPrompt) != "" {
		b.WriteString("## Hướng dẫn hệ thống\n\n" + strings.TrimSpace(systemPrompt) + "\n\n")
	}

	b.WriteString("## Thang điểm ước tính AI (`[AI Est]`) cho mỗi chủ đề\n\n")
	b.WriteString("- `vn_serp_gap_ai_est` (**0–10**): Mức độ khoảng trống chất lượng nội dung VN (dịch máy, sơ sài, thiếu bước thực hành).\n")
	b.WriteString("- `competition_aio_ai_est` (**0–5**): Khả năng sống sót trước Google AI Overviews (cần cấu hình nhiều bước -> điểm cao).\n")
	b.WriteString("- `official_value_add_ai_est` (**0–7**): Khả năng bổ sung hướng dẫn thực tế, lệnh copy-paste, xử lý lỗi từ tài liệu chính thức.\n")
	b.WriteString("- `vn_monetization_ai_est` (**0–10**): Mức độ gắn kết tự nhiên với affiliate / SaaS / hosting tại Việt Nam.\n")
	b.WriteString("- `reviewer_effort_ai_est` (**0–5**): Độ dễ kiểm chứng trong <= 15–20 phút (5 = rất dễ kiểm chứng theo docs chính thức).\n\n")

	b.WriteString("## Danh sách chủ đề cần chấm điểm [AI Est]\n\n")
	for i, it := range items {
		fmt.Fprintf(&b, "### Mục %d\n- `topic_id`: `%s`\n- Cụm: `%s`\n- Câu hỏi gốc: %s\n- Truy vấn VN: %s\n- AI Overview trên SERP VN: `%v`\n- Tài liệu chính thức: %s\n- Tóm tắt SERP đo lường: %s\n\n",
			i+1, it.TopicID.String(), it.ClusterSlug, it.OriginalQuestion, it.CanonicalQueryVI, it.HasAIOverview, it.OfficialURL, it.SERPSummary)
	}

	sampleID := uuid.Nil.String()
	if len(items) > 0 {
		sampleID = items[0].TopicID.String()
	}
	b.WriteString("## Định dạng đầu ra BẮT BUỘC (CHỈ TRẢ VỀ JSON HỢP LỆ)\n\n```json\n")
	fmt.Fprintf(&b, `{
  "job_id": "%s",
  "items": [
    {
      "topic_id": "%s",
      "vn_serp_gap_ai_est": 8,
      "competition_aio_ai_est": 4,
      "official_value_add_ai_est": 6,
      "vn_monetization_ai_est": 8,
      "reviewer_effort_ai_est": 5,
      "monetization_note": "Gợi ý công cụ/affiliate phù hợp tại VN",
      "rationale": "Giải thích ngắn gọn lý do chấm điểm"
    }
  ]
}
`, jobID.String(), sampleID)
	b.WriteString("```\n")
	return b.String()
}

func BuildResearchPack(jobID, topicID uuid.UUID, topicVI, clusterSlug, systemPrompt, userExample string, sources []ai.FetchedSource) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# QueryForge Prompt Pack — Bước 3: Nghiên cứu tài liệu chính thức (`research`)\n\n")
	fmt.Fprintf(&b, "- **Job ID (Bắt buộc giữ nguyên):** `%s`\n", jobID.String())
	fmt.Fprintf(&b, "- **Topic ID (Bắt buộc giữ nguyên):** `%s`\n", topicID.String())
	fmt.Fprintf(&b, "- **Chủ đề tiếng Việt:** %s\n", topicVI)
	fmt.Fprintf(&b, "- **Cụm chủ đề:** `%s`\n\n", clusterSlug)
	b.WriteString(llmOutputDirective + "\n\n")

	if strings.TrimSpace(userExample) != "" {
		b.WriteString("## Ví dụ thực tế / Ngữ cảnh cụ thể từ người dùng\n\n")
		b.WriteString(strings.TrimSpace(userExample) + "\n\n")
		b.WriteString("*Hãy ưu tiên tra cứu tài liệu chính thức giải quyết trực tiếp tình huống thực tế trên (mã lỗi, cấu hình, điều kiện cụ thể).*\n\n")
	}

	if strings.TrimSpace(systemPrompt) != "" {
		b.WriteString("## Hướng dẫn hệ thống\n\n" + strings.TrimSpace(systemPrompt) + "\n\n")
	}

	b.WriteString("## Research Skill — Quy trình tự tìm & kiểm chứng nguồn chính thức\n\n")
	b.WriteString("Hãy đóng vai **chuyên viên nghiên cứu kỹ thuật cấp cao** cho *Hỏi Đúng Chỗ* và thực hiện đúng 4 bước sau:\n")
	b.WriteString("1. **Tự tìm kiếm web trực tiếp (Live Web Search):** Chủ động tìm **2–5 trang tài liệu chính thức (primary/official docs)** trả lời trực diện cho chủ đề trên — ưu tiên trung tâm trợ giúp chính hãng (ví dụ: `support.google.com`, `learn.microsoft.com`, `developers.cloudflare.com`, `datatracker.ietf.org`, `docs.stripe.com`, `payoneer.custhelp.com`, `wordpress.org/documentation`, `docs.n8n.io`, tài liệu chính thức của nhà cung cấp).\n")
	b.WriteString("2. **Loại bỏ nguồn kém tin cậy:** KHÔNG trích dẫn blog SEO, diễn đàn hỏi đáp (Reddit, Quora, StackExchange), mạng xã hội (Facebook, X/Twitter, TikTok, Medium, YouTube) hoặc URL tự suy đoán không tồn tại.\n")
	b.WriteString("3. **Đọc sâu & rút ra 4–8 luận điểm kỹ thuật cụ thể (`claims`):** Ghi rõ con số giới hạn thực tế (ký tự, lookup, dung lượng, thời hạn), cú pháp cấu hình/DNS/lệnh chính xác, tên mục giao diện thực tế, mã lỗi phổ biến và cách khắc phục. KHÔNG bịa đặt trải nghiệm thử nghiệm vật lý trực tiếp.\n")
	b.WriteString("4. **Kiểm tra chéo & ghi nhận giới hạn (`conflicts`):** Nêu rõ khác biệt theo gói dịch vụ (Free vs Business/Workspace), phiên bản phần mềm hoặc giới hạn áp dụng tại Việt Nam (nếu có).\n\n")

	allowedFirst := "https://support.google.com/a/answer/33786"
	if len(sources) > 0 {
		b.WriteString("## Tài liệu gợi ý ban đầu (tùy chọn — hãy tự tìm thêm nguồn chính thức sâu hơn nếu đoạn trích chưa trả lời đủ chủ đề)\n\n")
		for i, s := range sources {
			if i == 0 && strings.TrimSpace(s.URL) != "" {
				allowedFirst = s.URL
			}
			fmt.Fprintf(&b, "### Gợi ý %d: %s\n- **URL:** `%s`\n\n%s\n\n",
				i+1, s.Title, s.URL, ai.FrameUntrustedContent(s.URL, s.ExtractedText))
		}
	}

	b.WriteString("## Định dạng đầu ra BẮT BUỘC (CHỈ TRẢ VỀ JSON HỢP LỆ)\n\n")
	b.WriteString("**Lưu ý trung thực:** Nếu sau khi tìm web vẫn **không đủ tài liệu chính thức đáng tin cậy** hoặc chủ đề quá mơ hồ/lỗi thời để kết luận chính xác, KHÔNG được bịa đặt — hãy trả về `\"status\": \"insufficient_data\"` (hoặc `\"blocked\"`) kèm `\"reason\"` và `\"suggested_action\"` để hệ thống báo cho admin.\n\n```json\n")
	fmt.Fprintf(&b, `{
  "job_id": "%s",
  "topic_id": "%s",
  "status": "ok",
  "reason": "",
  "suggested_action": "",
  "summary": "Tóm tắt súc tích bằng tiếng Việt câu trả lời cốt lõi dựa trên các tài liệu chính thức vừa tìm được.",
  "sources": [
    {
      "url": "%s",
      "title": "Tiêu đề chính xác của trang tài liệu chính thức",
      "excerpt": "Tóm tắt 1-2 câu nội dung kỹ thuật trích từ trang này"
    }
  ],
  "claims": [
    {
      "claim": "Luận điểm kỹ thuật cụ thể (kèm con số/cú pháp/menu/thời hạn/bước thực hiện chính xác)",
      "source_url": "%s",
      "quote": "Trích dẫn nguyên văn copy chính xác từng chữ (ngôn ngữ gốc) từ trang nguồn ở trên chứng minh luận điểm này"
    }
  ],
  "conflicts": [
    "Khác biệt theo phiên bản, gói tài khoản hoặc giới hạn áp dụng (nếu có)"
  ]
}
`, jobID.String(), topicID.String(), allowedFirst, allowedFirst)
	b.WriteString("```\n")
	return b.String()
}

func BuildDraftPack(jobID uuid.UUID, systemPrompt string, ctx DraftContext) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# QueryForge Prompt Pack — Bước 4: Viết bản nháp bài viết Tiếng Việt (`draft`)\n\n")
	fmt.Fprintf(&b, "- **Job ID (Bắt buộc giữ nguyên trong front-matter):** `%s`\n", jobID.String())
	fmt.Fprintf(&b, "- **Topic ID (Bắt buộc giữ nguyên trong front-matter):** `%s`\n", ctx.TopicID.String())
	fmt.Fprintf(&b, "- **Chủ đề:** %s\n", ctx.CanonicalQueryVI)
	fmt.Fprintf(&b, "- **Cụm:** %s (`/%s/`)\n\n", ctx.ClusterName, ctx.ClusterSlug)
	b.WriteString(llmOutputDirective + "\n\n")

	if strings.TrimSpace(systemPrompt) != "" {
		b.WriteString("## Hướng dẫn biên tập\n\n" + strings.TrimSpace(systemPrompt) + "\n\n")
	}

	if strings.TrimSpace(ctx.UserExample) != "" {
		b.WriteString("## Ví dụ thực tế cần lồng ghép & giải quyết trực tiếp trong bài\n\n")
		b.WriteString(strings.TrimSpace(ctx.UserExample) + "\n\n")
		b.WriteString("*Yêu cầu:* Hãy giải quyết trực tiếp tình huống thực tế này trong bài viết (có thể trình bày thành mục ví dụ minh họa / cách xử lý cho trường hợp cụ thể dựa trên tài liệu chính thức, nhưng KHÔNG bịa đặt rằng tác giả đã thử nghiệm vật lý trực tiếp).\n\n")
	}

	b.WriteString("## Tóm tắt nghiên cứu & Danh sách URL được phép trích dẫn\n\n")
	b.WriteString(ctx.Summary + "\n\n")
	firstURL := ""
	for i, s := range ctx.Sources {
		if i == 0 {
			firstURL = s.URL
		}
		fmt.Fprintf(&b, "- **%s**: `%s` (Truy cập: %s)\n", s.Title, s.URL, s.AccessedAt)
	}
	b.WriteString("\n### Luận điểm & Trích dẫn gốc từ báo cáo nghiên cứu\n")
	for _, c := range ctx.Claims {
		if strings.TrimSpace(c.Quote) != "" {
			fmt.Fprintf(&b, "- %s (`%s`) — Quote: \"%s\"\n", c.Claim, c.SourceURL, strings.TrimSpace(c.Quote))
		} else {
			fmt.Fprintf(&b, "- %s (`%s`)\n", c.Claim, c.SourceURL)
		}
	}
	if len(ctx.Conflicts) > 0 {
		b.WriteString("\n### Lưu ý / Giới hạn cần nêu rõ\n")
		for _, cf := range ctx.Conflicts {
			fmt.Fprintf(&b, "- %s\n", cf)
		}
	}
	if len(ctx.InternalLinks) > 0 {
		b.WriteString("\n### Gợi ý liên kết nội bộ cùng cụm (tùy chọn chèn tự nhiên)\n")
		for _, lnk := range ctx.InternalLinks {
			fmt.Fprintf(&b, "- [%s](%s)\n", lnk["title"], lnk["href"])
		}
	}

	b.WriteString("\n## Chuẩn tiếng Việt tự nhiên (Vietnamizer · `enterprise-technical` / `technical-guide`)\n")
	b.WriteString("- Áp dụng bộ quy tắc của skill **vietnamizer** đã cài sẵn (card `technical-guide`): giọng trung tính, chính xác, hướng hành động; điều kiện trước hành động, mỗi bước một thao tác rõ ràng.\n")
	b.WriteString("- Tránh văn dịch sát kiểu tiếng Anh (bị động thừa, danh hóa nặng, cụm mở đầu kiểu trợ lý AI, gạch ngang/dấu hai chấm lạm dụng giữa câu).\n")
	b.WriteString("- Giữ nguyên thuật ngữ/lệnh/nhãn UI/tên trường kỹ thuật (`SPF`, `DKIM`, `TXT`, `Etsy Payments`, `Verification Center`...) và không đổi bất kỳ URL/frontmatter/khối mã nào.\n")

	b.WriteString("\n## Checklist tự kiểm trước khi xuất bản nháp\n")
	b.WriteString("- [ ] Tiếng Việt tự nhiên, không dịch máy, trả lời trực diện ngay trong `direct_answer`.\n")
	b.WriteString("- [ ] Có mục `scope_limitations` nêu rõ phạm vi và giới hạn (tổng hợp tài liệu chính thức, không thử nghiệm vật lý).\n")
	b.WriteString("- [ ] Tối thiểu 2 tiêu đề `##` và tối thiểu 120 từ nội dung thực tế, có ví dụ / khối mã khi hữu ích.\n")
	b.WriteString("- [ ] Bảng `## Claims-to-Sources` có đủ 3 cột `| Claim | Source URL | Supporting Quote |` cho **MỌI** khẳng định sự thật (con số, giới hạn, đường dẫn menu, thời hạn, câu lệnh, bản ghi DNS). Cột `Supporting Quote` PHẢI là trích dẫn **nguyên văn đúng từng chữ** từ trang nguồn gốc (không tự diễn giải, không dịch) để hệ thống kiểm tra tự động bằng so khớp chuỗi.\n")
	b.WriteString("- [ ] Mọi URL trong bảng `## Claims-to-Sources` đều nằm chính xác trong danh sách URL ở trên.\n\n")

	b.WriteString("## Định dạng đầu ra BẮT BUỘC (Markdown có YAML front-matter + bảng `## Claims-to-Sources`)\n\n")
	b.WriteString("**Lưu ý trung thực:** Nếu báo cáo nghiên cứu trên **chưa đủ dữ liệu kỹ thuật** để viết một bài hướng dẫn chính xác, KHÔNG bịa thêm kiến thức ngoài nguồn — hãy trả về JSON `{\"job_id\":\"" + jobID.String() + "\",\"topic_id\":\"" + ctx.TopicID.String() + "\",\"status\":\"insufficient_data\",\"reason\":\"Nêu rõ thiếu dữ liệu gì\",\"suggested_action\":\"Gợi ý cho admin\"}`.\n\n")
	b.WriteString("````markdown\n")
	fmt.Fprintf(&b, `---
job_id: %s
topic_id: %s
slug: huong-dan-ky-thuat-slug-khong-dau
title: Tiêu đề SEO tiếng Việt rõ ràng, thực tế
meta_title: Tiêu đề Meta (<= 60 ký tự)
meta_description: Mô tả Meta ngắn gọn (120-155 ký tự) nêu đúng giá trị bài viết.
direct_answer: Trả lời trực tiếp giải pháp trong 2-4 câu ngắn gọn, chính xác theo tài liệu chính thức.
scope_limitations: Hướng dẫn tổng hợp từ tài liệu chính thức; không bao gồm thử nghiệm phần cứng thực tế hay tư vấn pháp lý/tài chính.
tags: [%s, huong-dan]
---

## 1. Nguyên nhân và điều kiện cần kiểm tra

Trình bày các bước kiểm tra cụ thể theo tài liệu chính thức...

## 2. Các bước cấu hình chi tiết

1. Bước 1...
2. Bước 2...

## 3. Cách xác minh kết quả

Kiểm tra lại cấu hình để đảm bảo hoạt động ổn định.

## Claims-to-Sources

| Claim | Source URL | Supporting Quote |
|---|---|---|
| Luận điểm kỹ thuật cụ thể thứ nhất (con số / giới hạn / lệnh / đường dẫn menu) đã nêu trong bài | %s | Exact verbatim sentence copied word-for-word from the official source page |
`, jobID.String(), ctx.TopicID.String(), ctx.ClusterSlug, firstURL)
	b.WriteString("````\n")
	return b.String()
}

func BuildQAPack(jobID uuid.UUID, systemPrompt string, ctx QAContext) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# QueryForge Prompt Pack — Bước 5: Kiểm định chất lượng QA (`qa`)\n\n")
	fmt.Fprintf(&b, "- **Job ID (Bắt buộc giữ nguyên):** `%s`\n", jobID.String())
	fmt.Fprintf(&b, "- **Article ID (Bắt buộc giữ nguyên):** `%s`\n", ctx.ArticleID.String())
	fmt.Fprintf(&b, "- **Tiêu đề:** %s\n\n", ctx.Title)
	b.WriteString(llmOutputDirective + "\n\n")

	if strings.TrimSpace(systemPrompt) != "" {
		b.WriteString("## Tiêu chí kiểm định\n\n" + strings.TrimSpace(systemPrompt) + "\n\n")
	}

	b.WriteString("## Nguồn chính thức hợp lệ của bài viết\n")
	for _, s := range ctx.AllowedSources {
		fmt.Fprintf(&b, "- %s (`%s`)\n", s.Title, s.URL)
	}

	refsJSON, _ := json.MarshalIndent(ctx.References, "", "  ")
	b.WriteString("\n## Nội dung bài viết cần kiểm định\n\n")
	fmt.Fprintf(&b, "- **Slug:** `%s`\n- **Trả lời nhanh:** %s\n- **Phạm vi & Giới hạn:** %s\n\n### Thân bài Markdown\n\n%s\n\n### Trích dẫn hiện tại\n```json\n%s\n```\n\n",
		ctx.Slug, ctx.DirectAnswer, ctx.ScopeLimitations, ctx.BodyMarkdown, string(refsJSON))

	b.WriteString("## Checklist QA cần đánh giá\n")
	b.WriteString("1. Tính chính xác kỹ thuật và mọi trích dẫn khớp với nguồn chính thức.\n")
	b.WriteString("2. Không có câu khẳng định bịa đặt thử nghiệm vật lý trực tiếp.\n")
	b.WriteString("3. Tiếng Việt tự nhiên, rõ ràng, không dịch máy hay lan man.\n")
	b.WriteString("4. Đủ cấu trúc: Trả lời nhanh, Phạm vi & Giới hạn, các bước cụ thể.\n\n")

	b.WriteString("## Định dạng đầu ra BẮT BUỘC (CHỈ TRẢ VỀ JSON HỢP LỆ)\n\n")
	b.WriteString("**Lưu ý:** Nếu thiếu dữ liệu đối chiếu nguồn để thẩm định, trả về `\"status\": \"insufficient_data\"` kèm `\"reason\"` và `\"suggested_action\"`.\n\n```json\n")
	fmt.Fprintf(&b, `{
  "job_id": "%s",
  "article_id": "%s",
  "status": "ok",
  "reason": "",
  "suggested_action": "",
  "passed": true,
  "quality_score": 90,
  "findings": [],
  "revision_request": ""
}
`, jobID.String(), ctx.ArticleID.String())
	b.WriteString("```\n")
	return b.String()
}
