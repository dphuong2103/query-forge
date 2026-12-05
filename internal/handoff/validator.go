package handoff

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/orca/query-forge/internal/ai"
)

type ValidationError struct {
	Errors []string `json:"validation_errors"`
}

func (e *ValidationError) Error() string {
	return "validation failed: " + strings.Join(e.Errors, "; ")
}

// NeedsAttentionError is returned when the LLM honestly reports it cannot
// complete a step accurately (e.g. status = "insufficient_data" or "blocked").
type NeedsAttentionError struct {
	Status          string `json:"status"`
	Reason          string `json:"reason"`
	SuggestedAction string `json:"suggested_action,omitempty"`
}

func (e *NeedsAttentionError) Error() string {
	msg := strings.TrimSpace(e.Reason)
	if msg == "" {
		msg = "AI báo không đủ dữ liệu chính thức để hoàn thành bước này"
	}
	if act := strings.TrimSpace(e.SuggestedAction); act != "" {
		return fmt.Sprintf("[%s] %s — Gợi ý: %s", strings.ToUpper(e.Status), msg, act)
	}
	return fmt.Sprintf("[%s] %s", strings.ToUpper(e.Status), msg)
}

func checkAIStatus(status, reason, suggestedAction string) error {
	st := strings.ToLower(strings.TrimSpace(status))
	if st == "" || st == "ok" || st == "success" {
		return nil
	}
	if st == "insufficient_data" || st == "blocked" || st == "needs_attention" || st == "error" {
		return &NeedsAttentionError{
			Status:          st,
			Reason:          strings.TrimSpace(reason),
			SuggestedAction: strings.TrimSpace(suggestedAction),
		}
	}
	return nil
}

// ExtractJobID extracts the embedded job_id UUID from either a JSON payload or a YAML front-matter Markdown document.
func ExtractJobID(raw string) (uuid.UUID, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return uuid.Nil, fmt.Errorf("empty output content")
	}
	// Try Markdown with YAML front-matter first
	md := stripMarkdownWrapper(trimmed)
	if fmText, _, ok := splitYAMLFrontmatter(md); ok {
		fm := parseSimpleYAML(fmText)
		if idStr := strings.TrimSpace(fm["job_id"]); idStr != "" {
			return uuid.Parse(idStr)
		}
		return uuid.Nil, fmt.Errorf("YAML front-matter missing job_id")
	}
	// Try JSON object
	var probe struct {
		JobID string `json:"job_id"`
	}
	if err := json.Unmarshal([]byte(stripCodeFence(trimmed)), &probe); err != nil {
		return uuid.Nil, fmt.Errorf("output is neither valid JSON nor YAML front-matter Markdown: %w", err)
	}
	if strings.TrimSpace(probe.JobID) == "" {
		return uuid.Nil, fmt.Errorf("JSON output missing job_id")
	}
	return uuid.Parse(strings.TrimSpace(probe.JobID))
}

// --- 1. Query Mapping ---

type QueryMappingPayload struct {
	JobID string `json:"job_id"`
	Items []struct {
		TopicID          string `json:"topic_id"`
		CanonicalQueryVI string `json:"canonical_query_vi"`
		SearchIntent     string `json:"search_intent"`
		ClusterSlug      string `json:"cluster_slug"`
	} `json:"items"`
}

