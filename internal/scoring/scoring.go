package scoring

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/orca/query-forge/internal/site"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

type SERPResult struct {
	Rank          int      `json:"rank"`
	URL           string   `json:"url"`
	Domain        string   `json:"domain"`
	Title         string   `json:"title"`
	Snippet       string   `json:"snippet"`
	Language      string   `json:"language"`
	AgeMonths     *int     `json:"age_months,omitempty"`
	Tags          []string `json:"tags"`
	IsOfficialDoc bool     `json:"is_official_doc"`
}

type SERPResponse struct {
	CanonicalQuery string       `json:"canonical_query"`
	LocationCode   int          `json:"location_code"`
	LanguageCode   string       `json:"language_code"`
	Results        []SERPResult `json:"results"`
	HasAIOverview  bool         `json:"has_ai_overview"`
	MonthlyVolume  *int         `json:"monthly_volume,omitempty"`
	InAutocomplete bool         `json:"in_autocomplete"`
	InPAA          bool         `json:"in_paa"`
	Provider       string       `json:"provider"`
	CostUSD        float64      `json:"cost_usd"`
}

type SERPProvider interface {
	FetchVN(ctx context.Context, canonicalQuery string) (SERPResponse, error)
}

type GateResult struct {
	Passed      bool   `json:"passed"`
	Reason      string `json:"reason"`
	Measurement string `json:"measurement"`
}

type GatesSummary struct {
	YMYLSafe                GateResult `json:"ymyl_safe"`
	OfficialSourceAvailable GateResult `json:"official_source_available"`
	NoFakeTesting           GateResult `json:"no_fake_testing"`
	NonDuplicateIntent      GateResult `json:"non_duplicate_intent"`
	MultiStepDepth          GateResult `json:"multi_step_depth"`
}

func (g GatesSummary) AllPassed() bool {
	return g.YMYLSafe.Passed &&
		g.OfficialSourceAvailable.Passed &&
		g.NoFakeTesting.Passed &&
		g.NonDuplicateIntent.Passed &&
		g.MultiStepDepth.Passed
}

type FactorBreakdown struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Score       int      `json:"score"`
	MaxScore    int      `json:"max_score"`
	Provenance  []string `json:"provenance"`
	Evidence    string   `json:"evidence"`
	MissingFlag string   `json:"missing_flag,omitempty"`
}

type ScoreEvaluation struct {
	GatesPassed       bool              `json:"gates_passed"`
	Gates             GatesSummary      `json:"gates"`
	TotalScore        int               `json:"total_score"`
	Confidence        string            `json:"confidence"`
	RoutingBucket     string            `json:"routing_bucket"`
	Breakdown         []FactorBreakdown `json:"breakdown"`
	MissingData       []string          `json:"missing_data"`
	SERPSnapshot      []SERPResult      `json:"serp_snapshot"`
	OfficialSourceURL string            `json:"official_source_url"`
	DuplicateTopicID  string            `json:"duplicate_topic_id,omitempty"`
	SERPOverlapRatio  float64           `json:"serp_overlap_ratio"`
}

var ymylPatterns = []string{
	"khai báo thuế", "thuế thu nhập", "nộp thuế", "hoàn thuế", "tax return", "income tax",
	"chẩn đoán bệnh", "điều trị bệnh", "uống thuốc", "liều lượng thuốc", "medical diagnosis",
	"tư vấn pháp lý", "hợp đồng lao động", "khởi kiện", "legal advice",
	"đầu tư chứng khoán", "mua cổ phiếu", "vay tín chấp", "lãi suất vay", "crypto trading", "personal finance",
	"xin visa", "hồ sơ định cư", "nhập cư", "visa eligibility", "immigration",
}

var handsOnTestingPatterns = []string{
	"cầm nắm thực tế", "sau 6 tháng sử dụng", "độ bền thực tế", "test pin thực tế",
	"hands-on review", "after 30 days of use", "feels in hand",
}

