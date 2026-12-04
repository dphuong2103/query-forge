package handoff_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/orca/query-forge/internal/ai"
	"github.com/orca/query-forge/internal/auth"
	"github.com/orca/query-forge/internal/db"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/discovery"
	"github.com/orca/query-forge/internal/handoff"
	"github.com/orca/query-forge/internal/httpserver"
	"github.com/orca/query-forge/internal/observability"
	"github.com/orca/query-forge/internal/pipeline"
	"github.com/orca/query-forge/internal/scoring"
	"github.com/orca/query-forge/internal/site"
)

func TestDraftMarkdownValidatorRejectsMismatchAndFabricatedURL(t *testing.T) {
	jobID := uuid.New()
	topicID := uuid.New()
	allowed := []string{"https://support.google.com/a/answer/33786"}

	// Wrong job_id + fabricated URL -> fails with 2 clear errors
	bad := fmt.Sprintf(`---
job_id: %s
topic_id: %s
slug: sua-loi-spf
title: Cách sửa lỗi SPF
direct_answer: Kiểm tra bản ghi TXT SPF duy nhất trên DNS.
scope_limitations: Tổng hợp tài liệu chính thức, không thử nghiệm phần cứng.
tags: [spf, dkim]
---

## 1. Bước kiểm tra
Kiểm tra DNS TXT.

## Claims-to-Sources
| Claim | Source URL |
|---|---|
| Giới hạn 10 DNS lookup | https://fabricated.example.com/nope |
`, uuid.NewString(), topicID.String())

	if _, err := handoff.ParseAndValidateDraftMarkdown(jobID, topicID, allowed, bad); err == nil {
		t.Fatal("expected validation error for mismatched job_id and fabricated URL")
	} else if !strings.Contains(err.Error(), "job_id") || !strings.Contains(err.Error(), "fabricated.example.com") {
		t.Fatalf("expected both job_id and fabricated URL errors, got: %v", err)
	}

	// Valid document passes and strips Claims-to-Sources from body
	good := fmt.Sprintf(`---
job_id: %s
topic_id: %s
slug: sua-loi-spf-google-workspace
title: Cách sửa lỗi SPF Google Workspace
meta_title: Sửa lỗi SPF Google Workspace
meta_description: Hướng dẫn xử lý lỗi SPF theo tài liệu Google Workspace.
direct_answer: Để khắc phục lỗi SPF trên Google Workspace, đảm bảo tên miền chỉ có một bản ghi TXT SPF hợp lệ.
scope_limitations: Hướng dẫn tổng hợp tài liệu chính thức của Google Workspace, không thử nghiệm thiết bị vật lý.
tags: [spf, google-workspace]
---

## 1. Kiểm tra bản ghi TXT hiện tại
Truy cập trang quản trị DNS và kiểm tra xem có nhiều hơn một bản ghi v=spf1 hay không.

## 2. Gộp bản ghi SPF chuẩn xác
Sử dụng đúng một bản ghi TXT với giá trị v=spf1 include:_spf.google.com ~all theo khuyến nghị chính thức của Google Workspace để đảm bảo thư không bị từ chối hoặc rơi vào mục spam của người nhận.

## Claims-to-Sources
| Claim | Source URL |
|---|---|
| Chỉ cấu hình 1 bản ghi SPF TXT duy nhất | https://support.google.com/a/answer/33786 |
`, jobID.String(), topicID.String())

	parsed, err := handoff.ParseAndValidateDraftMarkdown(jobID, topicID, allowed, good)
	if err != nil {
		t.Fatalf("expected valid draft markdown to pass, got: %v", err)
	}
	if strings.Contains(parsed.BodyMarkdown, "Claims-to-Sources") {
		t.Fatal("expected Claims-to-Sources table to be stripped from reader-facing body")
	}
	if len(parsed.CitedURLs) != 1 || parsed.CitedURLs[0] != allowed[0] {
		t.Fatalf("unexpected cited URLs: %+v", parsed.CitedURLs)
	}
}