func ParseAndValidateQueryMapping(jobID uuid.UUID, expectedTopicIDs map[uuid.UUID]bool, raw string) (QueryMappingPayload, error) {
	var p QueryMappingPayload
	if err := json.Unmarshal([]byte(stripCodeFence(raw)), &p); err != nil {
		return p, &ValidationError{Errors: []string{"Định dạng JSON không hợp lệ: " + err.Error()}}
	}
	var errs []string
	if strings.TrimSpace(p.JobID) != jobID.String() {
		errs = append(errs, fmt.Sprintf("job_id không khớp (nhận %q, mong đợi %q)", p.JobID, jobID.String()))
	}
	if len(p.Items) == 0 {
		errs = append(errs, "items không được rỗng")
	}
	validIntents := map[string]bool{"troubleshooting": true, "configuration": true, "how_to": true, "comparison": true}
	for i, it := range p.Items {
		tid, err := uuid.Parse(strings.TrimSpace(it.TopicID))
		if err != nil || !expectedTopicIDs[tid] {
			errs = append(errs, fmt.Sprintf("items[%d].topic_id (%q) không thuộc handoff job này", i, it.TopicID))
		}
		if strings.TrimSpace(it.CanonicalQueryVI) == "" {
			errs = append(errs, fmt.Sprintf("items[%d].canonical_query_vi không được để trống", i))
		}
		if it.SearchIntent != "" && !validIntents[strings.TrimSpace(it.SearchIntent)] {
			errs = append(errs, fmt.Sprintf("items[%d].search_intent (%q) phải là troubleshooting|configuration|how_to|comparison", i, it.SearchIntent))
		}
	}
	if len(errs) > 0 {
		return p, &ValidationError{Errors: errs}
	}
	return p, nil
}

// --- 2. Scoring Classifiers ([AI Est]) ---

type ScoringClassifiersPayload struct {
	JobID string `json:"job_id"`
	Items []struct {
		TopicID                string `json:"topic_id"`
		VNSerpGapAIEst         int    `json:"vn_serp_gap_ai_est"`
		CompetitionAIOAIEst    int    `json:"competition_aio_ai_est"`
		OfficialValueAddAIEst  int    `json:"official_value_add_ai_est"`
		VNMonetizationAIEst    int    `json:"vn_monetization_ai_est"`
		ReviewerEffortAIEst    int    `json:"reviewer_effort_ai_est"`
		MonetizationNote       string `json:"monetization_note"`
		Rationale              string `json:"rationale"`
	} `json:"items"`
}

func ParseAndValidateScoringClassifiers(jobID uuid.UUID, expectedTopicIDs map[uuid.UUID]bool, raw string) (ScoringClassifiersPayload, error) {
	var p ScoringClassifiersPayload
	if err := json.Unmarshal([]byte(stripCodeFence(raw)), &p); err != nil {
		return p, &ValidationError{Errors: []string{"Định dạng JSON không hợp lệ: " + err.Error()}}
	}
	var errs []string
	if strings.TrimSpace(p.JobID) != jobID.String() {
		errs = append(errs, fmt.Sprintf("job_id không khớp (nhận %q, mong đợi %q)", p.JobID, jobID.String()))
	}
	if len(p.Items) == 0 {
		errs = append(errs, "items không được rỗng")
	}
	for i, it := range p.Items {
		tid, err := uuid.Parse(strings.TrimSpace(it.TopicID))
		if err != nil || !expectedTopicIDs[tid] {
			errs = append(errs, fmt.Sprintf("items[%d].topic_id (%q) không thuộc handoff job này", i, it.TopicID))
		}
		if it.VNSerpGapAIEst < 0 || it.VNSerpGapAIEst > 10 {
			errs = append(errs, fmt.Sprintf("items[%d].vn_serp_gap_ai_est phải trong 0..10", i))
		}
		if it.CompetitionAIOAIEst < 0 || it.CompetitionAIOAIEst > 5 {
			errs = append(errs, fmt.Sprintf("items[%d].competition_aio_ai_est phải trong 0..5", i))
		}
		if it.OfficialValueAddAIEst < 0 || it.OfficialValueAddAIEst > 7 {
			errs = append(errs, fmt.Sprintf("items[%d].official_value_add_ai_est phải trong 0..7", i))
		}
		if it.VNMonetizationAIEst < 0 || it.VNMonetizationAIEst > 10 {
			errs = append(errs, fmt.Sprintf("items[%d].vn_monetization_ai_est phải trong 0..10", i))
		}
		if it.ReviewerEffortAIEst < 0 || it.ReviewerEffortAIEst > 5 {
			errs = append(errs, fmt.Sprintf("items[%d].reviewer_effort_ai_est phải trong 0..5", i))
		}
	}
	if len(errs) > 0 {
		return p, &ValidationError{Errors: errs}
	}
	return p, nil
}

