package publishing_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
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
	"github.com/orca/query-forge/internal/publishing"
	"github.com/orca/query-forge/internal/scoring"
	"github.com/orca/query-forge/internal/site"
)

func TestSafePublishingIdempotencyAndPublicIsolation(t *testing.T) {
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
	authSvc := auth.NewService(queries, "qf_admin_session", false, time.Hour, logger)
	siteHandler := site.NewHandler(queries)
	discSvc := discovery.NewService(pool, queries, nil, scoring.MockSERPProvider{}, logger)
	pipeSvc := pipeline.NewService(pool, queries, nil, ai.NewSafeFetcher(), ai.MockGroundedProvider{}, logger)
	pubSvc := publishing.NewService(pool, queries, logger)

	router := httpserver.NewRouter(httpserver.Dependencies{
		Logger:            logger,
		DB:                pool,
		AuthService:       authSvc,
		SiteHandler:       siteHandler,
		DiscoveryService:  discSvc,
		PipelineService:   pipeSvc,
		PublishingService: pubSvc,
	})

	// Temp admin login
	email := "pub-itest-" + uuid.NewString()[:8] + "@hoidungcho.com"
	pw := "itest-password-1234"
	hash, _ := auth.HashPassword(pw)
	adminUser, _ := queries.UpsertAdminUser(ctx, sqlc.UpsertAdminUserParams{
		Email: email, DisplayName: "Pub Admin", Role: "admin", PasswordHash: hash, IsActive: true,
	})
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM admin_users WHERE id = $1", adminUser.ID)
	})
	loginBody, _ := json.Marshal(map[string]string{"email": email, "password": pw})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/admin/auth/login", bytes.NewReader(loginBody)))
	cookie := rec.Result().Cookies()[0]

	// Submit -> approve topic -> draft article
	suffix := uuid.NewString()[:6]
	qText := "Cấu hình SPF DKIM DMARC cho Google Workspace không bị vào spam " + suffix
	subBody, _ := json.Marshal(map[string]any{"question": qText})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/sources/manual", bytes.NewReader(subBody))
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
		_ = queries.RecountClusterPublishedArticles(context.Background(), subResp.Topic.ClusterID)
	})

	req = httptest.NewRequest(http.MethodPost, "/api/admin/topics/"+subResp.Topic.ID.String()+"/approve", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	req = httptest.NewRequest(http.MethodPost, "/api/admin/topics/"+subResp.Topic.ID.String()+"/draft", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var draftResp struct {
		Article sqlc.Article `json:"article"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &draftResp)
	artID := draftResp.Article.ID

	// 1. Publishing unapproved draft -> 409
	req = httptest.NewRequest(http.MethodPost, "/api/admin/articles/"+artID.String()+"/publish", bytes.NewReader([]byte(`{}`)))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 publishing unapproved draft, got %d", rec.Code)
	}

	// Draft must NOT appear publicly (404)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/articles/email-workspace/"+draftResp.Article.Slug, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unpublished draft, got %d", rec.Code)
	}

	// Approve human checklist -> ready_to_publish
	approveBody, _ := json.Marshal(map[string]any{
		"checklist": map[string]bool{
			"sources_verified":   true,
			"no_fake_testing":    true,
			"natural_vietnamese": true,
			"scope_verified":     true,
		},
		"reviewer_minutes": 11,
	})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/articles/"+artID.String()+"/approve", bytes.NewReader(approveBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Idempotent publish twice with same key -> creates only 1 version
	idemKey := "pub-itest-" + uuid.NewString()
	pubBody, _ := json.Marshal(map[string]string{"idempotency_key": idemKey})
	for i := 0; i < 2; i++ {
		req = httptest.NewRequest(http.MethodPost, "/api/admin/articles/"+artID.String()+"/publish", bytes.NewReader(pubBody))
		req.AddCookie(cookie)
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("publish attempt %d failed: %d %s", i+1, rec.Code, rec.Body.String())
		}
	}
	versions, err := queries.ListArticleVersions(ctx, artID)
	if err != nil || len(versions) != 1 {
		t.Fatalf("expected exactly 1 article_version on idempotent publish, got %d err=%v", len(versions), err)
	}

	// 3. Public detail returns 200 + reader error report returns 201
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/articles/email-workspace/"+draftResp.Article.Slug, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for published article, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/public/articles/"+artID.String()+"/report-error", bytes.NewReader([]byte(`{"note":"Đường dẫn Admin Console đã đổi tên ở mục Gmail."}`))))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for reader error report, got %d: %s", rec.Code, rec.Body.String())
	}
	var reportResp struct {
		Report sqlc.ErrorReport `json:"report"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &reportResp)

	// 3b. Admin lists and resolves the error report.
	req = httptest.NewRequest(http.MethodGet, "/api/admin/error-reports", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list error reports failed: %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodPatch, "/api/admin/error-reports/"+reportResp.Report.ID.String(), bytes.NewReader([]byte(`{"status":"resolved"}`)))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("resolve error report failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3c. Tag listing endpoint returns published article when tagged.
	if len(draftResp.Article.Tags) > 0 {
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/tags/"+draftResp.Article.Tags[0], nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 on public tag listing, got %d", rec.Code)
		}
	}

	// 4. Unpublish removes article from public API immediately
	req = httptest.NewRequest(http.MethodPost, "/api/admin/articles/"+artID.String()+"/unpublish", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("unpublish failed: %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/articles/email-workspace/"+draftResp.Article.Slug, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after unpublish, got %d", rec.Code)
	}

	// 5. Schedule article in the past -> ProcessDueScheduledArticles publishes it automatically.
	pastTime := time.Now().UTC().Add(-2 * time.Minute).Format(time.RFC3339)
	schedBody, _ := json.Marshal(map[string]string{"scheduled_for": pastTime})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/articles/"+artID.String()+"/schedule", bytes.NewReader(schedBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("schedule article failed: %d %s", rec.Code, rec.Body.String())
	}
	publishedCount, err := pubSvc.ProcessDueScheduledArticles(ctx)
	if err != nil || publishedCount < 1 {
		t.Fatalf("expected scheduled worker to publish >=1 due article, got %d err=%v", publishedCount, err)
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/articles/email-workspace/"+draftResp.Article.Slug, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 after due scheduled publish, got %d", rec.Code)
	}
}
