package clirunner

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/orca/query-forge/internal/ai"
)

func TestInferModelVendor(t *testing.T) {
	cases := []struct {
		provider string
		model    string
		want     string
	}{
		{"openrouter", "openai/gpt-5", "openai"},
		{"openrouter", "anthropic/claude-sonnet-4.5", "anthropic"},
		{"openrouter", "google/gemini-2.5-pro", "google"},
		{"openrouter", "deepseek/deepseek-chat", "deepseek"},
		{"openai_api", "gpt-5", "openai"},
		{"codex", "", "openai"},
		{"claude", "claude-sonnet-4-6", "anthropic"},
		{"gemini_api", "gemini-2.5-flash", "google"},
		{"antigravity", "", "google"},
		{"deepseek_api", "deepseek-chat", "deepseek"},
	}
	for _, tc := range cases {
		if got := InferModelVendor(tc.provider, tc.model); got != tc.want {
			t.Errorf("InferModelVendor(%q, %q) = %q, want %q", tc.provider, tc.model, got, tc.want)
		}
	}
}

func TestPickCrossVendorOpenRouterModelDiffersFromDraft(t *testing.T) {
	for _, draftVendor := range []string{"openai", "anthropic", "google", "deepseek"} {
		qaModel := pickCrossVendorOpenRouterModel(draftVendor)
		qaVendor := InferModelVendor("openrouter", qaModel)
		if qaVendor == draftVendor {
			t.Fatalf("pickCrossVendorOpenRouterModel(%q) returned %q with same vendor %q", draftVendor, qaModel, qaVendor)
		}
	}
}

func TestBuildRecommendationCheckPromptSurfacesRFC7208Ptr(t *testing.T) {
	rfcURL := "https://datatracker.ietf.org/doc/html/rfc7208"
	pages := map[string]ai.FetchedSource{
		strings.ToLower(rfcURL): {
			URL:   rfcURL,
			Title: "RFC 7208 - Sender Policy Framework (SPF)",
			ExtractedText: "RFC 7208 Section 4.6.4 DNS Lookup Limits\n\n" +
				"SPF implementations MUST limit the total number of those terms to 10 during SPF evaluation.\n\n" +
				"5.5. \"ptr\" (do not use)\n\n" +
				"This mechanism SHOULD NOT be published. See the note at the end of this section for more information.\n",
		},
	}
	prompt := BuildRecommendationCheckPrompt(
		uuid.New(),
		"Cấu hình bản ghi SPF dài an toàn qua DNS/UDP",
		"Giữ tổng số tra cứu DNS tối đa 10.",
		"Tổng hợp từ RFC 7208.",
		"Chỉ giữ include/a/mx/ptr/exists/redirect thực sự cần thiết, đảm bảo tổng không quá 10.",
		pages,
		[]string{rfcURL},
	)
	if !strings.Contains(prompt, "This mechanism SHOULD NOT be published") {
		t.Fatalf("expected RFC 7208 ptr SHOULD NOT snippet in recommendation check prompt")
	}
	if !strings.Contains(prompt, "recommendation_omission") || !strings.Contains(prompt, "recommendation_contradiction") {
		t.Fatalf("expected recommendation_omission and recommendation_contradiction schema in prompt")
	}
}

func TestStripJSONCodeFence(t *testing.T) {
	raw := "```json\n{\"article_id\":\"123\",\"has_issues\":true,\"flags\":[]}\n```"
	got := stripJSONCodeFence(raw)
	if got != `{"article_id":"123","has_issues":true,"flags":[]}` {
		t.Fatalf("unexpected stripJSONCodeFence result: %q", got)
	}
	_ = context.Background()
}