// --- 3. Research ---

type ResearchPayload struct {
	JobID           string              `json:"job_id"`
	TopicID         string              `json:"topic_id"`
	Status          string              `json:"status"`
	Reason          string              `json:"reason"`
	SuggestedAction string              `json:"suggested_action"`
	Summary         string              `json:"summary"`
	Sources         []ai.ResearchSource `json:"sources"`
	Claims          []ai.ResearchClaim  `json:"claims"`
	Conflicts       []string            `json:"conflicts"`
}

var disallowedResearchHosts = []string{
	"reddit.com",
	"quora.com",
	"facebook.com",
	"tiktok.com",
	"twitter.com",
	"x.com",
	"medium.com",
	"pinterest.com",
	"youtube.com",
	"youtu.be",
}

func isDisallowedResearchHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	for _, bad := range disallowedResearchHosts {
		if h == bad || strings.HasSuffix(h, "."+bad) {
			return true
		}
	}
	return false
}

func ParseAndValidateResearch(jobID, expectedTopicID uuid.UUID, allowedURLs []string, raw string) (ResearchPayload, error) {
	var p ResearchPayload
	if err := json.Unmarshal([]byte(stripCodeFence(raw)), &p); err != nil {
		return p, &ValidationError{Errors: []string{"Định dạng JSON không hợp lệ: " + err.Error()}}
	}
	var errs []string
	if strings.TrimSpace(p.JobID) != jobID.String() {
		errs = append(errs, fmt.Sprintf("job_id không khớp (nhận %q, mong đợi %q)", p.JobID, jobID.String()))
	}
	if strings.TrimSpace(p.TopicID) != expectedTopicID.String() {
		errs = append(errs, fmt.Sprintf("topic_id không khớp (nhận %q, mong đợi %q)", p.TopicID, expectedTopicID.String()))
	}
	if len(errs) == 0 {
		if naErr := checkAIStatus(p.Status, p.Reason, p.SuggestedAction); naErr != nil {
			return p, naErr
		}
	}
	if strings.TrimSpace(p.Summary) == "" {
		errs = append(errs, "summary không được để trống")
	}
	if len(p.Claims) == 0 {
		errs = append(errs, "claims phải có ít nhất 1 luận điểm kèm source_url")
	}

	// Build allowed set from pre-fetched URLs + AI-discovered official sources.
	allowedSet := makeAllowedURLSet(allowedURLs)
	for i, src := range p.Sources {
		parsedURL, uErr := ai.ValidateExternalURL(src.URL, false)
		if uErr != nil {
			errs = append(errs, fmt.Sprintf("sources[%d].url (%q) không hợp lệ: %v", i, src.URL, uErr))
			continue
		}
		if isDisallowedResearchHost(parsedURL.Hostname()) {
			errs = append(errs, fmt.Sprintf("sources[%d].url (%q) là nguồn diễn đàn/MXH, cần dùng tài liệu chính thức", i, src.URL))
			continue
		}
		if norm := normalizeURL(src.URL); norm != "" {
			allowedSet[norm] = true
		}
	}

	for i, c := range p.Claims {
		if strings.TrimSpace(c.Claim) == "" {
			errs = append(errs, fmt.Sprintf("claims[%d].claim không được để trống", i))
		}
		parsedURL, uErr := ai.ValidateExternalURL(c.SourceURL, false)
		if uErr != nil {
			errs = append(errs, fmt.Sprintf("claims[%d].source_url (%q) không phải URL công khai hợp lệ", i, c.SourceURL))
			continue
		}
		if isDisallowedResearchHost(parsedURL.Hostname()) {
			errs = append(errs, fmt.Sprintf("claims[%d].source_url (%q) là nguồn diễn đàn/MXH, không phải tài liệu chính thức", i, c.SourceURL))
			continue
		}
		norm := normalizeURL(c.SourceURL)
		if norm == "" || (len(allowedSet) > 0 && !allowedSet[norm]) {
			errs = append(errs, fmt.Sprintf("claims[%d].source_url (%q) chưa được liệt kê trong danh sách sources của báo cáo", i, c.SourceURL))
		}
	}
	if len(errs) > 0 {
		return p, &ValidationError{Errors: errs}
	}
	return p, nil
}

