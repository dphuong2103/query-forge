package media

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Storage abstracts where uploaded editorial images are persisted.
// Supported backends:
//   - "local" (DEFAULT): stores files on local disk (MEDIA_LOCAL_DIR) and serves at /uploads/<key>.
//   - "s3": stores files in any S3-compatible object store (Cloudflare R2, Backblaze B2, Supabase Storage, MinIO, AWS S3).
type Storage interface {
	Backend() string
	Put(ctx context.Context, key string, data []byte, contentType string) (publicURL string, err error)
	Delete(ctx context.Context, key string) error
}

// Config configures the pluggable media storage backend from environment variables.
type Config struct {
	Backend        string // "local" (default) or "s3" / "r2"
	LocalDir       string // default "./data/uploads"
	PublicBaseURL  string // default "/uploads" for local; e.g. "https://media.hoidungcho.com" for R2/S3
	S3Endpoint     string // e.g. "https://<account_id>.r2.cloudflarestorage.com"
	S3Bucket       string
	S3Region       string // default "auto" (Cloudflare R2)
	S3AccessKeyID  string
	S3SecretKey    string
}

func ConfigFromEnv() Config {
	backend := strings.ToLower(strings.TrimSpace(os.Getenv("STORAGE_BACKEND")))
	if backend == "" {
		backend = "local"
	}
	if backend == "r2" {
		backend = "s3"
	}
	localDir := strings.TrimSpace(os.Getenv("MEDIA_LOCAL_DIR"))
	if localDir == "" {
		localDir = "./data/uploads"
	}
	publicBase := strings.TrimRight(strings.TrimSpace(os.Getenv("MEDIA_PUBLIC_BASE_URL")), "/")
	if publicBase == "" && backend == "local" {
		publicBase = "/uploads"
	}
	region := strings.TrimSpace(os.Getenv("S3_REGION"))
	if region == "" {
		region = "auto"
	}
	return Config{
		Backend:       backend,
		LocalDir:      localDir,
		PublicBaseURL: publicBase,
		S3Endpoint:    strings.TrimRight(strings.TrimSpace(os.Getenv("S3_ENDPOINT")), "/"),
		S3Bucket:      strings.TrimSpace(os.Getenv("S3_BUCKET")),
		S3Region:      region,
		S3AccessKeyID: strings.TrimSpace(os.Getenv("S3_ACCESS_KEY_ID")),
		S3SecretKey:   strings.TrimSpace(os.Getenv("S3_SECRET_ACCESS_KEY")),
	}
}

func NewStorage(cfg Config) (Storage, error) {
	switch cfg.Backend {
	case "", "local":
		return NewLocalStorage(cfg.LocalDir, cfg.PublicBaseURL)
	case "s3", "r2":
		return NewS3Storage(cfg)
	default:
		return nil, fmt.Errorf("unsupported STORAGE_BACKEND %q (use local or s3/r2)", cfg.Backend)
	}
}

// --- Local Disk Storage (default, zero-key, zero-card) ---

type LocalStorage struct {
	BaseDir       string
	PublicBaseURL string
}

func NewLocalStorage(baseDir, publicBaseURL string) (*LocalStorage, error) {
	if strings.TrimSpace(baseDir) == "" {
		baseDir = "./data/uploads"
	}
	absDir, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return nil, err
	}
	if strings.TrimSpace(publicBaseURL) == "" {
		publicBaseURL = "/uploads"
	}
	return &LocalStorage{
		BaseDir:       absDir,
		PublicBaseURL: strings.TrimRight(publicBaseURL, "/"),
	}, nil
}

func (l *LocalStorage) Backend() string { return "local" }

func (l *LocalStorage) resolveSafePath(key string) (string, error) {
	clean := path.Clean("/" + strings.TrimSpace(key))
	rel := strings.TrimPrefix(clean, "/")
	if rel == "" || strings.Contains(rel, "..") {
		return "", errors.New("invalid object key")
	}
	target := filepath.Join(l.BaseDir, filepath.FromSlash(rel))
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	if absTarget != l.BaseDir && !strings.HasPrefix(absTarget, l.BaseDir+string(filepath.Separator)) {
		return "", errors.New("object key escapes base directory")
	}
	return absTarget, nil
}