func TestStrictAPIModeRequiresAPIKey(t *testing.T) {
	router := &ai.ProviderRouter{} // no keys configured
	if _, err := router.ResolveStrictAPI("anthropic", "claude-3-5-sonnet-latest"); err == nil {
		t.Fatal("expected error when API mode requested without ANTHROPIC_API_KEY")
	}
	if _, err := router.ResolveStrictAPI("openai", "gpt-4o-mini"); err == nil {
		t.Fatal("expected error when API mode requested without OPENAI_API_KEY")
	}
	if _, err := router.ResolveStrictAPI("gemini", "gemini-2.0-flash"); err == nil {
		t.Fatal("expected error when API mode requested without GEMINI_API_KEY")
	}
}

func TestExtractJobIDFromJSONAndFrontmatter(t *testing.T) {
	id := uuid.New()
	got, err := handoff.ExtractJobID(fmt.Sprintf(`{"job_id":"%s","items":[]}`, id.String()))
	if err != nil || got != id {
		t.Fatalf("ExtractJobID JSON failed: got=%v err=%v", got, err)
	}
	gotMD, err := handoff.ExtractJobID(fmt.Sprintf("---\njob_id: %s\ntitle: Test\n---\n\n## Body\n", id.String()))
	if err != nil || gotMD != id {
		t.Fatalf("ExtractJobID YAML front-matter failed: got=%v err=%v", gotMD, err)
	}
}

