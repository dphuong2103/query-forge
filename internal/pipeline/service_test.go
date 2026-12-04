package pipeline_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/orca/query-forge/internal/ai"
	"github.com/orca/query-forge/internal/auth"
	"github.com/orca/query-forge/internal/db"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/discovery"
	"github.com/orca/query-forge/internal/httpserver"
	"github.com/orca/query-forge/internal/observability"
	"github.com/orca/query-forge/internal/pipeline"
	"github.com/orca/query-forge/internal/scoring"
	"github.com/orca/query-forge/internal/site"
)

type spyProvider struct {
	researchCalls atomic.Int32
	draftCalls    atomic.Int32
	badCitations  bool
	inner         ai.MockGroundedProvider
}

func (s *spyProvider) GenerateResearch(ctx context.Context, topicVI, clusterSlug, sysPrompt string, sources []ai.FetchedSource) (ai.ResearchOutput, error) {
	s.researchCalls.Add(1)
	return s.inner.GenerateResearch(ctx, topicVI, clusterSlug, sysPrompt, sources)
}

func (s *spyProvider) GenerateDraft(ctx context.Context, topicVI, clusterSlug, sysPrompt string, research ai.ResearchOutput, revisionHint string) (ai.DraftOutput, error) {
	s.draftCalls.Add(1)
	out, err := s.inner.GenerateDraft(ctx, topicVI, clusterSlug, sysPrompt, research, revisionHint)
	if s.badCitations {
		out.References = []ai.ReferenceItem{{Title: "Fake", URL: "https://fabricated.example.com/nope", AccessedAt: "04/12/2026"}}
	}
	return out, err
}

func TestDeterministicQACatchesFabricatedCitationAndFakeTesting(t *testing.T) {
	sources := []ai.ResearchSource{{URL: "https://support.google.com/a/answer/33786", Title: "Google"}}
	qa := pipeline.RunDeterministicQA(
		"Để xử lý lỗi SPF hãy kiểm tra bản ghi TXT duy nhất theo hướng dẫn chính thức của Google Workspace.",
		"Phạm vi: hướng dẫn tổng hợp từ tài liệu chính thức, không thử nghiệm phần cứng.",
		"## 1. Bước một\nChúng tôi đã thử nghiệm trực tiếp 30 ngày sản phẩm này.\n## 2. Bước hai\nNội dung chi tiết hướng dẫn người dùng cấu hình chuẩn xác theo tài liệu chính thức để tránh bị đưa vào thư mục spam khi gửi email tên miền riêng.",
		[]ai.ReferenceItem{{URL: "https://fabricated.example.com/fake", Title: "Fake"}},
		sources,
	)
	if qa.Passed {
		t.Fatal("expected deterministic QA to fail")
	}
	if qa.Checks.CitationsVerified {
		t.Fatal("expected CitationsVerified=false for fabricated URL")
	}
	if qa.Checks.NoFakeTestingOK {
		t.Fatal("expected NoFakeTestingOK=false for fake physical testing claim")
	}
}