var officialDocDomains = []string{
	"support.google.com", "developers.google.com", "cloud.google.com",
	"developers.cloudflare.com", "wordpress.org", "developer.wordpress.org",
	"docs.microsoft.com", "learn.microsoft.com", "help.etsy.com", "help.shopify.com",
	"payoneer.custhelp.com", "docs.n8n.io", "notion.so", "support.apple.com",
	"nginx.org", "mariadb.com", "datatracker.ietf.org", "rfc-editor.org",
}

var forumOrEnglishDomains = []string{
	"reddit.com", "superuser.com", "stackoverflow.com", "serverfault.com",
	"stackexchange.com", "github.com", "tinhte.vn", "voz.vn", "quora.com",
}

var spaceCollapse = regexp.MustCompile(`\s+`)

func NormalizeQueryKey(q string) string {
	s := strings.ToLower(strings.TrimSpace(q))
	s = strings.ReplaceAll(s, "đ", "d")
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	normalized, _, err := transform.String(t, s)
	if err == nil {
		s = normalized
	}
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) {
			b.WriteRune(r)
		} else {
			b.WriteRune(' ')
		}
	}
	return strings.TrimSpace(spaceCollapse.ReplaceAllString(b.String(), " "))
}

func InferSearchIntent(query string) string {
	lower := strings.ToLower(query)
	switch {
	case strings.Contains(lower, "so sánh") || strings.Contains(lower, " vs ") || strings.Contains(lower, "hay nên chọn"):
		return "comparison"
	case strings.Contains(lower, "cấu hình") || strings.Contains(lower, "thiết lập") || strings.Contains(lower, "spf") || strings.Contains(lower, "dkim") || strings.Contains(lower, "dmarc") || strings.Contains(lower, "dns"):
		return "configuration"
	case strings.Contains(lower, "lỗi") || strings.Contains(lower, "bị khóa") || strings.Contains(lower, "spam") || strings.Contains(lower, "error") || strings.Contains(lower, "không kết nối") || strings.Contains(lower, "suspended"):
		return "troubleshooting"
	default:
		return "how_to"
	}
}

// CheckYMYLSafe runs deterministically BEFORE any billable SERP lookup (fail-closed).
func CheckYMYLSafe(originalQuestion, canonicalQueryVI string) GateResult {
	combined := strings.ToLower(originalQuestion + " " + canonicalQueryVI)
	for _, pat := range ymylPatterns {
		if strings.Contains(combined, pat) {
			return GateResult{
				Passed:      false,
				Reason:      fmt.Sprintf("Tự động chặn YMYL (khớp quy tắc: %q)", pat),
				Measurement: "[Đo lường: Bộ lọc YMYL]",
			}
		}
	}
	return GateResult{
		Passed:      true,
		Reason:      "Không thuộc nhóm YMYL (y tế, pháp lý, tài chính cá nhân, thuế, visa)",
		Measurement: "[Đo lường: Bộ lọc YMYL]",
	}
}

type ExistingTopicSERP struct {
	TopicID            string
	NormalizedQueryKey string
	TopURLs            []string
}

type EvaluateInput struct {
	OriginalQuestion        string
	CanonicalQueryVI        string
	ClusterSlug             string
	ClusterIncumbents       []string
	SourceEngagementScore   int
	MonetizationOverride    *int
	SERP                    SERPResponse
	ExistingTopics          []ExistingTopicSERP
	OfficialSourceReachable bool
}

func EvaluateYMYLRejected(ymyl GateResult) ScoreEvaluation {
	return ScoreEvaluation{
		GatesPassed: false,
		Gates: GatesSummary{
			YMYLSafe:                ymyl,
			OfficialSourceAvailable: GateResult{Passed: false, Reason: "Bỏ qua do chặn YMYL trước khi gọi SERP", Measurement: "[Đo lường]"},
			NoFakeTesting:           GateResult{Passed: false, Reason: "Bỏ qua do chặn YMYL", Measurement: "[Ước tính AI]"},
			NonDuplicateIntent:      GateResult{Passed: false, Reason: "Bỏ qua do chặn YMYL", Measurement: "[Đo lường]"},
			MultiStepDepth:          GateResult{Passed: false, Reason: "Bỏ qua do chặn YMYL", Measurement: "[Ước tính AI]"},
		},
		TotalScore:    0,
		Confidence:    "high",
		RoutingBucket: "auto_reject",
		Breakdown:     []FactorBreakdown{},
		MissingData:   []string{},
		SERPSnapshot:  []SERPResult{},
	}
}