func TestEndToEndZeroAPIKeyHandoffPipelineIntegration(t *testing.T) {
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
	zeroKeyRouter := &ai.ProviderRouter{} // strictly ZERO LLM API keys!

	authSvc := auth.NewService(queries, "qf_admin_session", false, time.Hour, logger)
	siteHandler := site.NewHandler(queries)
	discSvc := discovery.NewService(pool, queries, nil, scoring.MockSERPProvider{}, logger)
	pipeSvc := pipeline.NewService(pool, queries, nil, ai.NewSafeFetcher(), nil, logger)
	handoffSvc := handoff.NewService(pool, queries, ai.NewSafeFetcher(), zeroKeyRouter, logger)
	pipeSvc.SetHandoffCreator(handoffSvc)

	router := httpserver.NewRouter(httpserver.Dependencies{
		Logger:           logger,
		DB:               pool,
		AuthService:      authSvc,
		SiteHandler:      siteHandler,
		DiscoveryService: discSvc,
		PipelineService:  pipeSvc,
		HandoffService:   handoffSvc,
	})

	email := "handoff-itest-" + uuid.NewString()[:8] + "@hoidungcho.com"
	pw := "itest-password-1234"
	hash, _ := auth.HashPassword(pw)
	adminUser, err := queries.UpsertAdminUser(ctx, sqlc.UpsertAdminUserParams{
		Email: email, DisplayName: "Handoff Reviewer", Role: "admin", PasswordHash: hash, IsActive: true,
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

	// Create 2 manual topics for batch testing.
	suffix := uuid.NewString()[:6]
	q1 := "Lỗi SPF Google Workspace bị vào spam " + suffix
	q2 := "Cách thiết lập DKIM Cloudflare cho email tên miền riêng " + suffix
	createTopic := func(q string) (sqlc.Topic, sqlc.RawItem) {
		b, _ := json.Marshal(map[string]any{"question": q})
		req := httptest.NewRequest(http.MethodPost, "/api/admin/sources/manual", bytes.NewReader(b))
		req.AddCookie(cookie)
		r := httptest.NewRecorder()
		router.ServeHTTP(r, req)
		var resp struct {
			Topic   sqlc.Topic   `json:"topic"`
			RawItem sqlc.RawItem `json:"raw_item"`
		}
		_ = json.Unmarshal(r.Body.Bytes(), &resp)
		return resp.Topic, resp.RawItem
	}
	t1, raw1 := createTopic(q1)
	t2, raw2 := createTopic(q2)
	var createdJobIDs []uuid.UUID
	t.Cleanup(func() {
		for _, jid := range createdJobIDs {
			_, _ = pool.Exec(context.Background(), "DELETE FROM llm_handoff_jobs WHERE id = $1", jid)
		}
		_, _ = pool.Exec(context.Background(), "DELETE FROM articles WHERE topic_id = ANY($1)", []uuid.UUID{t1.ID, t2.ID})
		_, _ = pool.Exec(context.Background(), "DELETE FROM topics WHERE id = ANY($1)", []uuid.UUID{t1.ID, t2.ID})
		_, _ = pool.Exec(context.Background(), "DELETE FROM raw_items WHERE id = ANY($1)", []uuid.UUID{raw1.ID, raw2.ID})
		_, _ = pool.Exec(context.Background(), "DELETE FROM serp_cache WHERE canonical_query = ANY($1)", []string{scoring.NormalizeQueryKey(q1), scoring.NormalizeQueryKey(q2)})
	})

	// 1. Batch query_mapping handoff (2 items in 1 pack) + .md download + import
	qmBody, _ := json.Marshal(map[string]any{
		"step":       "query_mapping",
		"entity_ids": []string{t1.ID.String(), t2.ID.String()},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/handoff/jobs", bytes.NewReader(qmBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create query_mapping handoff failed: %d %s", rec.Code, rec.Body.String())
	}
	var qmJobResp struct {
		Job sqlc.LlmHandoffJob `json:"job"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &qmJobResp)
	createdJobIDs = append(createdJobIDs, qmJobResp.Job.ID)
	if qmJobResp.Job.ItemCount != 2 || !strings.Contains(qmJobResp.Job.PromptPackMarkdown, qmJobResp.Job.ID.String()) {
		t.Fatalf("expected batch item_count=2 with embedded job_id")
	}

	// Download .md
	req = httptest.NewRequest(http.MethodGet, "/api/admin/handoff/jobs/"+qmJobResp.Job.ID.String()+"/download", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Disposition"), ".md") {
		t.Fatalf("download .md failed: status=%d cd=%s", rec.Code, rec.Header().Get("Content-Disposition"))
	}

	// Import batch query_mapping JSON
	qmPaste, _ := json.Marshal(map[string]any{
		"job_id": qmJobResp.Job.ID.String(),
		"items": []map[string]any{
			{"topic_id": t1.ID.String(), "canonical_query_vi": "sửa lỗi spf google workspace bị vào spam " + suffix, "search_intent": "troubleshooting", "cluster_slug": "email-workspace"},
			{"topic_id": t2.ID.String(), "canonical_query_vi": "cấu hình dkim cloudflare cho email tên miền " + suffix, "search_intent": "configuration", "cluster_slug": "email-workspace"},
		},
	})
	impReqBody, _ := json.Marshal(map[string]string{"pasted_output": string(qmPaste)})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/handoff/jobs/"+qmJobResp.Job.ID.String()+"/import", bytes.NewReader(impReqBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("import query_mapping failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Batch scoring_classifiers handoff (2 items) -> preserves [AI Est] provenance
	scBody, _ := json.Marshal(map[string]any{
		"step":       "scoring_classifiers",
		"entity_ids": []string{t1.ID.String(), t2.ID.String()},
	})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/handoff/jobs", bytes.NewReader(scBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var scJobResp struct {
		Job sqlc.LlmHandoffJob `json:"job"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &scJobResp)
	createdJobIDs = append(createdJobIDs, scJobResp.Job.ID)

	scPaste, _ := json.Marshal(map[string]any{
		"job_id": scJobResp.Job.ID.String(),
		"items": []map[string]any{
			{"topic_id": t1.ID.String(), "vn_serp_gap_ai_est": 9, "competition_aio_ai_est": 5, "official_value_add_ai_est": 7, "vn_monetization_ai_est": 9, "reviewer_effort_ai_est": 5, "monetization_note": "Google Workspace affiliate", "rationale": "Thiếu hướng dẫn DNS thực tế"},
			{"topic_id": t2.ID.String(), "vn_serp_gap_ai_est": 8, "competition_aio_ai_est": 4, "official_value_add_ai_est": 6, "vn_monetization_ai_est": 8, "reviewer_effort_ai_est": 5, "monetization_note": "Cloudflare / Zoho Mail", "rationale": "Ít bị AI Overview nuốt"},
		},
	})
	impReqBody, _ = json.Marshal(map[string]string{"pasted_output": string(scPaste)})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/handoff/jobs/"+scJobResp.Job.ID.String()+"/import", bytes.NewReader(impReqBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("import scoring_classifiers failed: %d %s", rec.Code, rec.Body.String())
	}
	updatedAn, _ := queries.GetSEOAnalysisByTopicID(ctx, t1.ID)
	if !strings.Contains(string(updatedAn.BreakdownJson), "[AI Est") {
		t.Fatalf("expected [AI Est] provenance label preserved in breakdown_json, got: %s", string(updatedAn.BreakdownJson))
	}

	// 3. Approve t1 -> POST /api/admin/topics/{id}/research in default handoff mode creates a research handoff job!
	req = httptest.NewRequest(http.MethodPost, "/api/admin/topics/"+t1.ID.String()+"/approve", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	req = httptest.NewRequest(http.MethodPost, "/api/admin/topics/"+t1.ID.String()+"/research", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating research handoff job in default handoff mode, got %d %s", rec.Code, rec.Body.String())
	}
	var resHandoff struct {
		Mode       string             `json:"mode"`
		HandoffJob sqlc.LlmHandoffJob `json:"handoff_job"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resHandoff)
	createdJobIDs = append(createdJobIDs, resHandoff.HandoffJob.ID)
	if resHandoff.Mode != "handoff" || len(resHandoff.HandoffJob.AllowedSourceUrls) == 0 {
		t.Fatalf("unexpected research handoff job: mode=%s allowed=%v", resHandoff.Mode, resHandoff.HandoffJob.AllowedSourceUrls)
	}
	allowedURL := resHandoff.HandoffJob.AllowedSourceUrls[0]

	// Reject fabricated URL in research import -> 422
	badResPaste, _ := json.Marshal(map[string]any{
		"job_id":   resHandoff.HandoffJob.ID.String(),
		"topic_id": t1.ID.String(),
		"summary":  "Tóm tắt",
		"claims":   []map[string]string{{"claim": "Fake", "source_url": "https://fake.example.com/bad"}},
	})
	impReqBody, _ = json.Marshal(map[string]string{"pasted_output": string(badResPaste)})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/handoff/jobs/"+resHandoff.HandoffJob.ID.String()+"/import", bytes.NewReader(impReqBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on fabricated research URL, got %d %s", rec.Code, rec.Body.String())
	}

	// Valid research import -> 200
	goodResPaste, _ := json.Marshal(map[string]any{
		"job_id":    resHandoff.HandoffJob.ID.String(),
		"topic_id":  t1.ID.String(),
		"summary":   "Kiểm chứng cấu hình SPF cho Google Workspace từ tài liệu chính thức.",
		"claims":    []map[string]string{{"claim": "Mỗi tên miền chỉ có tối đa 1 bản ghi SPF TXT.", "source_url": allowedURL}},
		"conflicts": []string{"Thời gian lan truyền DNS phụ thuộc vào nhà cung cấp tên miền."},
	})
	impReqBody, _ = json.Marshal(map[string]string{"pasted_output": string(goodResPaste)})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/handoff/jobs/"+resHandoff.HandoffJob.ID.String()+"/import", bytes.NewReader(impReqBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid research import failed: %d %s", rec.Code, rec.Body.String())
	}

	// 4. Draft handoff job -> import valid YAML front-matter + Claims-to-Sources -> creates article in human review queue
	req = httptest.NewRequest(http.MethodPost, "/api/admin/topics/"+t1.ID.String()+"/draft", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating draft handoff job, got %d %s", rec.Code, rec.Body.String())
	}
	var draftHandoff struct {
		HandoffJob sqlc.LlmHandoffJob `json:"handoff_job"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &draftHandoff)
	createdJobIDs = append(createdJobIDs, draftHandoff.HandoffJob.ID)

	goodDraftMD := fmt.Sprintf(`---
job_id: %s
topic_id: %s
slug: sua-loi-spf-google-workspace-handoff-%s
title: Cách sửa lỗi SPF Google Workspace không bị vào spam
meta_title: Sửa lỗi SPF Google Workspace
meta_description: Hướng dẫn kiểm tra và cấu hình bản ghi SPF TXT chuẩn theo tài liệu Google Workspace.
direct_answer: Để khắc phục lỗi email gửi từ Google Workspace bị đánh dấu spam do SPF, bạn cần đảm bảo tên miền chỉ tồn tại duy nhất một bản ghi TXT SPF chứa include:_spf.google.com và không vượt quá giới hạn 10 DNS lookup.
scope_limitations: Bài viết tổng hợp hướng dẫn từ tài liệu kỹ thuật chính thức của Google Workspace, không bao gồm thử nghiệm phần cứng hay dịch vụ quản trị hệ thống trực tiếp.
tags: [spf, dkim, google-workspace]
---

## 1. Kiểm tra bản ghi TXT SPF hiện có trên DNS

Đăng nhập bảng điều khiển DNS tên miền và rà soát toàn bộ các bản ghi TXT bắt đầu bằng chuỗi v=spf1. Nếu hệ thống đang có từ hai bản ghi SPF trở lên, máy chủ nhận thư như Gmail sẽ trả về lỗi PermError và tự động chuyển thư vào thư mục Spam. Đây là lỗi phổ biến nhất khi doanh nghiệp vừa dùng Google Workspace vừa kết nối thêm dịch vụ gửi email marketing hoặc máy chủ gửi thư từ website WordPress.

## 2. Gộp thành một bản ghi SPF TXT hợp lệ và xác minh

Gộp tất cả các cơ chế include vào chung một bản ghi TXT duy nhất theo mẫu chuẩn v=spf1 include:_spf.google.com ~all, sau đó chờ thời gian cập nhật DNS theo giá trị TTL đã cấu hình. Tiếp theo gửi thư kiểm tra tới một hộp thư Gmail cá nhân và mở mục Hiển thị thư gốc để xác nhận trạng thái SPF đã chuyển sang PASS hoàn chỉnh trước khi gửi chiến dịch email cho khách hàng.

## Claims-to-Sources

| Claim | Source URL |
|---|---|
| Chỉ cấu hình một bản ghi SPF TXT hợp lệ trên DNS tên miền | %s |
`, draftHandoff.HandoffJob.ID.String(), t1.ID.String(), suffix, allowedURL)

	impReqBody, _ = json.Marshal(map[string]string{"pasted_output": goodDraftMD})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/handoff/jobs/"+draftHandoff.HandoffJob.ID.String()+"/import", bytes.NewReader(impReqBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid draft handoff import failed: %d %s", rec.Code, rec.Body.String())
	}
	var draftImp struct {
		Summary map[string]any `json:"summary"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &draftImp)
	artIDStr, _ := draftImp.Summary["article_id"].(string)
	if draftImp.Summary["article_status"] != "reviewing" {
		t.Fatalf("expected imported draft in 'reviewing' human review queue, got: %+v", draftImp.Summary)
	}

	// 5. QA handoff job -> records handoff_ai review while keeping article in reviewing (does NOT bypass human checklist)
	qaJobBody, _ := json.Marshal(map[string]any{"step": "qa", "entity_ids": []string{artIDStr}})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/handoff/jobs", bytes.NewReader(qaJobBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var qaJobResp struct {
		Job sqlc.LlmHandoffJob `json:"job"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &qaJobResp)
	createdJobIDs = append(createdJobIDs, qaJobResp.Job.ID)

	qaPaste, _ := json.Marshal(map[string]any{
		"job_id":           qaJobResp.Job.ID.String(),
		"article_id":       artIDStr,
		"passed":           true,
		"quality_score":    94,
		"findings":         []string{},
		"revision_request": "",
	})
	impReqBody, _ = json.Marshal(map[string]string{"pasted_output": string(qaPaste)})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/handoff/jobs/"+qaJobResp.Job.ID.String()+"/import", bytes.NewReader(impReqBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("qa handoff import failed: %d %s", rec.Code, rec.Body.String())
	}
	artUUID, _ := uuid.Parse(artIDStr)
	artRow, _ := queries.GetArticleByID(ctx, artUUID)
	if artRow.Status != "reviewing" {
		t.Fatalf("expected article to remain in reviewing until human 4-item checklist is completed, got %s", artRow.Status)
	}
}