// --- 4. Draft (Markdown with YAML front-matter + ## Claims-to-Sources table) ---

type ParsedDraft struct {
	JobID            string
	TopicID          string
	Slug             string
	Title            string
	MetaTitle        string
	MetaDescription  string
	DirectAnswer     string
	ScopeLimitations string
	Tags             []string
	BodyMarkdown     string
	ClaimsToSources  []ai.ResearchClaim
	CitedURLs        []string
}

func ParseAndValidateDraftMarkdown(jobID, expectedTopicID uuid.UUID, allowedURLs []string, raw string) (ParsedDraft, error) {
	text := stripMarkdownWrapper(raw)
	var out ParsedDraft
	var errs []string

	// Support structured JSON escalation from LLM when research data is insufficient.
	var probe struct {
		JobID           string `json:"job_id"`
		Status          string `json:"status"`
		Reason          string `json:"reason"`
		SuggestedAction string `json:"suggested_action"`
	}
	if err := json.Unmarshal([]byte(stripCodeFence(raw)), &probe); err == nil && probe.Status != "" {
		if naErr := checkAIStatus(probe.Status, probe.Reason, probe.SuggestedAction); naErr != nil {
			return out, naErr
		}
	}

	fmText, bodyAll, ok := splitYAMLFrontmatter(text)
	if !ok {
		return out, &ValidationError{Errors: []string{"Thiếu YAML front-matter (phải mở đầu và kết thúc bằng ---)"}}
	}

	fm := parseSimpleYAML(fmText)
	if naErr := checkAIStatus(fm["status"], fm["reason"], fm["suggested_action"]); naErr != nil {
		return out, naErr
	}
	out.JobID = fm["job_id"]
	out.TopicID = fm["topic_id"]
	out.Slug = fm["slug"]
	out.Title = fm["title"]
	out.MetaTitle = fm["meta_title"]
	out.MetaDescription = fm["meta_description"]
	out.DirectAnswer = fm["direct_answer"]
	out.ScopeLimitations = fm["scope_limitations"]
	out.Tags = parseYAMLList(fm["tags"])

	if out.JobID != jobID.String() {
		errs = append(errs, fmt.Sprintf("front-matter job_id không khớp (nhận %q, mong đợi %q)", out.JobID, jobID.String()))
	}
	if out.TopicID != "" && out.TopicID != expectedTopicID.String() {
		errs = append(errs, fmt.Sprintf("front-matter topic_id không khớp (nhận %q, mong đợi %q)", out.TopicID, expectedTopicID.String()))
	}
	if strings.TrimSpace(out.Slug) == "" {
		errs = append(errs, "front-matter thiếu trường slug")
	}
	if strings.TrimSpace(out.Title) == "" {
		errs = append(errs, "front-matter thiếu trường title")
	}
	if strings.TrimSpace(out.DirectAnswer) == "" {
		errs = append(errs, "front-matter thiếu trường direct_answer")
	}
	if strings.TrimSpace(out.ScopeLimitations) == "" {
		errs = append(errs, "front-matter thiếu trường scope_limitations")
	}

	cleanBody, claims, foundTable := extractClaimsToSourcesTable(bodyAll)
	out.BodyMarkdown = strings.TrimSpace(cleanBody)
	out.ClaimsToSources = claims

	if out.BodyMarkdown == "" {
		errs = append(errs, "Nội dung Markdown bài viết không được để trống")
	}
	if !foundTable || len(claims) == 0 {
		errs = append(errs, "Thiếu bảng `## Claims-to-Sources` với ít nhất 1 dòng ánh xạ Claim | Source URL")
	}

	allowedSet := makeAllowedURLSet(allowedURLs)
	seenURL := map[string]bool{}
	for i, c := range claims {
		norm := normalizeURL(c.SourceURL)
		if norm == "" || !allowedSet[norm] {
			errs = append(errs, fmt.Sprintf("Claims-to-Sources dòng %d trích dẫn URL không có trong nguồn nghiên cứu của job: %q", i+1, c.SourceURL))
			continue
		}
		if !seenURL[norm] {
			seenURL[norm] = true
			out.CitedURLs = append(out.CitedURLs, strings.TrimSpace(c.SourceURL))
		}
	}

	if len(errs) > 0 {
		return out, &ValidationError{Errors: errs}
	}
	return out, nil
}

