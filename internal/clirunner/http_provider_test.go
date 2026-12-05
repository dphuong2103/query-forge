package clirunner

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCallOpenRouterAPIAppendsOnlineAndExtractsUsage(t *testing.T) {
	var gotModel, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel, _ = body["model"].(string)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"model": "openai/gpt-5:online",
			"choices": [{"message": {"content": "{\"ok\":true}"}}],
			"usage": {"prompt_tokens": 1200, "completion_tokens": 300, "cost": 0.0245}
		}`))
	}))
	defer srv.Close()

	res, err := callOpenRouterAPI(context.Background(), srv.Client(), srv.URL, "sk-or-test", "openai/gpt-5", "sys", "hello", true)
	if err != nil {
		t.Fatalf("callOpenRouterAPI failed: %v", err)
	}
	if gotAuth != "Bearer sk-or-test" {
		t.Fatalf("unexpected auth header: %q", gotAuth)
	}
	if gotModel != "openai/gpt-5:online" {
		t.Fatalf("expected :online suffix when web search enabled, got %q", gotModel)
	}
	if res.Text != `{"ok":true}` || res.TokensIn != 1200 || res.TokensOut != 300 || res.CostUSD != 0.0245 {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestCallGeminiNativeAPIWithGoogleSearch(t *testing.T) {
	var gotKey string
	var hasGoogleSearch bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("x-goog-api-key")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if tools, ok := body["tools"].([]any); ok && len(tools) > 0 {
			hasGoogleSearch = true
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"candidates": [{"content": {"parts": [{"text": "Xin chào từ Gemini API"}]}}],
			"usageMetadata": {"promptTokenCount": 500, "candidatesTokenCount": 80}
		}`))
	}))
	defer srv.Close()

	res, err := callGeminiNativeAPI(context.Background(), srv.Client(), srv.URL, "AIza-test", "gemini-2.5-flash", "sys", "hi", true)
	if err != nil {
		t.Fatalf("callGeminiNativeAPI failed: %v", err)
	}
	if gotKey != "AIza-test" || !hasGoogleSearch {
		t.Fatalf("expected API key header and google_search tool, got key=%q search=%v", gotKey, hasGoogleSearch)
	}
	if !strings.Contains(res.Text, "Gemini API") || res.TokensIn != 500 {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestStageAwareSkillSystemPrompt(t *testing.T) {
	if got := detectSkillStage("# QueryForge Prompt Pack — Bước 3: Nghiên cứu tài liệu chính thức (`research`)"); got != "research" {
		t.Fatalf("expected research stage, got %q", got)
	}
	if got := detectSkillStage("# QueryForge Prompt Pack — Bước 4: Viết bản nháp bài viết Tiếng Việt (`draft`)"); got != "draft" {
		t.Fatalf("expected draft stage, got %q", got)
	}
	if got := detectSkillStage("# QueryForge Prompt Pack — Bước 5: Kiểm định chất lượng QA (`qa`)"); got != "qa" {
		t.Fatalf("expected qa stage, got %q", got)
	}
	if got := detectSkillStage("Phân loại câu hỏi kỹ thuật sau vào ĐÚNG 1 cụm"); got != "classify" {
		t.Fatalf("expected classify stage, got %q", got)
	}

	clsPrompt, clsSkills := buildHTTPAPISystemPrompt("classify")
	if len(clsSkills) != 0 || !strings.Contains(clsPrompt, "cluster_slug") {
		t.Fatalf("expected lean classify prompt with 0 skills, got skills=%v", clsSkills)
	}
	draftPrompt, draftSkills := buildHTTPAPISystemPrompt("draft")
	if len(draftSkills) != 3 || !strings.Contains(draftPrompt, "vietnamizer/enterprise-technical-rules") {
		t.Fatalf("expected 3 draft skills including enterprise-technical-rules, got skills=%v", draftSkills)
	}
	qaPrompt, qaSkills := buildHTTPAPISystemPrompt("qa")
	if len(qaSkills) != 2 || !strings.Contains(qaPrompt, "terminology-consistency") {
		t.Fatalf("expected 2 qa skills including terminology-consistency, got skills=%v", qaSkills)
	}
}