func TestResearchValidatorAllowsOfficialWebSourcesAndBlocksForums(t *testing.T) {
	jobID := uuid.New()
	topicID := uuid.New()

	// Official web-discovered sources pass even if not in pre-fetched list
	goodJSON := fmt.Sprintf(`{
		"job_id": "%s",
		"topic_id": "%s",
		"summary": "RFC 7208 giới hạn gói UDP DNS ở 512 byte và chuỗi TXT đơn tối đa 255 ký tự.",
		"sources": [
			{"url": "https://datatracker.ietf.org/doc/html/rfc7208", "title": "RFC 7208 SPF", "excerpt": "SPF DNS limits"},
			{"url": "https://support.google.com/a/answer/10684623", "title": "Google SPF limits", "excerpt": "255 char TXT limit"}
		],
		"claims": [
			{"claim": "Bản ghi SPF cần dưới 10 DNS lookup theo RFC 7208.", "source_url": "https://datatracker.ietf.org/doc/html/rfc7208"},
			{"claim": "Mỗi chuỗi TXT có giới hạn 255 ký tự.", "source_url": "https://support.google.com/a/answer/10684623"}
		],
		"conflicts": []
	}`, jobID.String(), topicID.String())

	parsed, err := handoff.ParseAndValidateResearch(jobID, topicID, nil, goodJSON)
	if err != nil {
		t.Fatalf("expected official web-discovered sources to pass, got: %v", err)
	}
	if len(parsed.Sources) != 2 || len(parsed.Claims) != 2 {
		t.Fatalf("unexpected counts: sources=%d claims=%d", len(parsed.Sources), len(parsed.Claims))
	}

	// Forum/social URLs must be rejected
	badJSON := fmt.Sprintf(`{
		"job_id": "%s",
		"topic_id": "%s",
		"summary": "Nguồn từ Reddit",
		"sources": [{"url": "https://www.reddit.com/r/sysadmin/comments/123", "title": "Reddit post", "excerpt": "..."}],
		"claims": [{"claim": "Nên làm vậy", "source_url": "https://www.reddit.com/r/sysadmin/comments/123"}],
		"conflicts": []
	}`, jobID.String(), topicID.String())

	if _, err := handoff.ParseAndValidateResearch(jobID, topicID, nil, badJSON); err == nil {
		t.Fatal("expected reddit.com source to be rejected")
	}
}