func (l *LocalStorage) Put(_ context.Context, key string, data []byte, _ string) (string, error) {
	dst, err := l.resolveSafePath(key)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	cleanKey := strings.TrimPrefix(path.Clean("/"+key), "/")
	return l.PublicBaseURL + "/" + cleanKey, nil
}

func (l *LocalStorage) Delete(_ context.Context, key string) error {
	dst, err := l.resolveSafePath(key)
	if err != nil {
		return err
	}
	err = os.Remove(dst)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// --- S3 / Cloudflare R2 Storage (pure-Go AWS SigV4, zero heavy SDK) ---

type S3Storage struct {
	endpoint      string
	bucket        string
	region        string
	accessKeyID   string
	secretKey     string
	publicBaseURL string
	httpClient    *http.Client
}

func NewS3Storage(cfg Config) (*S3Storage, error) {
	if cfg.S3Endpoint == "" || cfg.S3Bucket == "" || cfg.S3AccessKeyID == "" || cfg.S3SecretKey == "" {
		return nil, errors.New("S3/R2 storage requires S3_ENDPOINT, S3_BUCKET, S3_ACCESS_KEY_ID, and S3_SECRET_ACCESS_KEY")
	}
	pub := strings.TrimRight(cfg.PublicBaseURL, "/")
	if pub == "" {
		pub = strings.TrimRight(cfg.S3Endpoint, "/") + "/" + cfg.S3Bucket
	}
	region := cfg.S3Region
	if region == "" {
		region = "auto"
	}
	return &S3Storage{
		endpoint:      strings.TrimRight(cfg.S3Endpoint, "/"),
		bucket:        cfg.S3Bucket,
		region:        region,
		accessKeyID:   cfg.S3AccessKeyID,
		secretKey:     cfg.S3SecretKey,
		publicBaseURL: pub,
		httpClient:    &http.Client{Timeout: 20 * time.Second},
	}, nil
}

func (s *S3Storage) Backend() string { return "s3" }

func (s *S3Storage) objectURL(key string) (string, string, error) {
	cleanKey := strings.TrimPrefix(path.Clean("/"+key), "/")
	if cleanKey == "" || strings.Contains(cleanKey, "..") {
		return "", "", errors.New("invalid object key")
	}
	// Path-style endpoint/<bucket>/<key> works cleanly with Cloudflare R2, MinIO, B2, and S3.
	u, err := url.Parse(s.endpoint)
	if err != nil {
		return "", "", err
	}
	canonicalPath := "/" + s.bucket + "/" + cleanKey
	u.Path = strings.TrimRight(u.Path, "/") + canonicalPath
	return u.String(), u.Path, nil
}

func (s *S3Storage) Put(ctx context.Context, key string, data []byte, contentType string) (string, error) {
	targetURL, canonicalURI, err := s.objectURL(key)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.ContentLength = int64(len(data))
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Cache-Control", "public, max-age=31536000, immutable")
	s.signV4(req, canonicalURI, data, time.Now().UTC())

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return "", fmt.Errorf("s3 put failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}

	cleanKey := strings.TrimPrefix(path.Clean("/"+key), "/")
	return s.publicBaseURL + "/" + cleanKey, nil
}

func (s *S3Storage) Delete(ctx context.Context, key string) error {
	targetURL, canonicalURI, err := s.objectURL(key)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, targetURL, nil)
	if err != nil {
		return err
	}
	s.signV4(req, canonicalURI, nil, time.Now().UTC())

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	return fmt.Errorf("s3 delete failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
}

func (s *S3Storage) signV4(req *http.Request, canonicalURI string, payload []byte, now time.Time) {
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	payloadHash := sha256Hex(payload)

	req.Header.Set("Host", req.URL.Host)
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)

	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n",
		req.URL.Host, payloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"

	canonicalRequest := strings.Join([]string{
		req.Method,
		canonicalURI,
		"",
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	credentialScope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, s.region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credentialScope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+s.secretKey), dateStamp)
	kRegion := hmacSHA256(kDate, s.region)
	kService := hmacSHA256(kRegion, "s3")
	kSigning := hmacSHA256(kService, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(kSigning, stringToSign))

	authHeader := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.accessKeyID, credentialScope, signedHeaders, signature)
	req.Header.Set("Authorization", authHeader)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}