func EvaluateTopic(in EvaluateInput) ScoreEvaluation {
	ymyl := CheckYMYLSafe(in.OriginalQuestion, in.CanonicalQueryVI)
	if !ymyl.Passed {
		return EvaluateYMYLRejected(ymyl)
	}

	incumbentSet := make(map[string]bool, len(in.ClusterIncumbents))
	for _, d := range site.NormalizeDomains(in.ClusterIncumbents) {
		incumbentSet[d] = true
	}

	var (
		officialURL     string
		enOrForumCount  int
		incumbentCount  int
		staleCount      int
		top5ForumOrNiche int
		matchedIncumbents []string
		topURLs         []string
	)

	snapshot := make([]SERPResult, 0, len(in.SERP.Results))
	for i, res := range in.SERP.Results {
		if i >= 10 {
			break
		}
		dom := site.NormalizeDomain(res.Domain)
		if dom == "" {
			dom = site.NormalizeDomain(res.URL)
		}
		res.Domain = dom
		topURLs = append(topURLs, canonicalizeURL(res.URL))

		tags := append([]string{}, res.Tags...)
		if res.IsOfficialDoc || isOfficialDomain(dom) {
			res.IsOfficialDoc = true
			if officialURL == "" {
				officialURL = res.URL
			}
			tags = appendUnique(tags, "Tài liệu chính thức")
		}
		if res.Language == "en" || isForumOrEnglishDomain(dom) {
			enOrForumCount++
			if res.Rank <= 5 {
				top5ForumOrNiche++
			}
			tags = appendUnique(tags, "EN/Diễn đàn")
		}
		if incumbentSet[dom] {
			incumbentCount++
			matchedIncumbents = appendUnique(matchedIncumbents, dom)
			tags = appendUnique(tags, "Trang bán hàng/Incumbent")
		}
		if res.AgeMonths != nil && *res.AgeMonths > 24 {
			staleCount++
			tags = appendUnique(tags, fmt.Sprintf("Bài cũ · %d tháng", *res.AgeMonths))
		}
		res.Tags = tags
		snapshot = append(snapshot, res)
	}

	// Gate 2: Official / Primary Source Available
	officialGate := GateResult{
		Passed:      officialURL != "" && in.OfficialSourceReachable,
		Measurement: "[Đo lường: SERP + HTTP 200]",
	}
	if officialGate.Passed {
		officialGate.Reason = "Tìm thấy nguồn chính thức khả dụng: " + officialURL
	} else {
		officialGate.Reason = "Chưa tìm thấy tài liệu chính thức khả dụng (HTTP 200)"
	}

	// Gate 3: No First-Hand Product Testing Required
	noTestingGate := GateResult{
		Passed:      true,
		Reason:      "Có thể kiểm chứng trực tiếp qua tài liệu/cấu hình chính thức",
		Measurement: "[Ước tính AI]",
	}
	lowerQ := strings.ToLower(in.OriginalQuestion + " " + in.CanonicalQueryVI)
	for _, pat := range handsOnTestingPatterns {
		if strings.Contains(lowerQ, pat) {
			noTestingGate.Passed = false
			noTestingGate.Reason = "Yêu cầu trải nghiệm/thử nghiệm vật lý thực tế (bị cấm)"
			break
		}
	}

	// Gate 4: Non-Duplicate Intent (< 40% live VN SERP URL overlap, or < 70% query-token overlap in demo_mock SERP mode)
	normKey := NormalizeQueryKey(in.CanonicalQueryVI)
	isMockSERP := strings.EqualFold(strings.TrimSpace(in.SERP.Provider), "demo_mock")
	maxOverlap := 0.0
	var dupID string
	dupThreshold := 0.40
	if isMockSERP {
		dupThreshold = 0.70
	}
	normTokens := strings.Fields(normKey)
	for _, ex := range in.ExistingTopics {
		if ex.NormalizedQueryKey == normKey && normKey != "" {
			maxOverlap = 1.0
			dupID = ex.TopicID
			break
		}
		var ov float64
		if isMockSERP {
			// Mock SERP returns identical template URLs per cluster, so compare normalized query tokens instead.
			ov = jaccard(normTokens, strings.Fields(ex.NormalizedQueryKey))
		} else {
			ov = jaccard(topURLs, ex.TopURLs)
		}
		if ov > maxOverlap {
			maxOverlap = ov
			if ov >= dupThreshold {
				dupID = ex.TopicID
			}
		}
	}
	dupGate := GateResult{
		Passed:      maxOverlap < dupThreshold,
		Measurement: "[Đo lường: Trùng lặp truy vấn & SERP Top 10]",
	}
	if dupGate.Passed {
		if isMockSERP {
			dupGate.Reason = fmt.Sprintf("Độ trùng lặp truy vấn %.0f%% (< 70%%)", maxOverlap*100)
		} else {
			dupGate.Reason = fmt.Sprintf("Độ trùng lặp SERP %.0f%% (< 40%%)", maxOverlap*100)
		}
	} else {
		if isMockSERP {
			dupGate.Reason = fmt.Sprintf("Trùng ý định truy vấn (%.0f%% >= 70%%) — nên gộp cụm", maxOverlap*100)
		} else {
			dupGate.Reason = fmt.Sprintf("Trùng ý định tìm kiếm (SERP overlap %.0f%% >= 40%%) — nên gộp cụm", maxOverlap*100)
		}
	}

	// Gate 5: Multi-Step Depth
	wordCount := len(strings.Fields(in.CanonicalQueryVI))
	depthGate := GateResult{
		Passed:      wordCount >= 4,
		Measurement: "[Ước tính AI]",
	}
	if depthGate.Passed {
		depthGate.Reason = "Câu hỏi kỹ thuật nhiều bước / xử lý lỗi"
	} else {
		depthGate.Reason = "Truy vấn quá ngắn/định nghĩa 1 dòng, thiếu chiều sâu nhiều bước"
	}

	gates := GatesSummary{
		YMYLSafe:                ymyl,
		OfficialSourceAvailable: officialGate,
		NoFakeTesting:           noTestingGate,
		NonDuplicateIntent:      dupGate,
		MultiStepDepth:          depthGate,
	}

	var missing []string

	// Factor 1: Vietnamese SERP Gap (30 pts: 20 measured + 10 AI est)
	gapMeasured := 0
	if enOrForumCount >= 2 {
		gapMeasured += 10
	} else if enOrForumCount == 1 {
		gapMeasured += 5
	}
	if staleCount >= 1 || incumbentCount >= 2 {
		gapMeasured += 10
	} else if incumbentCount == 1 {
		gapMeasured += 5
	}
	gapAIEst := 7
	if enOrForumCount >= 2 || staleCount >= 1 {
		gapAIEst = 8
	}
	gapScore := minInt(30, gapMeasured+gapAIEst)
	gapEvidence := fmt.Sprintf("%d kết quả EN/diễn đàn, %d bài cũ (>24th), %d incumbent (%s)",
		enOrForumCount, staleCount, incumbentCount, strings.Join(matchedIncumbents, ", "))

	// Factor 2: Search Demand & Signal (20 pts measured)
	demandScore := 0
	demandMissing := ""
	if in.SERP.MonthlyVolume != nil && *in.SERP.MonthlyVolume > 0 {
		v := *in.SERP.MonthlyVolume
		switch {
		case v >= 1000:
			demandScore += 10
		case v >= 300:
			demandScore += 8
		case v >= 100:
			demandScore += 6
		default:
			demandScore += 4
		}
	} else {
		missing = append(missing, "volume_missing")
		demandMissing = "volume_missing"
		demandScore += 4 // proxy baseline before 12/20 cap
	}
	if in.SERP.InAutocomplete || in.SERP.InPAA {
		demandScore += 5
	}
	if in.SourceEngagementScore >= 10 {
		demandScore += 5
	} else if in.SourceEngagementScore > 0 {
		demandScore += 3
	}
	if demandMissing == "volume_missing" && demandScore > 12 {
		demandScore = 12
	}
	demandEvidence := "Tín hiệu Autocomplete/PAA & nguồn gốc"
	if in.SERP.MonthlyVolume != nil && *in.SERP.MonthlyVolume > 0 {
		demandEvidence = fmt.Sprintf("Volume VN đo lường: %d/tháng; Autocomplete=%v, PAA=%v", *in.SERP.MonthlyVolume, in.SERP.InAutocomplete, in.SERP.InPAA)
	} else {
		demandEvidence = fmt.Sprintf("Thiếu dữ liệu volume VN (trần 12/20); Autocomplete=%v, PAA=%v", in.SERP.InAutocomplete, in.SERP.InPAA)
	}

	// Factor 3: Low Competition & AI Overview Survival (20 pts: 15 measured + 5 AI est)
	aioScore := 0
	if !in.SERP.HasAIOverview {
		aioScore += 10
	} else if depthGate.Passed {
		aioScore += 5 // multi-step workflow still earns clicks
	}
	if top5ForumOrNiche >= 1 {
		aioScore += 10
	} else {
		aioScore += 5
	}
	aioScore = minInt(20, aioScore)
	aioEvidence := fmt.Sprintf("AI Overview=%v; %d diễn đàn/niche trong Top 5", in.SERP.HasAIOverview, top5ForumOrNiche)

	// Factor 4: Official Source & Value-Add (15 pts: 8 measured + 7 AI est)
	officialScore := 0
	if officialGate.Passed {
		officialScore += 8
	}
	isHowToStepGuide := isClearHowToTopic(lowerQ)
	if isHowToStepGuide && officialGate.Passed {
		officialScore += 7 // prefer "how to..." topics with clear steps in official documentation
	} else {
		officialScore += 5
	}
	officialScore = minInt(15, officialScore)

	// Factor 5: VN Monetization Angle (10 pts: AI est + manual override)
	monetScore := estimateClusterMonetization(in.ClusterSlug, lowerQ)
	monetProv := []string{"[Ước tính AI]"}
	if in.MonetizationOverride != nil {
		monetScore = clamp(*in.MonetizationOverride, 0, 10)
		monetProv = []string{"[Đánh giá thủ công]"}
	}

	// Factor 6: Solo Reviewer Effort / Verifiability (5 pts: AI est) + Specialist-Knowledge Penalty
	specialistHit := detectDeepSpecialistTopic(lowerQ)
	effortScore := 4
	effortEvidence := "Kiểm chứng được theo tài liệu chính thức trong <= 15-20 phút"
	specialistPenalty := 0
	if specialistHit != "" {
		effortScore = 1
		specialistPenalty = 12
		effortEvidence = fmt.Sprintf("Phạt -12 điểm: cần kiến thức chuyên sâu (%q), khó đối chiếu nhanh bằng tài liệu hướng dẫn phổ thông", specialistHit)
	} else if officialGate.Passed && isHowToStepGuide {
		effortScore = 5
		effortEvidence = "Ưu tiên dạng «how to…» có từng bước rõ ràng trong tài liệu chính thức, dễ đối chiếu trích dẫn"
	} else if officialGate.Passed && InferSearchIntent(in.CanonicalQueryVI) != "comparison" {
		effortScore = 5
	}

	totalScore := gapScore + demandScore + aioScore + officialScore + monetScore + effortScore - specialistPenalty
	if totalScore < 0 {
		totalScore = 0
	}

	confidence := "high"
	if len(missing) > 0 {
		confidence = "medium"
	}
	if len(snapshot) == 0 {
		missing = append(missing, "serp_empty")
		confidence = "low"
	}

	routing := "auto_reject"
	if gates.AllPassed() {
		switch {
		case totalScore >= 75 && (confidence == "high" || confidence == "medium"):
			routing = "priority_approval"
		case totalScore >= 60:
			routing = "cluster_backlog"
		default:
			routing = "auto_reject"
		}
	}

	breakdown := []FactorBreakdown{
		{
			Key:        "vn_serp_gap",
			Label:      "Khoảng trống nội dung VN",
			Score:      gapScore,
			MaxScore:   30,
			Provenance: []string{"[Đo lường: " + providerLabel(in.SERP.Provider) + "]", "[Ước tính AI]"},
			Evidence:   gapEvidence,
		},
		{
			Key:         "search_demand",
			Label:       "Nhu cầu tìm kiếm & tín hiệu",
			Score:       demandScore,
			MaxScore:    20,
			Provenance:  []string{"[Đo lường: " + providerLabel(in.SERP.Provider) + "]"},
			Evidence:    demandEvidence,
			MissingFlag: demandMissing,
		},
		{
			Key:        "competition_aio",
			Label:      "Cạnh tranh thấp & Chống AI Overview",
			Score:      aioScore,
			MaxScore:   20,
			Provenance: []string{"[Đo lường: " + providerLabel(in.SERP.Provider) + "]", "[Ước tính AI]"},
			Evidence:   aioEvidence,
		},
		{
			Key:        "official_value_add",
			Label:      "Nguồn chính thức & Giá trị bổ sung",
			Score:      officialScore,
			MaxScore:   15,
			Provenance: []string{"[Đo lường: HTTP 200]", "[Ước tính AI]"},
			Evidence:   officialGate.Reason,
		},
		{
			Key:        "vn_monetization",
			Label:      "Góc độ kiếm tiền tại VN",
			Score:      monetScore,
			MaxScore:   10,
			Provenance: monetProv,
			Evidence:   monetizationHint(in.ClusterSlug),
		},
		{
			Key:        "reviewer_effort",
			Label:      "Công sức kiểm chứng (Solo Reviewer)",
			Score:      effortScore,
			MaxScore:   5,
			Provenance: []string{"[Ước tính AI]"},
			Evidence:   effortEvidence,
		},
	}

	return ScoreEvaluation{
		GatesPassed:       gates.AllPassed(),
		Gates:             gates,
		TotalScore:        totalScore,
		Confidence:        confidence,
		RoutingBucket:     routing,
		Breakdown:         breakdown,
		MissingData:       missing,
		SERPSnapshot:      snapshot,
		OfficialSourceURL: officialURL,
		DuplicateTopicID:  dupID,
		SERPOverlapRatio:  maxOverlap,
	}
}