func TestNeedsAttentionStatusEscalation(t *testing.T) {
	jobID := uuid.New()
	topicID := uuid.New()

	researchInsufficient := fmt.Sprintf(`{
		"job_id": "%s",
		"topic_id": "%s",
		"status": "insufficient_data",
		"reason": "Không tìm thấy tài liệu chính thức mới nào về giới hạn UDP SPF",
		"suggested_action": "Thử đổi chủ đề sang cấu hình SPF cơ bản cho Google Workspace"
	}`, jobID.String(), topicID.String())

	_, err := handoff.ParseAndValidateResearch(jobID, topicID, nil, researchInsufficient)
	var naErr *handoff.NeedsAttentionError
	if !errors.As(err, &naErr) {
		t.Fatalf("expected NeedsAttentionError for research insufficient_data, got: %v", err)
	}
	if naErr.Status != "insufficient_data" || !strings.Contains(naErr.Error(), "Gợi ý:") {
		t.Fatalf("unexpected NeedsAttentionError: %+v", naErr)
	}

	_, err = handoff.ParseAndValidateDraftMarkdown(jobID, topicID, nil, researchInsufficient)
	if !errors.As(err, &naErr) {
		t.Fatalf("expected NeedsAttentionError for draft JSON escalation, got: %v", err)
	}
}

