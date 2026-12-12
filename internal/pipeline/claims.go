package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/orca/query-forge/internal/ai"
)

// ClaimEntry represents a single factual claim in a draft's claim map along with
// the verbatim supporting quote and automated source-page verification status.
type ClaimEntry struct {
	ID          string `json:"id"`
	Claim       string `json:"claim"`
	SourceURL   string `json:"source_url"`
	Quote       string `json:"quote"`
	Category    string `json:"category,omitempty"`   // number | limit | menu_path | deadline | command | guidance
	Importance  int    `json:"importance,omitempty"` // 1..10
	Verified    bool   `json:"verified"`
	MatchMethod string `json:"match_method,omitempty"` // exact | normalized | not_found | fetch_failed | missing_quote
	FetchStatus int    `json:"fetch_status,omitempty"`
	Error       string `json:"error,omitempty"`
	Resolution  string `json:"resolution,omitempty"` // "" | "removed" | "flagged"
}

// QAFlag represents a blocking or warning issue discovered during claim-level
// verification or the cross-vendor recommendation check. An article cannot be
// published or indexed while unresolved blocking flags exist.
type QAFlag struct {
	ID             string `json:"id"`
	Type           string `json:"type"`     // unverified_claim | recommendation_omission | recommendation_contradiction | qa_finding
	Severity       string `json:"severity"` // blocking | warning
	Term           string `json:"term,omitempty"`
	Claim          string `json:"claim,omitempty"`
	SourceURL      string `json:"source_url,omitempty"`
	Quote          string `json:"quote,omitempty"`
	QuoteVerified  bool   `json:"quote_verified,omitempty"`
	Message        string `json:"message"`
	SuggestedFix   string `json:"suggested_fix,omitempty"`
	Resolved       bool   `json:"resolved"`
	ResolutionNote string `json:"resolution_note,omitempty"`
}

// HumanClaimCheck records a human reviewer's spot-check confirmation of one of
// the 3 most important claims before switching an article from noindex to index.
type HumanClaimCheck struct {
	ClaimID   string `json:"claim_id"`
	Claim     string `json:"claim"`
	SourceURL string `json:"source_url"`
	Quote     string `json:"quote"`
	Checked   bool   `json:"checked"`
}

// ParseClaimMap safely unmarshals a JSON claim map.
func ParseClaimMap(raw []byte) []ClaimEntry {
	if len(raw) == 0 {
		return nil
	}
	var out []ClaimEntry
	_ = json.Unmarshal(raw, &out)
	return out
}

// ParseQAFlags safely unmarshals a JSON QA flags array.
func ParseQAFlags(raw []byte) []QAFlag {
	if len(raw) == 0 {
		return nil
	}
	var out []QAFlag
	_ = json.Unmarshal(raw, &out)
	return out
}

// CountUnresolvedBlockingFlags returns the number of unresolved blocking flags.
func CountUnresolvedBlockingFlags(raw []byte) int {
	flags := ParseQAFlags(raw)
	n := 0
	for _, f := range flags {
		if !f.Resolved && (f.Severity == "" || f.Severity == "blocking") {
			n++
		}
	}
	return n
}

// ParseHumanClaimChecks safely unmarshals saved human claim checks.
func ParseHumanClaimChecks(raw []byte) []HumanClaimCheck {
	if len(raw) == 0 {
		return nil
	}
	var out []HumanClaimCheck
	_ = json.Unmarshal(raw, &out)
	return out
}

// ClaimChecksComplete returns true when the reviewer confirmed the required top
// claims (3 when >=3 claims exist, or all claims if fewer, minimum 1).
func ClaimChecksComplete(checks []HumanClaimCheck, claimMap []ClaimEntry) bool {
	required := 3
	if len(claimMap) > 0 && len(claimMap) < required {
		required = len(claimMap)
	}
	if len(checks) < required {
		return false
	}
	checked := 0
	for _, c := range checks {
		if c.Checked && strings.TrimSpace(c.Claim) != "" && strings.TrimSpace(c.SourceURL) != "" {
			checked++
		}
	}
	return checked >= required
}