var deepSpecialistPatterns = []string{
	"kernel panic", "ebpf", "bgp routing", "ldap schema", "kerberos",
	"zero-day", "reverse engineer", "dịch ngược", "smart contract audit",
	"custom cryptography", "sap abap", "kubernetes cni", "fpga",
	"penetration test", "memory forensics", "assembly", "raft protocol",
	"distributed consensus", "bảo mật hạt nhân", "viết driver",
}

func detectDeepSpecialistTopic(lowerQuery string) string {
	for _, pat := range deepSpecialistPatterns {
		if strings.Contains(lowerQuery, pat) {
			return pat
		}
	}
	return ""
}

func isClearHowToTopic(lowerQuery string) bool {
	for _, pat := range []string{
		"cách ", "hướng dẫn ", "làm sao ", "how to ", "thiết lập ",
		"cấu hình ", "khắc phục ", "xử lý lỗi ", "sửa lỗi ", "tạo ", "bật ", "tắt ",
	} {
		if strings.Contains(lowerQuery, pat) {
			return true
		}
	}
	return false
}

// MockSERPProvider produces realistic, clearly labeled demo VN SERP snapshots when DataForSEO
// credentials are not configured (keeps CI and offline testing 100% free and deterministic).
type MockSERPProvider struct{}

func (MockSERPProvider) FetchVN(_ context.Context, canonicalQuery string) (SERPResponse, error) {
	lower := strings.ToLower(canonicalQuery)
	age26 := 26
	age19 := 19
	age30 := 30
	vol := 480

	results := []SERPResult{
		{Rank: 1, URL: "https://support.google.com/a/answer/33786", Domain: "support.google.com", Title: "Google Workspace Admin Help — Official Guide", Language: "en", IsOfficialDoc: true},
		{Rank: 2, URL: "https://superuser.com/questions/1842910", Domain: "superuser.com", Title: "Community troubleshooting thread", Language: "en"},
		{Rank: 3, URL: "https://matbao.net/kien-thuc/huong-dan-cu", Domain: "matbao.net", Title: "Hướng dẫn cơ bản từ nhà cung cấp", Language: "vi", AgeMonths: &age26},
		{Rank: 4, URL: "https://tinhte.vn/thread/hoi-dap-ky-thuat", Domain: "tinhte.vn", Title: "Hỏi đáp cộng đồng Tinh Tế", Language: "vi", AgeMonths: &age19},
		{Rank: 5, URL: "https://azdigi.com/blog/huong-dan-hosting", Domain: "azdigi.com", Title: "Blog hướng dẫn AZDIGI", Language: "vi", AgeMonths: &age30},
		{Rank: 6, URL: "https://vietnix.vn/huong-dan-wordpress", Domain: "vietnix.vn", Title: "Kiến thức Vietnix", Language: "vi"},
	}

	switch {
	case strings.Contains(lower, "wordpress") || strings.Contains(lower, "hosting") || strings.Contains(lower, "nginx"):
		results[0] = SERPResult{Rank: 1, URL: "https://developer.wordpress.org/advanced-administration/", Domain: "developer.wordpress.org", Title: "WordPress Official Developer Documentation", Language: "en", IsOfficialDoc: true}
	case strings.Contains(lower, "apps script") || strings.Contains(lower, "sheets") || strings.Contains(lower, "n8n"):
		results[0] = SERPResult{Rank: 1, URL: "https://developers.google.com/apps-script/guides/sheets", Domain: "developers.google.com", Title: "Google Apps Script Official Documentation", Language: "en", IsOfficialDoc: true}
	case strings.Contains(lower, "etsy") || strings.Contains(lower, "shopify") || strings.Contains(lower, "payoneer"):
		results[0] = SERPResult{Rank: 1, URL: "https://help.etsy.com/hc/en-us/articles/115015672628", Domain: "help.etsy.com", Title: "Etsy Seller Handbook & Help Center", Language: "en", IsOfficialDoc: true}
	}

	var monthlyVol *int = &vol
	if strings.Contains(lower, "longtail") || len(strings.Fields(lower)) > 11 {
		monthlyVol = nil
	}

	return SERPResponse{
		CanonicalQuery: canonicalQuery,
		LocationCode:   2704,
		LanguageCode:   "vi",
		Results:        results,
		HasAIOverview:  false,
		MonthlyVolume:  monthlyVol,
		InAutocomplete: true,
		InPAA:          true,
		Provider:       "demo_mock",
		CostUSD:        0.001,
	}, nil
}

