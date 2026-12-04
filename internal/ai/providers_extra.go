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

// ProviderRouter resolves the configured AI provider & model per stage from prompt_versions,
// falling back transparently to MockGroundedProvider when a provider's API key is unset.
type ProviderRouter struct {
	OpenAIKey    string
	AnthropicKey string
	GeminiKey    string
	Override     Provider // optional fixed provider for unit/integration tests
}

func NewProviderRouterFromEnv() *ProviderRouter {
	return &ProviderRouter{
		OpenAIKey:    strings.TrimSpace(os.Getenv("OPENAI_API_KEY")),
		AnthropicKey: strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")),
		GeminiKey:    strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
	}
}

func (r *ProviderRouter) ConfiguredProviders() map[string]bool {
	if r == nil {
		return map[string]bool{"openai": false, "anthropic": false, "gemini": false}
	}
	return map[string]bool{
		"openai":    r.OpenAIKey != "",
		"anthropic": r.AnthropicKey != "",
		"gemini":    r.GeminiKey != "",
	}
}

func (r *ProviderRouter) HasConfiguredKey(providerName string) bool {
	if r == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(providerName)) {
	case "openai":
		return r.OpenAIKey != ""
	case "anthropic":
		return r.AnthropicKey != ""
	case "gemini":
		return r.GeminiKey != ""
	default:
		return false
	}
}

// ResolveStrictAPI resolves an optional direct LLM API adapter ONLY when a matching API key is configured.
// Consumer subscription products are never automated.
func (r *ProviderRouter) ResolveStrictAPI(providerName, modelName string) (Provider, error) {
	if r != nil && r.Override != nil {
		return r.Override, nil
	}
	p := strings.ToLower(strings.TrimSpace(providerName))
	if p == "mock" {
		return MockGroundedProvider{}, nil
	}
	if r == nil || !r.HasConfiguredKey(p) {
		return nil, fmt.Errorf("API mode for provider %q requires its API key configured in environment (or switch step back to default 'handoff' mode)", providerName)
	}
	return r.Resolve(providerName, modelName), nil
}

// CompleteRawPrompt executes a single raw prompt against an explicitly configured official LLM API.
// Used only by optional `api` mode (requires API key configured in environment).
func (r *ProviderRouter) CompleteRawPrompt(ctx context.Context, providerName, modelName, systemPrompt, userPrompt string) (string, int, int, float64, error) {
	p := strings.ToLower(strings.TrimSpace(providerName))
	if r == nil || !r.HasConfiguredKey(p) {
		return "", 0, 0, 0, fmt.Errorf("API key for %q is not configured (use interactive handoff mode instead)", providerName)
	}
	switch p {
	case "anthropic":
		m := strings.TrimSpace(modelName)
		if m == "" {
			m = "claude-3-5-sonnet-latest"
		}
		ap := &AnthropicProvider{APIKey: r.AnthropicKey, Model: m}
		text, tin, tout, err := ap.message(ctx, systemPrompt, userPrompt)
		return text, tin, tout, estimateCostUSD(tin, tout), err
	case "gemini":
		m := strings.TrimSpace(modelName)
		if m == "" {
			m = "gemini-2.0-flash"
		}
		gp := &GeminiProvider{APIKey: r.GeminiKey, Model: m}
		text, tin, tout, err := gp.generate(ctx, systemPrompt, userPrompt)
		return text, tin, tout, estimateCostUSD(tin, tout), err
	case "openai":
		m := strings.TrimSpace(modelName)
		if m == "" {
			m = "gpt-4o-mini"
		}
		text, tin, tout, err := completeOpenAIRaw(ctx, r.OpenAIKey, m, systemPrompt, userPrompt)
		return text, tin, tout, estimateCostUSD(tin, tout), err
	default:
		return "", 0, 0, 0, fmt.Errorf("unsupported API provider %q (use anthropic, openai, or gemini)", providerName)
	}
}

func completeOpenAIRaw(ctx context.Context, apiKey, model, systemPrompt, userPrompt string) (string, int, int, error) {
	body, _ := json.Marshal(map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", 0, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", 0, 0, fmt.Errorf("openai status %d", resp.StatusCode)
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
		return "", 0, 0, fmt.Errorf("empty openai response")
	}
	return res.Choices[0].Message.Content, res.Usage.PromptTokens, res.Usage.CompletionTokens, nil
}