// ParseArticleRevisionMarkdown parses an AI-revised article (YAML front-matter + Markdown +
// optional ## Claims-to-Sources table), supporting structured status=insufficient_data escalation.
func ParseArticleRevisionMarkdown(raw string, allowNewOfficialURLs bool, existingAllowedURLs []string) (ParsedDraft, error) {
	var out ParsedDraft

	var probe struct {
		Status          string `json:"status"`
		Reason          string `json:"reason"`
		SuggestedAction string `json:"suggested_action"`
	}
	if err := json.Unmarshal([]byte(stripCodeFence(raw)), &probe); err == nil && probe.Status != "" {
		if naErr := checkAIStatus(probe.Status, probe.Reason, probe.SuggestedAction); naErr != nil {
			return out, naErr
		}
	}

	text := stripMarkdownWrapper(raw)
	fmText, bodyAll, ok := splitYAMLFrontmatter(text)
	if !ok {
		return out, &ValidationError{Errors: []string{"Bản sửa từ AI thiếu YAML front-matter (phải mở đầu và kết thúc bằng ---)"}}
	}
	fm := parseSimpleYAML(fmText)
	if naErr := checkAIStatus(fm["status"], fm["reason"], fm["suggested_action"]); naErr != nil {
		return out, naErr
	}

	out.Slug = strings.TrimSpace(fm["slug"])
	out.Title = strings.TrimSpace(fm["title"])
	out.MetaTitle = strings.TrimSpace(fm["meta_title"])
	out.MetaDescription = strings.TrimSpace(fm["meta_description"])
	out.DirectAnswer = strings.TrimSpace(fm["direct_answer"])
	out.ScopeLimitations = strings.TrimSpace(fm["scope_limitations"])
	out.Tags = parseYAMLList(fm["tags"])

	cleanBody, claims, _ := extractClaimsToSourcesTable(bodyAll)
	out.BodyMarkdown = strings.TrimSpace(cleanBody)
	out.ClaimsToSources = claims

	var errs []string
	if out.Title == "" {
		errs = append(errs, "thiếu trường title trong front-matter")
	}
	if out.DirectAnswer == "" {
		errs = append(errs, "thiếu trường direct_answer trong front-matter")
	}
	if out.BodyMarkdown == "" {
		errs = append(errs, "nội dung bài viết không được để trống")
	}

	allowedSet := makeAllowedURLSet(existingAllowedURLs)
	seen := map[string]bool{}
	for i, c := range claims {
		u := strings.TrimSpace(c.SourceURL)
		if u == "" {
			continue
		}
		parsedURL, uErr := ai.ValidateExternalURL(u, false)
		if uErr != nil {
			errs = append(errs, fmt.Sprintf("Claims-to-Sources[%d] URL không hợp lệ: %q", i, u))
			continue
		}
		if isDisallowedResearchHost(parsedURL.Hostname()) {
			errs = append(errs, fmt.Sprintf("Claims-to-Sources[%d] URL (%q) là nguồn diễn đàn/MXH, cần tài liệu chính thức", i, u))
			continue
		}
		norm := normalizeURL(u)
		if !allowNewOfficialURLs && len(allowedSet) > 0 && !allowedSet[norm] {
			errs = append(errs, fmt.Sprintf("Claims-to-Sources[%d] URL (%q) không nằm trong nguồn nghiên cứu hiện tại", i, u))
			continue
		}
		if !seen[norm] {
			seen[norm] = true
			out.CitedURLs = append(out.CitedURLs, u)
		}
	}
	if len(errs) > 0 {
		return out, &ValidationError{Errors: errs}
	}
	return out, nil
}

