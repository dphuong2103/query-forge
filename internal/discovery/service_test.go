package discovery_test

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
	"github.com/orca/query-forge/internal/auth"
	"github.com/orca/query-forge/internal/db"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/discovery"
	"github.com/orca/query-forge/internal/httpserver"
	"github.com/orca/query-forge/internal/observability"
	"github.com/orca/query-forge/internal/scoring"
	"github.com/orca/query-forge/internal/site"
)

type countingSERPProvider struct {
	calls atomic.Int32
	inner scoring.MockSERPProvider
}

func (c *countingSERPProvider) FetchVN(ctx context.Context, q string) (scoring.SERPResponse, error) {
	c.calls.Add(1)
	return c.inner.FetchVN(ctx, q)
}

func TestDiscoveryScoringApprovalAndGuardrailsIntegration(t *testing.T) {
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
	serpCounter := &countingSERPProvider{}
	authSvc := auth.NewService(queries, "qf_admin_session", false, time.Hour, logger)
	siteHandler := site.NewHandler(queries)
	discSvc := discovery.NewService(pool, queries, nil, serpCounter, logger)

	router := httpserver.NewRouter(httpserver.Dependencies{
		Logger:           logger,
		DB:               pool,
		AuthService:      authSvc,
		SiteHandler:      siteHandler,
		DiscoveryService: discSvc,
	})

	// Bootstrap temp admin and log in.
	email := "disc-itest-" + uuid.NewString()[:8] + "@hoidungcho.com"
	pw := "itest-password-1234"
	hash, _ := auth.HashPassword(pw)
	adminUser, err := queries.UpsertAdminUser(ctx, sqlc.UpsertAdminUserParams{
		Email: email, DisplayName: "Disc Test", Role: "admin", PasswordHash: hash, IsActive: true,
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
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed: %d", rec.Code)
	}
	cookie := rec.Result().Cookies()[0]

	// 1. Enabling Reddit without commercial license confirmation -> 400
	siteRow, err := queries.GetSiteBySlug(ctx, site.DefaultSiteSlug)
	if err != nil {
		t.Fatalf("get default site: %v", err)
	}
	redditSrc, err := queries.GetSourceBySiteAndPlatform(ctx, sqlc.GetSourceBySiteAndPlatformParams{
		SiteID: siteRow.ID, Platform: "reddit",
	})
	if err != nil {
		t.Fatalf("get reddit source: %v", err)
	}
	enableReddit, _ := json.Marshal(map[string]any{"is_enabled": true})
	req := httptest.NewRequest(http.MethodPatch, "/api/admin/sources/"+redditSrc.ID.String(), bytes.NewReader(enableReddit))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 enabling unlicensed Reddit, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Manual submit YMYL question -> auto-rejected with ZERO SERP calls -> approve returns 409
	ymylBody, _ := json.Marshal(map[string]any{
		"question": "Cách khai báo thuế thu nhập cá nhân khi nhận tiền Stripe " + uuid.NewString()[:6],
	})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/sources/manual", bytes.NewReader(ymylBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("manual YMYL submit failed: %d %s", rec.Code, rec.Body.String())
	}
	if serpCounter.calls.Load() != 0 {
		t.Fatalf("expected 0 SERP calls for YMYL topic, got %d", serpCounter.calls.Load())
	}
	var ymylResp struct {
		Topic   sqlc.Topic   `json:"topic"`
		RawItem sqlc.RawItem `json:"raw_item"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ymylResp)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM topics WHERE id = $1", ymylResp.Topic.ID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM raw_items WHERE id = $1", ymylResp.RawItem.ID)
	})
	if ymylResp.Topic.Status != "rejected" {
		t.Fatalf("expected YMYL topic auto-rejected, got %s", ymylResp.Topic.Status)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/admin/topics/"+ymylResp.Topic.ID.String()+"/approve", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 approving YMYL topic, got %d", rec.Code)
	}

	// 3. Manual submit valid tech question -> SERP called once, second submit hits cache
	uniqueSuffix := uuid.NewString()[:6]
	q1 := "Email tên miền riêng bị vào Spam Gmail cách cấu hình SPF DKIM DMARC " + uniqueSuffix
	body1, _ := json.Marshal(map[string]any{"question": q1})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/sources/manual", bytes.NewReader(body1))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("manual valid submit failed: %d %s", rec.Code, rec.Body.String())
	}
	var resp1 struct {
		Topic   sqlc.Topic   `json:"topic"`
		RawItem sqlc.RawItem `json:"raw_item"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp1)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM topics WHERE id = $1", resp1.Topic.ID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM raw_items WHERE id = $1", resp1.RawItem.ID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM serp_cache WHERE canonical_query = $1", scoring.NormalizeQueryKey(q1))
	})
	if serpCounter.calls.Load() != 1 {
		t.Fatalf("expected 1 SERP call, got %d", serpCounter.calls.Load())
	}

	// Re-analyze same topic -> should reuse SERP cache (still 1 SERP call)
	req = httptest.NewRequest(http.MethodPost, "/api/admin/topics/"+resp1.Topic.ID.String()+"/analyze", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("re-analyze failed: %d", rec.Code)
	}
	if serpCounter.calls.Load() != 1 {
		t.Fatalf("expected SERP cache reuse (1 call), got %d", serpCounter.calls.Load())
	}

	// 4. Reject without reason -> 400
	req = httptest.NewRequest(http.MethodPost, "/api/admin/topics/"+resp1.Topic.ID.String()+"/reject", bytes.NewReader([]byte(`{}`)))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting without reason, got %d", rec.Code)
	}

	// 5. Approve valid topic -> 200
	req = httptest.NewRequest(http.MethodPost, "/api/admin/topics/"+resp1.Topic.ID.String()+"/approve", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve valid topic failed: %d %s", rec.Code, rec.Body.String())
	}

	// 6. Create second topic and merge into first -> preserves raw source link
	body2, _ := json.Marshal(map[string]any{"question": "Cấu hình SPF DKIM cho Google Workspace " + uniqueSuffix})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/sources/manual", bytes.NewReader(body2))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var resp2 struct {
		Topic   sqlc.Topic   `json:"topic"`
		RawItem sqlc.RawItem `json:"raw_item"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp2)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM topics WHERE id = $1", resp2.Topic.ID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM raw_items WHERE id = $1", resp2.RawItem.ID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM serp_cache WHERE canonical_query = $1", scoring.NormalizeQueryKey("Cấu hình SPF DKIM cho Google Workspace "+uniqueSuffix))
	})

	mergeBody, _ := json.Marshal(map[string]string{"target_topic_id": resp1.Topic.ID.String()})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/topics/"+resp2.Topic.ID.String()+"/merge", bytes.NewReader(mergeBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("merge topic failed: %d %s", rec.Code, rec.Body.String())
	}
	sources, err := queries.ListTopicSources(ctx, resp1.Topic.ID)
	if err != nil || len(sources) < 2 {
		t.Fatalf("expected merged target topic to preserve >=2 source links, got %d err=%v", len(sources), err)
	}

	// 7. Verify 30-day YouTube raw excerpt purge clears expired excerpts while keeping active ones.
	ytSrc, err := queries.GetSourceBySiteAndPlatform(ctx, sqlc.GetSourceBySiteAndPlatformParams{
		SiteID: siteRow.ID, Platform: "youtube",
	})
	if err != nil {
		t.Fatalf("get youtube source: %v", err)
	}
	clusters, _ := queries.ListClustersBySite(ctx, siteRow.ID)
	expiredAt := time.Now().UTC().Add(-1 * time.Hour)
	futureAt := time.Now().UTC().Add(24 * time.Hour)
	expRaw, expTopic, err := discSvc.IngestItem(ctx, siteRow.ID, ytSrc.ID, clusters[0].ID, discovery.CollectedItem{
		ExternalID:       "yt-exp-" + uuid.NewString()[:8],
		SourceURL:        "https://www.youtube.com/watch?v=expiredtest",
		Title:            "YouTube expired test " + uniqueSuffix,
		ExcerptSanitized: "Old YouTube comment excerpt that must be purged",
		Language:         "vi",
		ExpiresAt:        &expiredAt,
	}, "")
	if err != nil {
		t.Fatalf("ingest expired yt item: %v", err)
	}
	freshRaw, freshTopic, err := discSvc.IngestItem(ctx, siteRow.ID, ytSrc.ID, clusters[0].ID, discovery.CollectedItem{
		ExternalID:       "yt-fresh-" + uuid.NewString()[:8],
		SourceURL:        "https://www.youtube.com/watch?v=freshtest",
		Title:            "YouTube fresh test " + uniqueSuffix,
		ExcerptSanitized: "Fresh YouTube excerpt kept",
		Language:         "vi",
		ExpiresAt:        &futureAt,
	}, "")
	if err != nil {
		t.Fatalf("ingest fresh yt item: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM topics WHERE id = ANY($1)", []uuid.UUID{expTopic.ID, freshTopic.ID})
		_, _ = pool.Exec(context.Background(), "DELETE FROM raw_items WHERE id = ANY($1)", []uuid.UUID{expRaw.ID, freshRaw.ID})
	})

	purged, err := discSvc.PurgeExpiredRawExcerpts(ctx)
	if err != nil || purged < 1 {
		t.Fatalf("expected >=1 expired raw excerpt purged, got %d err=%v", purged, err)
	}
	var expExcerpt, freshExcerpt string
	_ = pool.QueryRow(ctx, "SELECT excerpt_sanitized FROM raw_items WHERE id = $1", expRaw.ID).Scan(&expExcerpt)
	_ = pool.QueryRow(ctx, "SELECT excerpt_sanitized FROM raw_items WHERE id = $1", freshRaw.ID).Scan(&freshExcerpt)
	if expExcerpt != "" {
		t.Fatalf("expected expired raw_item excerpt to be purged, got %q", expExcerpt)
	}
	if freshExcerpt == "" {
		t.Fatalf("expected non-expired raw_item excerpt to remain intact")
	}
}

func TestComputeTopicPipelineStage(t *testing.T) {
	cases := []struct {
		name          string
		topicStatus   string
		isRunning     bool
		isQueued      bool
		e2eStatus     string
		articleStatus string
		want          string
	}{
		{"running overrides published", "approved", true, false, "running", "published", "running"},
		{"queued overrides failed", "approved", false, true, "failed", "", "queued"},
		{"rejected is archived", "rejected", false, false, "", "", "archived"},
		{"merged is archived", "merged", false, false, "completed", "draft", "archived"},
		{"published article", "approved", false, false, "completed", "published", "published"},
		{"scheduled article", "approved", false, false, "completed", "scheduled", "scheduled"},
		{"draft ready to review", "approved", false, false, "completed", "draft", "ready_to_review"},
		{"draft with failed QA surfaces as failed", "approved", false, false, "failed", "draft", "failed"},
		{"failed before draft", "approved", false, false, "failed", "", "failed"},
		{"needs attention", "approved", false, false, "needs_attention", "", "failed"},
		{"completed without article still ready", "approved", false, false, "completed", "", "ready_to_review"},
		{"fresh topic is todo", "analyzed", false, false, "", "", "todo"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := discovery.ComputeTopicPipelineStage(tc.topicStatus, tc.isRunning, tc.isQueued, tc.e2eStatus, tc.articleStatus)
			if got != tc.want {
				t.Fatalf("computeTopicPipelineStage(%q, %v, %v, %q, %q) = %q, want %q",
					tc.topicStatus, tc.isRunning, tc.isQueued, tc.e2eStatus, tc.articleStatus, got, tc.want)
			}
		})
	}
}
