package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/orca/query-forge/internal/auth"
	"github.com/orca/query-forge/internal/db"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/observability"
	"github.com/orca/query-forge/internal/site"
)

type stubPinger struct{ err error }

func (s stubPinger) Ping(context.Context) error { return s.err }

func TestHealthzAndReadyz(t *testing.T) {
	routerOK := NewRouter(Dependencies{DB: stubPinger{}})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	routerOK.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz = %d, want 200", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec = httptest.NewRecorder()
	routerOK.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /readyz healthy = %d, want 200", rec.Code)
	}

	routerDown := NewRouter(Dependencies{DB: stubPinger{err: errors.New("connection refused")}})
	req = httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec = httptest.NewRecorder()
	routerDown.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /readyz down = %d, want 503", rec.Code)
	}
}

func TestAdminAuthAndSiteClusterIntegration(t *testing.T) {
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
	router := NewRouter(Dependencies{
		Logger:      logger,
		DB:          pool,
		AuthService: authSvc,
		SiteHandler: siteHandler,
	})

	// Ensure a test admin exists.
	testEmail := "itest-" + uuid.NewString()[:8] + "@hoidungcho.com"
	testPassword := "itest-secure-password-123"
	hash, err := auth.HashPassword(testPassword)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	adminUser, err := queries.UpsertAdminUser(ctx, sqlc.UpsertAdminUserParams{
		Email:        testEmail,
		DisplayName:  "Test Admin",
		Role:         "admin",
		PasswordHash: hash,
		IsActive:     true,
	})
	if err != nil {
		t.Fatalf("upsert test admin: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM admin_users WHERE id = $1", adminUser.ID)
	})

	// 1. Unauthenticated /api/admin/sites -> 401
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/admin/sites", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /api/admin/sites = %d, want 401", rec.Code)
	}

	// 2. Invalid credentials -> 401
	badBody, _ := json.Marshal(map[string]string{"email": testEmail, "password": "wrong"})
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/admin/auth/login", bytes.NewReader(badBody)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad login = %d, want 401", rec.Code)
	}

	// 3. Valid login -> 200 + HttpOnly cookie
	goodBody, _ := json.Marshal(map[string]string{"email": testEmail, "password": testPassword})
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/admin/auth/login", bytes.NewReader(goodBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("valid login = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || !cookies[0].HttpOnly {
		t.Fatalf("expected HttpOnly session cookie, got %+v", cookies)
	}
	sessionCookie := cookies[0]

	// 4. Authenticated /api/admin/sites -> 200 with seeded site
	req := httptest.NewRequest(http.MethodGet, "/api/admin/sites", nil)
	req.AddCookie(sessionCookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/admin/sites = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var sitesResp struct {
		Sites []sqlc.ListSitesWithSettingsRow `json:"sites"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &sitesResp); err != nil || len(sitesResp.Sites) == 0 {
		t.Fatalf("expected seeded sites, err=%v body=%s", err, rec.Body.String())
	}
	siteID := sitesResp.Sites[0].ID

	// 5. Invalid guardrail settings -> 400
	badSettings, _ := json.Marshal(map[string]any{"daily_publish_cap": 0})
	req = httptest.NewRequest(http.MethodPatch, "/api/admin/sites/"+siteID.String()+"/settings", bytes.NewReader(badSettings))
	req.AddCookie(sessionCookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid settings PATCH = %d, want 400", rec.Code)
	}

	// 6. Duplicate cluster slug -> 409
	dupCluster, _ := json.Marshal(map[string]any{
		"site_id": siteID.String(),
		"slug":    "wordpress-hosting",
		"name":    "Duplicate",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/clusters", bytes.NewReader(dupCluster))
	req.AddCookie(sessionCookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate cluster POST = %d, want 409: %s", rec.Code, rec.Body.String())
	}

	// 7. Create + PATCH incumbent domains + cleanup
	tempSlug := "itest-cluster-" + uuid.NewString()[:6]
	newClusterBody, _ := json.Marshal(map[string]any{
		"site_id":           siteID.String(),
		"slug":              tempSlug,
		"name":              "Temp Cluster",
		"incumbent_domains": []string{"https://www.AZDIGI.com/test"},
	})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/clusters", bytes.NewReader(newClusterBody))
	req.AddCookie(sessionCookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create cluster = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var createdResp struct {
		Cluster sqlc.Cluster `json:"cluster"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &createdResp)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM clusters WHERE id = $1", createdResp.Cluster.ID)
	})

	patchBody, _ := json.Marshal(map[string]any{
		"incumbent_domains": []string{"Vietnix.vn", "https://matbao.net/"},
	})
	req = httptest.NewRequest(http.MethodPatch, "/api/admin/clusters/"+createdResp.Cluster.ID.String(), bytes.NewReader(patchBody))
	req.AddCookie(sessionCookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch cluster = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	// 8. Public site-nav hides under-threshold (<5 published) hubs
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/site-nav", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/public/site-nav = %d, want 200", rec.Code)
	}
	var navResp struct {
		Hubs []any `json:"hubs"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &navResp)
	if len(navResp.Hubs) != 0 {
		t.Fatalf("expected 0 public hubs when all clusters have 0 published articles, got %d", len(navResp.Hubs))
	}

	// 9. Logout revokes session -> subsequent /api/admin/auth/me returns 401
	req = httptest.NewRequest(http.MethodPost, "/api/admin/auth/logout", nil)
	req.AddCookie(sessionCookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("logout = %d, want 200", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/admin/auth/me", nil)
	req.AddCookie(sessionCookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /api/admin/auth/me after logout = %d, want 401", rec.Code)
	}
}