func (r *ProviderRouter) Resolve(providerName, modelName string) Provider {
	if r != nil && r.Override != nil {
		return r.Override
	}
	if r == nil {
		return MockGroundedProvider{}
	}
	switch strings.ToLower(strings.TrimSpace(providerName)) {
	case "openai":
		if r.OpenAIKey != "" {
			m := strings.TrimSpace(modelName)
			if m == "" {
				m = "gpt-4o-mini"
			}
			return &OpenAICompatibleProvider{APIKey: r.OpenAIKey, BaseURL: "https://api.openai.com/v1", Model: m, Name: "openai"}
		}
	case "anthropic":
		if r.AnthropicKey != "" {
			m := strings.TrimSpace(modelName)
			if m == "" {
				m = "claude-3-5-sonnet-latest"
			}
			return &AnthropicProvider{APIKey: r.AnthropicKey, Model: m}
		}
	case "gemini":
		if r.GeminiKey != "" {
			m := strings.TrimSpace(modelName)
			if m == "" {
				m = "gemini-2.0-flash"
			}
			return &GeminiProvider{APIKey: r.GeminiKey, Model: m}
		}
	}
	return MockGroundedProvider{}
}

// AnthropicProvider calls the Anthropic Messages API.
type AnthropicProvider struct {
	APIKey  string
	BaseURL string
	Model   string
	Client  *http.Client
}

func (p *AnthropicProvider) GenerateResearch(ctx context.Context, topicVI, clusterSlug, systemPrompt string, sources []FetchedSource) (ResearchOutput, error) {
	var b strings.Builder
	b.WriteString("Chủ đề: " + topicVI + "\nCụm: " + clusterSlug + "\n")
	for _, s := range sources {
		b.WriteString(FrameUntrustedContent(s.URL, s.ExtractedText) + "\n")
	}
	b.WriteString(`Trả về JSON {"summary":"...","conflicts":["..."],"claims":[{"claim":"...","source_url":"..."}]}.`)
	raw, tokIn, tokOut, err := p.message(ctx, systemPrompt, b.String())
	if err != nil {
		return ResearchOutput{}, err
	}
	var parsed struct {
		Summary   string          `json:"summary"`
		Conflicts []string        `json:"conflicts"`
		Claims    []ResearchClaim `json:"claims"`
	}
	if err := json.Unmarshal([]byte(extractJSONBlock(raw)), &parsed); err != nil {
		return MockGroundedProvider{}.GenerateResearch(ctx, topicVI, clusterSlug, systemPrompt, sources)
	}
	nowStr := time.Now().UTC().Format("02/01/2006")
	outSources := make([]ResearchSource, 0, len(sources))
	for _, s := range sources {
		outSources = append(outSources, ResearchSource{URL: s.URL, Title: s.Title, AccessedAt: nowStr, Excerpt: truncateStr(s.ExtractedText, 240)})
	}
	return ResearchOutput{
		Summary: parsed.Summary, Sources: outSources, Claims: parsed.Claims, Conflicts: parsed.Conflicts,
		TokensIn: tokIn, TokensOut: tokOut, CostUSD: estimateCostUSD(tokIn, tokOut), Provider: "anthropic",
	}, nil
}

func (p *AnthropicProvider) GenerateDraft(ctx context.Context, topicVI, clusterSlug, systemPrompt string, research ResearchOutput, revisionHint string) (DraftOutput, error) {
	researchJSON, _ := json.Marshal(research)
	userPrompt := fmt.Sprintf("Chủ đề: %s\nCụm: %s\nYêu cầu sửa: %s\nBáo cáo nghiên cứu:\n%s\nTrả về JSON đúng schema bài viết tiếng Việt.", topicVI, clusterSlug, revisionHint, string(researchJSON))
	raw, tokIn, tokOut, err := p.message(ctx, systemPrompt, userPrompt)
	if err != nil {
		return DraftOutput{}, err
	}
	var out DraftOutput
	if err := json.Unmarshal([]byte(extractJSONBlock(raw)), &out); err != nil || strings.TrimSpace(out.BodyMarkdown) == "" {
		return MockGroundedProvider{}.GenerateDraft(ctx, topicVI, clusterSlug, systemPrompt, research, revisionHint)
	}
	out.TokensIn, out.TokensOut, out.CostUSD, out.Provider = tokIn, tokOut, estimateCostUSD(tokIn, tokOut), "anthropic"
	return out, nil
}

func (p *AnthropicProvider) message(ctx context.Context, systemPrompt, userPrompt string) (string, int, int, error) {
	base := p.BaseURL
	if base == "" {
		base = "https://api.anthropic.com/v1"
	}
	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 45 * time.Second}
	}
	body, _ := json.Marshal(map[string]any{
		"model":      p.Model,
		"max_tokens": 2048,
		"system":     systemPrompt,
		"messages":   []map[string]string{{"role": "user", "content": userPrompt}},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/messages", bytes.NewReader(body))
	if err != nil {
		return "", 0, 0, err
	}
	req.Header.Set("x-api-key", p.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", 0, 0, fmt.Errorf("anthropic status %d", resp.StatusCode)
	}
	var res struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", 0, 0, err
	}
	if len(res.Content) == 0 {
		return "", 0, 0, fmt.Errorf("empty anthropic content")
	}
	return res.Content[0].Text, res.Usage.InputTokens, res.Usage.OutputTokens, nil
}