var (
	quoteCollapseWSRe = regexp.MustCompile(`\s+`)
	nonAlphaNumRe     = regexp.MustCompile(`[^a-z0-9]+`)
	factualNumberRe   = regexp.MustCompile(`\b\d+([.,]\d+)?\s*(byte|bytes|kb|mb|gb|ký tự|char|lookup|tra cứu|ngày|day|days|giờ|hour|phút|minute|giây|second|%|email|lần|lệnh|port|ms)?\b`)
	commandOrPathRe   = regexp.MustCompile("(`[^`]+`|->|→|>|v=spf1|wp-config|MailApp|GmailApp|RFC\\s*\\d+|TXT|DNS|UDP|TCP|TTL|DKIM|DMARC|SQL)")
)

// NormalizeForQuoteMatch normalizes text for robust verbatim quote verification:
// lowercases, normalizes typographic quotes/dashes, strips markdown backticks,
// and collapses whitespace.
func NormalizeForQuoteMatch(s string) string {
	r := strings.NewReplacer(
		"\u2018", "'",
		"\u2019", "'",
		"\u201c", "\"",
		"\u201d", "\"",
		"\u2013", "-",
		"\u2014", "-",
		"\u00a0", " ",
		"`", "",
		"**", "",
		"__", "",
	)
	s = r.Replace(strings.TrimSpace(s))
	s = strings.ToLower(s)
	s = quoteCollapseWSRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func normalizeAlphaNumOnly(s string) string {
	norm := NormalizeForQuoteMatch(s)
	norm = nonAlphaNumRe.ReplaceAllString(norm, " ")
	return strings.TrimSpace(quoteCollapseWSRe.ReplaceAllString(norm, " "))
}

// MatchQuoteInSource checks whether quote exists in sourceText by exact or
// normalized string match. Returns (matched, method).
func MatchQuoteInSource(sourceText, quote string) (bool, string) {
	q := strings.TrimSpace(quote)
	q = strings.Trim(q, `"'“”‘’`)
	q = strings.TrimSpace(q)
	if len([]rune(q)) < 10 {
		return false, "missing_quote"
	}
	if strings.TrimSpace(sourceText) == "" {
		return false, "not_found"
	}
	// 1. Exact substring match (preserving case & punctuation)
	if strings.Contains(sourceText, q) {
		return true, "exact"
	}
	// 2. Whitespace/case/typographic normalized substring match
	normSrc := NormalizeForQuoteMatch(sourceText)
	normQ := NormalizeForQuoteMatch(q)
	if normQ != "" && strings.Contains(normSrc, normQ) {
		return true, "normalized"
	}
	// 3. Punctuation-tolerant normalized match (for HTML inline tags/colons/line-breaks)
	// Require >= 4 words or >= 20 chars so trivial fragments cannot false-match.
	alnumQ := normalizeAlphaNumOnly(q)
	alnumSrc := normalizeAlphaNumOnly(sourceText)
	if len(alnumQ) >= 20 || len(strings.Fields(alnumQ)) >= 4 {
		if strings.Contains(alnumSrc, alnumQ) {
			return true, "normalized"
		}
	}
	// 4. Multi-segment quote separated by ellipsis or Markdown table line-breaks (<br>, <br/>, ..., …, [...]):
	// Verify that EVERY substantive segment (>= 12 alnum chars or >= 3 words) exists verbatim in sourceText.
	segmentSplit := regexp.MustCompile(`(?i)\s*(?:<br\s*/?>|\[\.\.\.\]|\.{3}|…)\s*`)
	if segmentSplit.MatchString(q) {
		rawParts := segmentSplit.Split(q, -1)
		validParts := 0
		allMatched := true
		for _, p := range rawParts {
			pClean := strings.TrimSpace(strings.Trim(p, `"'“”‘’`+"`"))
			if pClean == "" {
				continue
			}
			alnumP := normalizeAlphaNumOnly(pClean)
			if len(alnumP) < 12 && len(strings.Fields(alnumP)) < 3 {
				// Ignore tiny connectors if there are other substantive parts
				continue
			}
			validParts++
			if !strings.Contains(alnumSrc, alnumP) {
				allMatched = false
				break
			}
		}
		if validParts >= 1 && allMatched {
			return true, "normalized_segments"
		}
	}
	return false, "not_found"
}

// FetchSourcesFull fetches a deduplicated list of external URLs concurrently
// using SafeFetcher.FetchFull (preserving full text for RFCs and long docs).
func FetchSourcesFull(ctx context.Context, fetcher *ai.SafeFetcher, urls []string) (map[string]ai.FetchedSource, map[string]error) {
	if fetcher == nil {
		fetcher = ai.NewSafeFetcher()
	}
	unique := make([]string, 0, len(urls))
	seen := make(map[string]bool, len(urls))
	for _, raw := range urls {
		u := strings.TrimSpace(raw)
		norm := normalizeRefURL(u)
		if u == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		unique = append(unique, u)
	}

	pages := make(map[string]ai.FetchedSource, len(unique))
	errs := make(map[string]error)
	var mu sync.Mutex
	sem := make(chan struct{}, 5)
	var wg sync.WaitGroup

	for _, u := range unique {
		u := u
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			fctx, cancel := context.WithTimeout(ctx, 18*time.Second)
			defer cancel()
			res, err := fetcher.FetchFull(fctx, u)
			norm := normalizeRefURL(u)
			mu.Lock()
			if err != nil {
				errs[norm] = err
			} else {
				pages[norm] = res
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	return pages, errs
}

// VerifyClaimMap fetches every cited source URL and checks by exact/normalized
// string match that each claim's verbatim quote exists on the fetched page.
// Claims whose quote is missing or not found are flagged as unresolved blocking QAFlags.
func VerifyClaimMap(
	ctx context.Context,
	fetcher *ai.SafeFetcher,
	claims []ClaimEntry,
	extraURLs ...string,
) ([]ClaimEntry, map[string]ai.FetchedSource, []QAFlag) {
	allURLs := make([]string, 0, len(claims)+len(extraURLs))
	for _, c := range claims {
		if strings.TrimSpace(c.SourceURL) != "" {
			allURLs = append(allURLs, c.SourceURL)
		}
	}
	allURLs = append(allURLs, extraURLs...)

	pages, fetchErrs := FetchSourcesFull(ctx, fetcher, allURLs)
	out := make([]ClaimEntry, len(claims))
	var flags []QAFlag

	for i, c := range claims {
		entry := c
		if strings.TrimSpace(entry.ID) == "" {
			entry.ID = fmt.Sprintf("claim-%d", i+1)
		}
		entry.Claim = strings.TrimSpace(entry.Claim)
		entry.SourceURL = strings.TrimSpace(entry.SourceURL)
		entry.Quote = strings.TrimSpace(entry.Quote)
		if entry.Importance <= 0 {
			entry.Importance = estimateClaimImportance(entry.Claim, entry.Category)
		}

		normURL := normalizeRefURL(entry.SourceURL)
		if len([]rune(strings.Trim(entry.Quote, `"'“”‘’ `))) < 10 {
			entry.Verified = false
			entry.MatchMethod = "missing_quote"
			entry.Error = "Thiếu trích dẫn nguyên văn (verbatim quote) từ trang nguồn."
			entry.Resolution = "flagged"
			flags = append(flags, QAFlag{
				ID:           "flag-" + entry.ID,
				Type:         "unverified_claim",
				Severity:     "blocking",
				Claim:        entry.Claim,
				SourceURL:    entry.SourceURL,
				Quote:        entry.Quote,
				Message:      fmt.Sprintf("Luận điểm «%s» thiếu trích dẫn nguyên văn từ nguồn %s.", entry.Claim, entry.SourceURL),
				SuggestedFix: "Bổ sung trích dẫn nguyên văn (copy-paste chính xác từ trang nguồn) hoặc gỡ bỏ luận điểm này khỏi bài viết.",
			})
			out[i] = entry
			continue
		}

		if fErr, failed := fetchErrs[normURL]; failed {
			entry.Verified = false
			entry.MatchMethod = "fetch_failed"
			entry.Error = fmt.Sprintf("Không tải được trang nguồn: %v", fErr)
			entry.Resolution = "flagged"
			flags = append(flags, QAFlag{
				ID:           "flag-" + entry.ID,
				Type:         "unverified_claim",
				Severity:     "blocking",
				Claim:        entry.Claim,
				SourceURL:    entry.SourceURL,
				Quote:        entry.Quote,
				Message:      fmt.Sprintf("Không tải được trang nguồn %s để đối chiếu trích dẫn (%v).", entry.SourceURL, fErr),
				SuggestedFix: "Kiểm tra lại URL nguồn chính thức có truy cập công khai được không hoặc thay bằng URL tài liệu gốc khác.",
			})
			out[i] = entry
			continue
		}

		page, ok := pages[normURL]
		if !ok || page.StatusCode < 200 || page.StatusCode >= 400 {
			status := 0
			if ok {
				status = page.StatusCode
			}
			entry.Verified = false
			entry.MatchMethod = "fetch_failed"
			entry.FetchStatus = status
			entry.Error = fmt.Sprintf("Trang nguồn trả mã HTTP %d", status)
			entry.Resolution = "flagged"
			flags = append(flags, QAFlag{
				ID:           "flag-" + entry.ID,
				Type:         "unverified_claim",
				Severity:     "blocking",
				Claim:        entry.Claim,
				SourceURL:    entry.SourceURL,
				Quote:        entry.Quote,
				Message:      fmt.Sprintf("Trang nguồn %s trả HTTP %d — không thể đối chiếu trích dẫn.", entry.SourceURL, status),
				SuggestedFix: "Cập nhật URL nguồn chính thức đang hoạt động (HTTP 200) hoặc gỡ bỏ luận điểm chưa kiểm chứng.",
			})
			out[i] = entry
			continue
		}

		entry.FetchStatus = page.StatusCode
		matched, method := MatchQuoteInSource(page.ExtractedText, entry.Quote)
		entry.Verified = matched
		entry.MatchMethod = method
		if matched {
			entry.Error = ""
			entry.Resolution = ""
		} else {
			entry.Error = "Không tìm thấy trích dẫn nguyên văn này trên trang nguồn đã tải."
			entry.Resolution = "flagged"
			flags = append(flags, QAFlag{
				ID:           "flag-" + entry.ID,
				Type:         "unverified_claim",
				Severity:     "blocking",
				Claim:        entry.Claim,
				SourceURL:    entry.SourceURL,
				Quote:        entry.Quote,
				Message:      fmt.Sprintf("Không tìm thấy trích dẫn «%s» trên trang %s cho luận điểm «%s».", truncateClaimText(entry.Quote, 120), entry.SourceURL, truncateClaimText(entry.Claim, 120)),
				SuggestedFix: "Sửa lại luận điểm đúng theo tài liệu gốc kèm trích dẫn nguyên văn khớp 100%, hoặc xóa luận điểm này khỏi bài.",
			})
		}
		out[i] = entry
	}

	return out, pages, flags
}

func estimateClaimImportance(claim, category string) int {
	score := 5
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "limit", "deadline", "number":
		score += 3
	case "command", "menu_path":
		score += 2
	}
	if factualNumberRe.MatchString(strings.ToLower(claim)) {
		score += 2
	}
	if commandOrPathRe.MatchString(claim) {
		score += 1
	}
	if score > 10 {
		score = 10
	}
	return score
}

// SelectTopClaimsForReview chooses the most important factual claims (default 3)
// for the human review screen, prioritizing verified high-impact claims
// (numbers, limits, commands, deadlines, menu paths) across distinct sources.
func SelectTopClaimsForReview(claims []ClaimEntry, limit int) []ClaimEntry {
	if limit <= 0 {
		limit = 3
	}
	if len(claims) == 0 {
		return nil
	}
	type scored struct {
		entry ClaimEntry
		score int
		idx   int
	}
	list := make([]scored, 0, len(claims))
	for i, c := range claims {
		if strings.TrimSpace(c.Claim) == "" {
			continue
		}
		sc := c.Importance
		if sc <= 0 {
			sc = estimateClaimImportance(c.Claim, c.Category)
		}
		if c.Verified {
			sc += 20
		}
		if len(strings.TrimSpace(c.Quote)) >= 15 {
			sc += 5
		}
		list = append(list, scored{entry: c, score: sc, idx: i})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score > list[j].score
		}
		return list[i].idx < list[j].idx
	})
	out := make([]ClaimEntry, 0, limit)
	seenClaim := map[string]bool{}
	for _, it := range list {
		key := NormalizeForQuoteMatch(it.entry.Claim)
		if seenClaim[key] {
			continue
		}
		seenClaim[key] = true
		out = append(out, it.entry)
		if len(out) >= limit {
			break
		}
	}
	return out
}