// --- 5. QA ---

type QAPayload struct {
	JobID           string   `json:"job_id"`
	ArticleID       string   `json:"article_id"`
	Status          string   `json:"status"`
	Reason          string   `json:"reason"`
	SuggestedAction string   `json:"suggested_action"`
	Passed          bool     `json:"passed"`
	QualityScore    int      `json:"quality_score"`
	Findings        []string `json:"findings"`
	RevisionRequest string   `json:"revision_request"`
}

func decodeFlexibleFindings(rawItems []json.RawMessage) []string {
	out := make([]string, 0, len(rawItems))
	for _, item := range rawItems {
		trimmed := strings.TrimSpace(string(item))
		if trimmed == "" || trimmed == "null" {
			continue
		}
		var s string
		if err := json.Unmarshal(item, &s); err == nil {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal(item, &obj); err == nil {
			pick := func(keys ...string) string {
				for _, k := range keys {
					if v, ok := obj[k]; ok && v != nil {
						if str := strings.TrimSpace(fmt.Sprint(v)); str != "" {
							return str
						}
					}
				}
				return ""
			}
			severity := pick("severity", "level")
			kind := pick("type", "category", "section", "field")
			desc := pick("description", "message", "issue", "finding", "detail", "note", "summary")
			var prefixParts []string
			if severity != "" {
				prefixParts = append(prefixParts, severity)
			}
			if kind != "" {
				prefixParts = append(prefixParts, kind)
			}
			switch {
			case len(prefixParts) > 0 && desc != "":
				out = append(out, fmt.Sprintf("[%s] %s", strings.Join(prefixParts, " · "), desc))
			case desc != "":
				out = append(out, desc)
			default:
				out = append(out, trimmed)
			}
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

func ParseAndValidateQA(jobID, expectedArticleID uuid.UUID, raw string) (QAPayload, error) {
	var wire struct {
		JobID           string            `json:"job_id"`
		ArticleID       string            `json:"article_id"`
		Status          string            `json:"status"`
		Reason          string            `json:"reason"`
		SuggestedAction string            `json:"suggested_action"`
		Passed          bool              `json:"passed"`
		QualityScore    int               `json:"quality_score"`
		Findings        []json.RawMessage `json:"findings"`
		RevisionRequest string            `json:"revision_request"`
	}
	if err := json.Unmarshal([]byte(stripCodeFence(raw)), &wire); err != nil {
		return QAPayload{}, &ValidationError{Errors: []string{"Định dạng JSON không hợp lệ: " + err.Error()}}
	}
	p := QAPayload{
		JobID:           wire.JobID,
		ArticleID:       wire.ArticleID,
		Status:          wire.Status,
		Reason:          wire.Reason,
		SuggestedAction: wire.SuggestedAction,
		Passed:          wire.Passed,
		QualityScore:    wire.QualityScore,
		Findings:        decodeFlexibleFindings(wire.Findings),
		RevisionRequest: wire.RevisionRequest,
	}
	var errs []string
	if strings.TrimSpace(p.JobID) != jobID.String() {
		errs = append(errs, fmt.Sprintf("job_id không khớp (nhận %q, mong đợi %q)", p.JobID, jobID.String()))
	}
	if strings.TrimSpace(p.ArticleID) != expectedArticleID.String() {
		errs = append(errs, fmt.Sprintf("article_id không khớp (nhận %q, mong đợi %q)", p.ArticleID, expectedArticleID.String()))
	}
	if len(errs) == 0 {
		if naErr := checkAIStatus(p.Status, p.Reason, p.SuggestedAction); naErr != nil {
			return p, naErr
		}
	}
	if p.QualityScore < 0 || p.QualityScore > 100 {
		errs = append(errs, "quality_score phải trong khoảng 0..100")
	}
	if len(errs) > 0 {
		return p, &ValidationError{Errors: errs}
	}
	return p, nil
}

// --- Parsing helpers ---

func stripCodeFence(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx >= 0 {
			s = s[idx+1:]
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	return strings.TrimSpace(s)
}

func stripMarkdownWrapper(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "````") {
		if idx := strings.Index(s, "\n"); idx >= 0 {
			s = s[idx+1:]
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "````")
		return strings.TrimSpace(s)
	}
	if strings.HasPrefix(s, "```markdown") || strings.HasPrefix(s, "```md") {
		if idx := strings.Index(s, "\n"); idx >= 0 {
			s = s[idx+1:]
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
		return strings.TrimSpace(s)
	}
	return s
}

func splitYAMLFrontmatter(text string) (string, string, bool) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
		return "", "", false
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return strings.Join(lines[1:i], "\n"), strings.Join(lines[i+1:], "\n"), true
		}
	}
	return "", "", false
}

func parseSimpleYAML(fm string) map[string]string {
	out := make(map[string]string)
	for _, line := range strings.Split(fm, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		idx := strings.IndexByte(trimmed, ':')
		if idx <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(trimmed[:idx]))
		v := strings.TrimSpace(trimmed[idx+1:])
		if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
			v = v[1 : len(v)-1]
		}
		out[k] = strings.TrimSpace(v)
	}
	return out
}