// GeminiProvider calls the Google Gemini generateContent REST API.
type GeminiProvider struct {
	APIKey  string
	BaseURL string
	Model   string
	Client  *http.Client
}

func (p *GeminiProvider) GenerateResearch(ctx context.Context, topicVI, clusterSlug, systemPrompt string, sources []FetchedSource) (ResearchOutput, error) {
	var b strings.Builder
	b.WriteString("Chủ đề: " + topicVI + "\nCụm: " + clusterSlug + "\n")
	for _, s := range sources {
		b.WriteString(FrameUntrustedContent(s.URL, s.ExtractedText) + "\n")
	}
	b.WriteString(`Trả về JSON {"summary":"...","conflicts":["..."],"claims":[{"claim":"...","source_url":"..."}]}.`)
	raw, tokIn, tokOut, err := p.generate(ctx, systemPrompt, b.String())
	if err != nil {
		return ResearchOutput{}, err
	}
	var parsed struct {
		Summary   string          `json:"summary"`
		Conflicts []string        `json:"conflicts"`
		Claims    []ResearchClaim `json:"claims"`
	}
	if err := json.Unmarshal([]byte(extractJSONBlock(raw)), &parsed); err != nil {
		return MockGroundedProvider{}.GenerateResearch(ctx, topicVI, clusterSlug, systemPrompt, sources)
	}
	nowStr := time.Now().UTC().Format("02/01/2006")
	outSources := make([]ResearchSource, 0, len(sources))
	for _, s := range sources {
		outSources = append(outSources, ResearchSource{URL: s.URL, Title: s.Title, AccessedAt: nowStr, Excerpt: truncateStr(s.ExtractedText, 240)})
	}
	return ResearchOutput{
		Summary: parsed.Summary, Sources: outSources, Claims: parsed.Claims, Conflicts: parsed.Conflicts,
		TokensIn: tokIn, TokensOut: tokOut, CostUSD: estimateCostUSD(tokIn, tokOut), Provider: "gemini",
	}, nil
}

func (p *GeminiProvider) GenerateDraft(ctx context.Context, topicVI, clusterSlug, systemPrompt string, research ResearchOutput, revisionHint string) (DraftOutput, error) {
	researchJSON, _ := json.Marshal(research)
	userPrompt := fmt.Sprintf("Chủ đề: %s\nCụm: %s\nYêu cầu sửa: %s\nBáo cáo nghiên cứu:\n%s\nTrả về JSON bài viết tiếng Việt.", topicVI, clusterSlug, revisionHint, string(researchJSON))
	raw, tokIn, tokOut, err := p.generate(ctx, systemPrompt, userPrompt)
	if err != nil {
		return DraftOutput{}, err
	}
	var out DraftOutput
	if err := json.Unmarshal([]byte(extractJSONBlock(raw)), &out); err != nil || strings.TrimSpace(out.BodyMarkdown) == "" {
		return MockGroundedProvider{}.GenerateDraft(ctx, topicVI, clusterSlug, systemPrompt, research, revisionHint)
	}
	out.TokensIn, out.TokensOut, out.CostUSD, out.Provider = tokIn, tokOut, estimateCostUSD(tokIn, tokOut), "gemini"
	return out, nil
}

func (p *GeminiProvider) generate(ctx context.Context, systemPrompt, userPrompt string) (string, int, int, error) {
	base := p.BaseURL
	if base == "" {
		base = "https://generativelanguage.googleapis.com/v1beta"
	}
	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 45 * time.Second}
	}
	endpoint := fmt.Sprintf("%s/models/%s:generateContent?key=%s", strings.TrimRight(base, "/"), p.Model, p.APIKey)
	body, _ := json.Marshal(map[string]any{
		"system_instruction": map[string]any{"parts": []map[string]string{{"text": systemPrompt}}},
		"contents":           []map[string]any{{"role": "user", "parts": []map[string]string{{"text": userPrompt}}}},
		"generationConfig":   map[string]any{"responseMimeType": "application/json"},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", 0, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", 0, 0, fmt.Errorf("gemini status %d", resp.StatusCode)
	}
	var res struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", 0, 0, err
	}
	if len(res.Candidates) == 0 || len(res.Candidates[0].Content.Parts) == 0 {
		return "", 0, 0, fmt.Errorf("empty gemini response")
	}
	return res.Candidates[0].Content.Parts[0].Text, res.UsageMetadata.PromptTokenCount, res.UsageMetadata.CandidatesTokenCount, nil
}

func extractJSONBlock(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx >= 0 {
			s = s[idx+1:]
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	return strings.TrimSpace(s)
}