var (
	strongNormativeRe = regexp.MustCompile(`\b(SHOULD NOT|MUST NOT|NOT RECOMMENDED|DEPRECATED|OBSOLETE|DO NOT USE|DISCOURAGED|NO LONGER SUPPORTED)\b`)
	ciNormativeRe     = regexp.MustCompile(`(?i)\b(should not|must not|not recommended|deprecated|obsolete|discouraged|avoid using|do not use|no longer supported|legacy|warning|caution|important:|should\b|must\b|recommended\b|limit|limitation|maximum|quota)\b`)
	techTokenRe       = regexp.MustCompile(`\b[a-zA-Z][a-zA-Z0-9_.-]{1,28}\b`)
)

// ExtractNormativeSnippets pulls the most relevant normative/recommendation
// paragraphs (SHOULD / SHOULD NOT / MUST NOT / deprecated / not recommended /
// warnings) from a full fetched document, strongly prioritizing sections that
// overlap with technical terms mentioned in the article (e.g. RFC 7208's "ptr"
// SHOULD NOT warning).
func ExtractNormativeSnippets(fullText, articleText string, maxChars int) string {
	if maxChars <= 0 {
		maxChars = 12000
	}
	fullText = strings.TrimSpace(fullText)
	if fullText == "" {
		return ""
	}
	if len(fullText) <= maxChars {
		return fullText
	}

	// Build a set of distinctive technical tokens from the article (lowercase).
	articleTerms := map[string]bool{}
	stopWords := map[string]bool{
		"the": true, "and": true, "for": true, "with": true, "that": true, "this": true,
		"from": true, "have": true, "will": true, "your": true, "when": true, "into": true,
		"http": true, "https": true, "www": true, "com": true, "org": true, "html": true,
	}
	for _, tok := range techTokenRe.FindAllString(articleText, -1) {
		low := strings.ToLower(tok)
		if len(low) >= 2 && !stopWords[low] {
			articleTerms[low] = true
		}
	}

	// Split document into paragraphs / logical chunks (~300-1200 chars).
	rawParas := strings.Split(fullText, "\n\n")
	if len(rawParas) < 4 {
		rawParas = strings.Split(fullText, "\n")
	}
	// Group short adjacent lines into ~500-char chunks so RFC section headings stay attached to their paragraphs.
	chunks := make([]string, 0, len(rawParas))
	var cur strings.Builder
	for _, p := range rawParas {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if cur.Len() > 0 && cur.Len()+len(p) > 750 {
			chunks = append(chunks, cur.String())
			cur.Reset()
		}
		if cur.Len() > 0 {
			cur.WriteString("\n")
		}
		cur.WriteString(p)
	}
	if cur.Len() > 0 {
		chunks = append(chunks, cur.String())
	}

	type scoredChunk struct {
		idx   int
		text  string
		score int
	}
	scored := make([]scoredChunk, 0, len(chunks))
	for i, ch := range chunks {
		sc := 0
		if i == 0 {
			sc += 6 // keep intro/abstract
		}
		if strongNormativeRe.MatchString(ch) {
			sc += 40
		} else if ciNormativeRe.MatchString(ch) {
			sc += 15
		}
		// Count overlap with distinctive technical terms from the article
		overlap := 0
		seenInChunk := map[string]bool{}
		for _, tok := range techTokenRe.FindAllString(ch, -1) {
			low := strings.ToLower(tok)
			if articleTerms[low] && !seenInChunk[low] {
				seenInChunk[low] = true
				overlap++
			}
		}
		if overlap > 0 {
			if sc >= 15 {
				// Normative guidance ABOUT a term that appears in the article -> top priority!
				sc += overlap * 12
			} else {
				sc += overlap * 2
			}
		}
		if sc > 0 {
			scored = append(scored, scoredChunk{idx: i, text: ch, score: sc})
		}
	}

	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		return scored[i].idx < scored[j].idx
	})

	selected := make([]scoredChunk, 0, len(scored))
	used := 0
	for _, sc := range scored {
		if used+len(sc.text)+8 > maxChars && len(selected) > 0 {
			continue
		}
		selected = append(selected, sc)
		used += len(sc.text) + 8
		if used >= maxChars {
			break
		}
	}
	// Restore original document reading order for clarity.
	sort.Slice(selected, func(i, j int) bool {
		return selected[i].idx < selected[j].idx
	})

	var b strings.Builder
	for i, sc := range selected {
		if i > 0 {
			b.WriteString("\n\n[...]\n\n")
		}
		b.WriteString(sc.text)
	}
	return b.String()
}

func truncateClaimText(s string, maxRunes int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxRunes {
		return string(r)
	}
	return string(r[:maxRunes]) + "…"
}