func parseYAMLList(raw string) []string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(s, ",") {
		p := strings.Trim(strings.TrimSpace(part), `"'`)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func extractClaimsToSourcesTable(body string) (string, []ai.ResearchClaim, bool) {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	sectionStart := -1
	sectionEnd := len(lines)
	for i, line := range lines {
		lower := strings.ToLower(strings.TrimSpace(line))
		if strings.HasPrefix(lower, "## claims-to-sources") || strings.HasPrefix(lower, "## claims to sources") {
			sectionStart = i
			continue
		}
		if sectionStart >= 0 && i > sectionStart && strings.HasPrefix(strings.TrimSpace(line), "## ") {
			sectionEnd = i
			break
		}
	}
	if sectionStart < 0 {
		return body, nil, false
	}

	var claims []ai.ResearchClaim
	for _, line := range lines[sectionStart+1 : sectionEnd] {
		tr := strings.TrimSpace(line)
		if !strings.HasPrefix(tr, "|") {
			continue
		}
		cols := splitMarkdownTableRow(tr)
		if len(cols) < 2 {
			continue
		}
		c0 := strings.TrimSpace(cols[0])
		c1 := strings.Trim(strings.TrimSpace(cols[1]), "` ")
		c2 := ""
		if len(cols) >= 3 {
			c2 = strings.TrimSpace(cols[2])
			c2 = strings.Trim(c2, "`\"'“”‘’ ")
		}
		// Skip header and separator rows
		lower0 := strings.ToLower(c0)
		if lower0 == "claim" || lower0 == "luận điểm" || strings.Trim(c0, "-: ") == "" {
			continue
		}
		// Extract URL if wrapped in markdown link [label](https://...)
		if lp := strings.Index(c1, "(http"); lp >= 0 {
			if rp := strings.Index(c1[lp+1:], ")"); rp >= 0 {
				c1 = c1[lp+1 : lp+1+rp]
			}
		}
		claims = append(claims, ai.ResearchClaim{
			Claim:     c0,
			SourceURL: strings.TrimSpace(c1),
			Quote:     c2,
		})
	}

	var kept []string
	kept = append(kept, lines[:sectionStart]...)
	kept = append(kept, lines[sectionEnd:]...)
	return strings.TrimSpace(strings.Join(kept, "\n")), claims, true
}

func splitMarkdownTableRow(row string) []string {
	trimmed := strings.Trim(strings.TrimSpace(row), "|")
	parts := strings.Split(trimmed, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func normalizeURL(u string) string {
	return strings.TrimRight(strings.TrimSpace(strings.ToLower(u)), "/")
}

func makeAllowedURLSet(urls []string) map[string]bool {
	set := make(map[string]bool, len(urls))
	for _, u := range urls {
		if n := normalizeURL(u); n != "" {
			set[n] = true
		}
	}
	return set
}