// DataForSEOSERPProvider calls the official DataForSEO Google Organic Live Advanced endpoint
// targeting Vietnam (location_code=2704, language_code="vi").
type DataForSEOSERPProvider struct {
	Login    string
	Password string
	BaseURL  string
	Client   *http.Client
}

func (p *DataForSEOSERPProvider) FetchVN(ctx context.Context, canonicalQuery string) (SERPResponse, error) {
	base := p.BaseURL
	if base == "" {
		base = "https://api.dataforseo.com/v3"
	}
	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 25 * time.Second}
	}

	body, _ := json.Marshal([]map[string]any{
		{
			"keyword":       canonicalQuery,
			"location_code": 2704,
			"language_code": "vi",
			"depth":         10,
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/serp/google/organic/live/advanced", strings.NewReader(string(body)))
	if err != nil {
		return SERPResponse{}, err
	}
	req.SetBasicAuth(p.Login, p.Password)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return SERPResponse{}, fmt.Errorf("dataforseo serp fetch: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return SERPResponse{}, fmt.Errorf("dataforseo serp status %d", resp.StatusCode)
	}

	var payload struct {
		Tasks []struct {
			Cost   float64 `json:"cost"`
			Result []struct {
				Items []struct {
					Type         string `json:"type"`
					RankAbsolute int    `json:"rank_absolute"`
					URL          string `json:"url"`
					Domain       string `json:"domain"`
					Title        string `json:"title"`
					Description  string `json:"description"`
				} `json:"items"`
			} `json:"result"`
		} `json:"tasks"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return SERPResponse{}, err
	}

	out := SERPResponse{
		CanonicalQuery: canonicalQuery,
		LocationCode:   2704,
		LanguageCode:   "vi",
		Provider:       "dataforseo",
		CostUSD:        0.002,
	}
	for _, task := range payload.Tasks {
		if task.Cost > 0 {
			out.CostUSD = task.Cost
		}
		for _, r := range task.Result {
			for _, item := range r.Items {
				switch item.Type {
				case "ai_overview":
					out.HasAIOverview = true
				case "people_also_ask":
					out.InPAA = true
				case "organic":
					if len(out.Results) < 10 {
						lang := "vi"
						if isForumOrEnglishDomain(site.NormalizeDomain(item.Domain)) || isOfficialDomain(site.NormalizeDomain(item.Domain)) {
							lang = "en"
						}
						out.Results = append(out.Results, SERPResult{
							Rank:     len(out.Results) + 1,
							URL:      item.URL,
							Domain:   site.NormalizeDomain(item.Domain),
							Title:    item.Title,
							Snippet:  item.Description,
							Language: lang,
						})
					}
				}
			}
		}
	}
	return out, nil
}

func isOfficialDomain(dom string) bool {
	for _, od := range officialDocDomains {
		if dom == od || strings.HasSuffix(dom, "."+od) {
			return true
		}
	}
	return false
}

func isForumOrEnglishDomain(dom string) bool {
	for _, fd := range forumOrEnglishDomains {
		if dom == fd || strings.HasSuffix(dom, "."+fd) {
			return true
		}
	}
	return false
}

func estimateClusterMonetization(clusterSlug, lowerQuery string) int {
	switch clusterSlug {
	case "email-workspace":
		return 8
	case "wordpress-hosting":
		return 9
	case "ban-hang-quoc-te":
		return 8
	case "tu-dong-hoa":
		if strings.Contains(lowerQuery, "n8n") || strings.Contains(lowerQuery, "make") || strings.Contains(lowerQuery, "notion") {
			return 8
		}
		return 6
	default:
		return 3
	}
}

func monetizationHint(clusterSlug string) string {
	switch clusterSlug {
	case "email-workspace":
		return "Affiliate Google Workspace / Zoho / tên miền; Lead-gen cài đặt email doanh nghiệp"
	case "wordpress-hosting":
		return "Affiliate hosting/VPS/Cloudflare/plugin bản quyền; Lead-gen tối ưu WordPress"
	case "ban-hang-quoc-te":
		return "Affiliate Shopify/Payoneer/công cụ fulfillment & quản lý shop quốc tế"
	case "tu-dong-hoa":
		return "Affiliate Notion/Make/n8n hosting; Lead-gen triển khai tự động hóa cho SME"
	default:
		return "Quảng cáo hiển thị (trần 3/10 nếu chưa có góc affiliate/lead-gen)"
	}
}

func providerLabel(p string) string {
	if p == "dataforseo" {
		return "DataForSEO"
	}
	return "DataForSEO (demo_mock)"
}

func canonicalizeURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return strings.ToLower(strings.TrimSpace(raw))
	}
	u.RawQuery = ""
	u.Fragment = ""
	return strings.TrimRight(strings.ToLower(u.String()), "/")
}

func jaccard(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	setA := make(map[string]bool, len(a))
	for _, x := range a {
		if x != "" {
			setA[x] = true
		}
	}
	setB := make(map[string]bool, len(b))
	for _, x := range b {
		if x != "" {
			setB[x] = true
		}
	}
	inter := 0
	union := len(setA)
	for x := range setB {
		if setA[x] {
			inter++
		} else {
			union++
		}
	}
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func appendUnique(s []string, v string) []string {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
