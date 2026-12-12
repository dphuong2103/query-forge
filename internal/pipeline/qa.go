package pipeline

import (
	"fmt"
	"strings"

	"github.com/orca/query-forge/internal/ai"
)

const MaxAutoRevisions = 2

type HumanChecklist struct {
	SourcesVerified   bool `json:"sources_verified"`
	NoFakeTesting     bool `json:"no_fake_testing"`
	NaturalVietnamese bool `json:"natural_vietnamese"`
	ScopeVerified     bool `json:"scope_verified"`
}

func (c HumanChecklist) IsComplete() bool {
	return c.SourcesVerified && c.NoFakeTesting && c.NaturalVietnamese && c.ScopeVerified
}

type DeterministicChecks struct {
	CitationsVerified  bool `json:"citations_verified"`
	DirectAnswerOK     bool `json:"direct_answer_ok"`
	ScopeLimitationsOK bool `json:"scope_limitations_ok"`
	NoFakeTestingOK    bool `json:"no_fake_testing_ok"`
	StructureOK        bool `json:"structure_ok"`
}

type QAResult struct {
	Passed          bool                `json:"passed"`
	QualityScore    int                 `json:"quality_score"`
	Checks          DeterministicChecks `json:"deterministic_checks"`
	Findings        []string            `json:"findings"`
	RevisionRequest string              `json:"revision_request"`
}

var fakeTestingClaimPhrases = []string{
	"chúng tôi đã thử nghiệm trực tiếp 30 ngày",
	"chúng tôi đã test trực tiếp trên tay",
	"sau 6 tháng sử dụng thực tế sản phẩm này",
	"we physically tested this hardware",
}

func RunDeterministicQA(
	directAnswer string,
	scopeLimitations string,
	bodyMarkdown string,
	refs []ai.ReferenceItem,
	researchSources []ai.ResearchSource,
) QAResult {
	allowed := make(map[string]bool, len(researchSources))
	for _, s := range researchSources {
		allowed[normalizeRefURL(s.URL)] = true
	}

	var findings []string
	checks := DeterministicChecks{
		CitationsVerified:  true,
		DirectAnswerOK:     len([]rune(strings.TrimSpace(directAnswer))) >= 40,
		ScopeLimitationsOK: len([]rune(strings.TrimSpace(scopeLimitations))) >= 30,
		NoFakeTestingOK:    true,
		StructureOK:        strings.Count(bodyMarkdown, "## ") >= 2 && len([]rune(strings.TrimSpace(bodyMarkdown))) >= 250,
	}

	if len(refs) == 0 {
		checks.CitationsVerified = false
		findings = append(findings, "Bài viết chưa có Nguồn tham khảo nào.")
	} else {
		for _, ref := range refs {
			if !allowed[normalizeRefURL(ref.URL)] {
				checks.CitationsVerified = false
				findings = append(findings, fmt.Sprintf("Nguồn tham khảo %q không nằm trong báo cáo nghiên cứu đã xác minh.", ref.URL))
			}
		}
	}

	if !checks.DirectAnswerOK {
		findings = append(findings, "Thiếu mục Trả lời nhanh đủ rõ ràng (>= 40 ký tự).")
	}
	if !checks.ScopeLimitationsOK {
		findings = append(findings, "Thiếu mục Phạm vi & Giới hạn nêu rõ điều kiện áp dụng và không thử nghiệm vật lý.")
	}
	if !checks.StructureOK {
		findings = append(findings, "Cấu trúc bài viết cần tối thiểu 2 tiêu đề H2 (##) và nội dung chi tiết >= 250 ký tự.")
	}

	lowerBody := strings.ToLower(bodyMarkdown + " " + directAnswer)
	for _, phrase := range fakeTestingClaimPhrases {
		if strings.Contains(lowerBody, phrase) {
			checks.NoFakeTestingOK = false
			findings = append(findings, fmt.Sprintf("Phát hiện tuyên bố thử nghiệm vật lý không có thật (%q).", phrase))
		}
	}

	score := 0
	if checks.CitationsVerified {
		score += 35
	}
	if checks.DirectAnswerOK {
		score += 15
	}
	if checks.ScopeLimitationsOK {
		score += 15
	}
	if checks.NoFakeTestingOK {
		score += 20
	}
	if checks.StructureOK {
		score += 15
	}

	passed := checks.CitationsVerified && checks.DirectAnswerOK && checks.ScopeLimitationsOK && checks.NoFakeTestingOK && checks.StructureOK
	revReq := ""
	if !passed {
		revReq = strings.Join(findings, " ")
	}
	return QAResult{
		Passed:          passed,
		QualityScore:    score,
		Checks:          checks,
		Findings:        findings,
		RevisionRequest: revReq,
	}
}

func normalizeRefURL(u string) string {
	s := strings.ToLower(strings.TrimSpace(u))
	if idx := strings.IndexByte(s, '#'); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimRight(s, "/")
}
