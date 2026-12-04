package media_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/orca/query-forge/internal/db"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/media"
	"github.com/orca/query-forge/internal/observability"
)

func makeSamplePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 251, G: 250, B: 247, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode sample png: %v", err)
	}
	return buf.Bytes()
}

func TestS3StorageSigV4PutAndDelete(t *testing.T) {
	var putAuth, putContentType, putCacheControl, putPath string
	var putBody []byte
	var deletedPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			putPath = r.URL.Path
			putAuth = r.Header.Get("Authorization")
			putContentType = r.Header.Get("Content-Type")
			putCacheControl = r.Header.Get("Cache-Control")
			putBody, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusOK)
		case http.MethodDelete:
			deletedPath = r.URL.Path
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	st, err := media.NewS3Storage(media.Config{
		Backend:       "s3",
		S3Endpoint:    srv.URL,
		S3Bucket:      "hoidungcho-media",
		S3Region:      "auto",
		S3AccessKeyID: "AKIA_TEST_R2",
		S3SecretKey:   "SECRET_TEST_R2_KEY",
		PublicBaseURL: "https://media.hoidungcho.com",
	})
	if err != nil {
		t.Fatalf("NewS3Storage: %v", err)
	}

	payload := []byte("fake-webp-bytes")
	pubURL, err := st.Put(context.Background(), "2026/12/test.webp", payload, "image/webp")
	if err != nil {
		t.Fatalf("S3 Put: %v", err)
	}
	if pubURL != "https://media.hoidungcho.com/2026/12/test.webp" {
		t.Fatalf("unexpected public URL: %s", pubURL)
	}
	if putPath != "/hoidungcho-media/2026/12/test.webp" {
		t.Fatalf("unexpected PUT path: %s", putPath)
	}
	if !strings.HasPrefix(putAuth, "AWS4-HMAC-SHA256 Credential=AKIA_TEST_R2/") {
		t.Fatalf("missing AWS4 SigV4 auth header: %s", putAuth)
	}
	if putContentType != "image/webp" || !strings.Contains(putCacheControl, "immutable") {
		t.Fatalf("unexpected headers: content-type=%q cache-control=%q", putContentType, putCacheControl)
	}
	if !bytes.Equal(putBody, payload) {
		t.Fatalf("body mismatch")
	}

	if err := st.Delete(context.Background(), "2026/12/test.webp"); err != nil {
		t.Fatalf("S3 Delete: %v", err)
	}
	if deletedPath != "/hoidungcho-media/2026/12/test.webp" {
		t.Fatalf("unexpected DELETE path: %s", deletedPath)
	}
}

func TestMediaUploadServeAndDeleteIntegration(t *testing.T) {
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

	tmpDir := t.TempDir()
	localStore, err := media.NewLocalStorage(tmpDir, "/uploads")
	if err != nil {
		t.Fatalf("NewLocalStorage: %v", err)
	}

	svc := media.NewService(sqlc.New(pool), localStore, observability.NewLogger("error", nil))
	r := chi.NewRouter()
	r.Post("/api/admin/media", svc.HandleUpload)
	r.Get("/api/admin/media", svc.HandleList)
	r.Delete("/api/admin/media/{id}", svc.HandleDelete)
	r.Get("/uploads/*", svc.HandleServeLocalUpload)

	// 1. Reject non-image payload
	var badBody bytes.Buffer
	badWriter := multipart.NewWriter(&badBody)
	fw, _ := badWriter.CreateFormFile("file", "evil.html")
	_, _ = fw.Write([]byte("<script>alert(1)</script>"))
	_ = badWriter.Close()
	badReq := httptest.NewRequest(http.MethodPost, "/api/admin/media", &badBody)
	badReq.Header.Set("Content-Type", badWriter.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, badReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("non-image upload = %d, want 400", rec.Code)
	}

	// 2. Upload valid PNG -> converted to WebP (or EXIF-stripped PNG fallback) with exact dimensions
	pngData := makeSamplePNG(t, 640, 360)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, _ := mw.CreateFormFile("file", "screenshot.png")
	_, _ = part.Write(pngData)
	_ = mw.WriteField("alt_text", "Ảnh chụp cấu hình DNS")
	_ = mw.WriteField("caption", "Cloudflare DNS, 04/12/2026")
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/admin/media", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("valid upload = %d, want 201: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Asset struct {
			ID        uuid.UUID `json:"id"`
			PublicURL string    `json:"public_url"`
			Width     int       `json:"width"`
			Height    int       `json:"height"`
			MimeType  string    `json:"mime_type"`
		} `json:"asset"`
		Markdown string `json:"markdown"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode upload response: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM media_assets WHERE id = $1", resp.Asset.ID)
	})

	if resp.Asset.Width != 640 || resp.Asset.Height != 360 {
		t.Fatalf("expected 640x360, got %dx%d", resp.Asset.Width, resp.Asset.Height)
	}
	if !strings.Contains(resp.Markdown, "#640x360") || !strings.Contains(resp.Markdown, "Ảnh chụp cấu hình DNS") {
		t.Fatalf("unexpected markdown snippet: %s", resp.Markdown)
	}

	// 3. Serve uploaded image at /uploads/...
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, resp.Asset.PublicURL, nil))
	if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatalf("GET %s = %d (len=%d), want 200", resp.Asset.PublicURL, rec.Code, rec.Body.Len())
	}

	// 4. Path traversal attempt -> 404
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/uploads/../../etc/passwd", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("path traversal = %d, want 404", rec.Code)
	}

	// 5. Delete removes DB record and file
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/admin/media/"+resp.Asset.ID.String(), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE media = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, resp.Asset.PublicURL, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET deleted media = %d, want 404", rec.Code)
	}
}