func TestResearchDraftQAAndHumanApprovalIntegration(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.OpenPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)

	queries := sqlc.New(pool)
	logger := observability.NewLogger("error", nil)
	spy := &spyProvider{}

	authSvc := auth.NewService(queries, "qf_admin_session", false, time.Hour, logger)
	siteHandler := site.NewHandler(queries)
	discSvc := discovery.NewService(pool, queries, nil, scoring.MockSERPProvider{}, logger)
	pipeSvc := pipeline.NewService(pool, queries, nil, ai.NewSafeFetcher(), spy, logger)

	router := httpserver.NewRouter(httpserver.Dependencies{
		Logger:           logger,
		DB:               pool,
		AuthService:      authSvc,
		SiteHandler:      siteHandler,
		DiscoveryService: discSvc,
		PipelineService:  pipeSvc,
	})

	email := "pipe-itest-" + uuid.NewString()[:8] + "@hoidungcho.com"
	pw := "itest-password-1234"
	hash, _ := auth.HashPassword(pw)
	adminUser, err := queries.UpsertAdminUser(ctx, sqlc.UpsertAdminUserParams{
		Email: email, DisplayName: "Pipe Reviewer", Role: "admin", PasswordHash: hash, IsActive: true,
	})
	if err != nil {
		t.Fatalf("upsert admin: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM admin_users WHERE id = $1", adminUser.ID)
	})

	loginBody, _ := json.Marshal(map[string]string{"email": email, "password": pw})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/admin/auth/login", bytes.NewReader(loginBody)))
	cookie := rec.Result().Cookies()[0]

	// Create manual topic (status=analyzed, NOT approved yet).
	suffix := uuid.NewString()[:6]
	qText := "Sửa lỗi WordPress Error establishing a database connection Nginx " + suffix
	body, _ := json.Marshal(map[string]any{"question": qText})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/sources/manual", bytes.NewReader(body))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var subResp struct {
		Topic   sqlc.Topic   `json:"topic"`
		RawItem sqlc.RawItem `json:"raw_item"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &subResp)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM articles WHERE topic_id = $1", subResp.Topic.ID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM topics WHERE id = $1", subResp.Topic.ID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM raw_items WHERE id = $1", subResp.RawItem.ID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM serp_cache WHERE canonical_query = $1", scoring.NormalizeQueryKey(qText))
	})

	// 1. Research on unapproved topic -> 409
	req = httptest.NewRequest(http.MethodPost, "/api/admin/topics/"+subResp.Topic.ID.String()+"/research", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on unapproved topic research, got %d", rec.Code)
	}

	// Approve topic.
	req = httptest.NewRequest(http.MethodPost, "/api/admin/topics/"+subResp.Topic.ID.String()+"/approve", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve topic failed: %d", rec.Code)
	}

	// 2. Research -> succeeds once; Draft reuses persisted research (researchCalls stays 1).
	req = httptest.NewRequest(http.MethodPost, "/api/admin/topics/"+subResp.Topic.ID.String()+"/research", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("research failed: %d %s", rec.Code, rec.Body.String())
	}
	if spy.researchCalls.Load() != 1 {
		t.Fatalf("expected 1 research call, got %d", spy.researchCalls.Load())
	}

	req = httptest.NewRequest(http.MethodPost, "/api/admin/topics/"+subResp.Topic.ID.String()+"/draft", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("draft failed: %d %s", rec.Code, rec.Body.String())
	}
	if spy.researchCalls.Load() != 1 {
		t.Fatalf("expected draft to reuse persisted research report (1 call), got %d", spy.researchCalls.Load())
	}
	var draftResp struct {
		Article sqlc.Article `json:"article"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &draftResp)
	if draftResp.Article.Status != "reviewing" {
		t.Fatalf("expected article status reviewing, got %s", draftResp.Article.Status)
	}

	// 3. Incomplete human checklist -> 400
	badApprove, _ := json.Marshal(map[string]any{
		"checklist": map[string]bool{
			"sources_verified":   true,
			"no_fake_testing":    true,
			"natural_vietnamese": false,
			"scope_verified":     true,
		},
		"reviewer_minutes": 12,
	})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/articles/"+draftResp.Article.ID.String()+"/approve", bytes.NewReader(badApprove))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on incomplete human checklist, got %d", rec.Code)
	}

	// 4. Complete human checklist -> ready_to_publish
	goodApprove, _ := json.Marshal(map[string]any{
		"checklist": map[string]bool{
			"sources_verified":   true,
			"no_fake_testing":    true,
			"natural_vietnamese": true,
			"scope_verified":     true,
		},
		"reviewer_minutes": 14,
	})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/articles/"+draftResp.Article.ID.String()+"/approve", bytes.NewReader(goodApprove))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve article failed: %d %s", rec.Code, rec.Body.String())
	}
	var appResp struct {
		Article sqlc.Article `json:"article"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &appResp)
	if appResp.Article.Status != "ready_to_publish" {
		t.Fatalf("expected ready_to_publish, got %s", appResp.Article.Status)
	}

	// 5. Verify max-2 auto-revisions cap escalates failing drafts to needs_revision (3 total attempts: 0, 1, 2).
	spy.badCitations = true
	spy.draftCalls.Store(0)
	req = httptest.NewRequest(http.MethodPost, "/api/admin/topics/"+subResp.Topic.ID.String()+"/draft", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("failing-qa draft call returned %d: %s", rec.Code, rec.Body.String())
	}
	var failedResp struct {
		Article sqlc.Article `json:"article"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &failedResp)
	if failedResp.Article.Status != "needs_revision" || spy.draftCalls.Load() != 3 {
		t.Fatalf("expected needs_revision after 3 attempts (initial + 2 auto-revisions), got status=%s calls=%d",
			failedResp.Article.Status, spy.draftCalls.Load())
	}

	// 6. Verify POST /api/admin/prompts creates and activates a new prompt version, deactivating prior active version.
	promptBody, _ := json.Marshal(map[string]any{
		"stage":          "research",
		"model_provider": "anthropic",
		"model_name":     "claude-3-5-sonnet-latest",
		"system_prompt":  "Kiểm chứng tuyệt đối từ tài liệu chính thức.",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/prompts", bytes.NewReader(promptBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create prompt failed: %d %s", rec.Code, rec.Body.String())
	}
	var promptResp struct {
		Prompt sqlc.PromptVersion `json:"prompt"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &promptResp)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM prompt_versions WHERE id = $1", promptResp.Prompt.ID)
		_, _ = pool.Exec(context.Background(), "UPDATE prompt_versions SET is_active = true WHERE stage = 'research' AND version = 1")
	})
	if !promptResp.Prompt.IsActive || promptResp.Prompt.ModelProvider != "anthropic" || promptResp.Prompt.Version < 2 {
		t.Fatalf("unexpected created prompt: %+v", promptResp.Prompt)
	}
}