func TestParseAndValidateQAFlexibleFindings(t *testing.T) {
	jobID := uuid.New()
	articleID := uuid.New()

	raw := fmt.Sprintf(`{
		"job_id": "%s",
		"article_id": "%s",
		"status": "ok",
		"passed": true,
		"quality_score": 92,
		"findings": [
			"Thiếu 1 chú thích nhỏ",
			{
				"severity": "minor",
				"type": "citation_completeness",
				"description": "Cần bổ sung nguồn How to Contact Etsy Support."
			}
		],
		"revision_request": ""
	}`, jobID.String(), articleID.String())

	got, err := handoff.ParseAndValidateQA(jobID, articleID, raw)
	if err != nil {
		t.Fatalf("expected flexible findings to parse cleanly, got: %v", err)
	}
	if len(got.Findings) != 2 {
		t.Fatalf("expected 2 findings, got %d: %#v", len(got.Findings), got.Findings)
	}
	if got.Findings[0] != "Thiếu 1 chú thích nhỏ" {
		t.Fatalf("unexpected finding[0]: %q", got.Findings[0])
	}
	if !strings.Contains(got.Findings[1], "[minor · citation_completeness]") || !strings.Contains(got.Findings[1], "Etsy Support") {
		t.Fatalf("unexpected finding[1]: %q", got.Findings[1])
	}
}
