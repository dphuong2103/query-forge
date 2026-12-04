package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAnthropicAndGeminiProvidersAndRouter(t *testing.T) {
	anthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "anth-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"text":"{\"summary\":\"Tom tat SPF\",\"conflicts\":[],\"claims\":[{\"claim\":\"Chi giu 1 SPF\",\"source_url\":\"https://support.google.com/a/answer/33786\"}]}"}],"usage":{"input_tokens":120,"output_tokens":80}}`))
	}))
	defer anthSrv.Close()

	ap := &AnthropicProvider{APIKey: "anth-key", BaseURL: anthSrv.URL, Model: "claude-3-5-sonnet-latest", Client: anthSrv.Client()}
	res, err := ap.GenerateResearch(context.Background(), "SPF Gmail", "email-workspace", "sys", []FetchedSource{{URL: "https://support.google.com/a/answer/33786", Title: "Google"}})
	if err != nil || res.Provider != "anthropic" || res.Summary != "Tom tat SPF" || res.TokensIn != 120 {
		t.Fatalf("unexpected anthropic result: %+v err=%v", res, err)
	}

	gemSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"summary\":\"Tom tat Gemini\",\"conflicts\":[],\"claims\":[]}"}]}}],"usageMetadata":{"promptTokenCount":90,"candidatesTokenCount":60}}`))
	}))
	defer gemSrv.Close()

	gp := &GeminiProvider{APIKey: "gem-key", BaseURL: gemSrv.URL, Model: "gemini-2.0-flash", Client: gemSrv.Client()}
	res2, err := gp.GenerateResearch(context.Background(), "SPF Gmail", "email-workspace", "sys", nil)
	if err != nil || res2.Provider != "gemini" || res2.Summary != "Tom tat Gemini" || res2.TokensOut != 60 {
		t.Fatalf("unexpected gemini result: %+v err=%v", res2, err)
	}

	router := &ProviderRouter{OpenAIKey: "", AnthropicKey: "", GeminiKey: ""}
	if _, ok := router.Resolve("anthropic", "claude-3-5-sonnet-latest").(MockGroundedProvider); !ok {
		t.Fatal("expected fallback to MockGroundedProvider when API key is unset")
	}
}
