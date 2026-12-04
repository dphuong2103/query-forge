package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/orca/query-forge/internal/auth"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/site"
)

type Service struct {
	queries *sqlc.Queries
	storage Storage
	logger  *slog.Logger
}

func NewService(queries *sqlc.Queries, storage Storage, logger *slog.Logger) *Service {
	return &Service{
		queries: queries,
		storage: storage,
		logger:  logger,
	}
}

// FormatMarkdownSnippet generates an XSS-safe Markdown image snippet that embeds
// exact intrinsic dimensions in the URL fragment (#WxH) so SafeMarkdown renders
// exact width & height attributes with zero CLS.
func FormatMarkdownSnippet(publicURL string, width, height int, altText, caption string) string {
	alt := strings.TrimSpace(altText)
	if alt == "" {
		alt = "Ảnh minh họa hướng dẫn"
	}
	alt = strings.NewReplacer("[", "", "]", "", "\n", " ", "\r", " ").Replace(alt)

	urlWithDims := publicURL
	if width > 0 && height > 0 {
		urlWithDims = fmt.Sprintf("%s#%dx%d", publicURL, width, height)
	}

	capClean := strings.TrimSpace(caption)
	if capClean != "" {
		capClean = strings.NewReplacer(`"`, `'`, "\n", " ", "\r", " ").Replace(capClean)
		return fmt.Sprintf(`![%s](%s "%s")`, alt, urlWithDims, capClean)
	}
	return fmt.Sprintf(`![%s](%s)`, alt, urlWithDims)
}

// SaveGeneratedSVG persists a server-generated visual guide SVG through the
// configured storage backend (local or S3/R2) and records it in media_assets.
func (s *Service) SaveGeneratedSVG(
	ctx context.Context,
	articleID uuid.UUID,
	altText string,
	caption string,
	svgBytes []byte,
	width int,
	height int,
	uploadedBy pgtype.UUID,
) (sqlc.MediaAsset, string, error) {
	siteRow, err := s.queries.GetSiteBySlug(ctx, site.DefaultSiteSlug)
	if err != nil {
		return sqlc.MediaAsset{}, "", fmt.Errorf("site not found: %w", err)
	}
	now := time.Now().UTC()
	objectKey := fmt.Sprintf("%04d/%02d/guide-%s.svg", now.Year(), int(now.Month()), uuid.NewString())
	publicURL, err := s.storage.Put(ctx, objectKey, svgBytes, "image/svg+xml")
	if err != nil {
		return sqlc.MediaAsset{}, "", fmt.Errorf("store generated diagram: %w", err)
	}
	asset, err := s.queries.InsertMediaAsset(ctx, sqlc.InsertMediaAssetParams{
		SiteID:         siteRow.ID,
		ArticleID:      pgtype.UUID{Bytes: articleID, Valid: true},
		StorageBackend: s.storage.Backend(),
		ObjectKey:      objectKey,
		PublicUrl:      publicURL,
		MimeType:       "image/svg+xml",
		ByteSize:       int64(len(svgBytes)),
		Width:          int32(width),
		Height:         int32(height),
		AltText:        altText,
		Caption:        caption,
		UploadedBy:     uploadedBy,
	})
	if err != nil {
		_ = s.storage.Delete(ctx, objectKey)
		return sqlc.MediaAsset{}, "", err
	}
	md := FormatMarkdownSnippet(asset.PublicUrl, width, height, altText, caption)
	return asset, md, nil
}

func (s *Service) HandleUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxUploadBytes+1<<20)
	if err := r.ParseMultipartForm(MaxUploadBytes); err != nil {
		writeJSONError(w, http.StatusBadRequest, "tệp tải lên quá lớn (tối đa 10MB) hoặc không đúng định dạng multipart")
		return
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "thiếu tệp ảnh trong trường 'file'")
		return
	}
	defer file.Close()

	rawBytes, err := io.ReadAll(io.LimitReader(file, MaxUploadBytes+1))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "không thể đọc tệp tải lên")
		return
	}
	if len(rawBytes) > MaxUploadBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "kích thước ảnh vượt quá giới hạn 10MB")
		return
	}

	processed, err := ProcessImage(r.Context(), rawBytes)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "site not found")
		return
	}

	var articleID pgtype.UUID
	if rawArtID := strings.TrimSpace(r.FormValue("article_id")); rawArtID != "" {
		parsed, pErr := uuid.Parse(rawArtID)
		if pErr != nil {
			writeJSONError(w, http.StatusBadRequest, "article_id không hợp lệ")
			return
		}
		articleID = pgtype.UUID{Bytes: parsed, Valid: true}
	}

	var uploadedBy pgtype.UUID
	if admin, ok := auth.FromContext(r.Context()); ok {
		uploadedBy = pgtype.UUID{Bytes: admin.ID, Valid: true}
	}

	altText := strings.TrimSpace(r.FormValue("alt_text"))
	caption := strings.TrimSpace(r.FormValue("caption"))

	now := time.Now().UTC()
	objectKey := fmt.Sprintf("%04d/%02d/%s%s", now.Year(), int(now.Month()), uuid.NewString(), processed.Ext)

	publicURL, err := s.storage.Put(r.Context(), objectKey, processed.Data, processed.MimeType)
	if err != nil {
		if s.logger != nil {
			s.logger.Error("media_storage_put_failed", "backend", s.storage.Backend(), "error", err.Error())
		}
		writeJSONError(w, http.StatusInternalServerError, "không thể lưu ảnh vào bộ lưu trữ")
		return
	}

	asset, err := s.queries.InsertMediaAsset(r.Context(), sqlc.InsertMediaAssetParams{
		SiteID:         siteRow.ID,
		ArticleID:      articleID,
		StorageBackend: s.storage.Backend(),
		ObjectKey:      objectKey,
		PublicUrl:      publicURL,
		MimeType:       processed.MimeType,
		ByteSize:       int64(len(processed.Data)),
		Width:          int32(processed.Width),
		Height:         int32(processed.Height),
		AltText:        altText,
		Caption:        caption,
		UploadedBy:     uploadedBy,
	})
	if err != nil {
		_ = s.storage.Delete(r.Context(), objectKey)
		writeJSONError(w, http.StatusInternalServerError, "không thể lưu thông tin ảnh vào cơ sở dữ liệu")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"asset":    asset,
		"markdown": FormatMarkdownSnippet(asset.PublicUrl, int(asset.Width), int(asset.Height), asset.AltText, asset.Caption),
	})
}

func (s *Service) HandleList(w http.ResponseWriter, r *http.Request) {
	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "site not found")
		return
	}

	var assets []sqlc.MediaAsset
	if rawArtID := strings.TrimSpace(r.URL.Query().Get("article_id")); rawArtID != "" {
		artID, pErr := uuid.Parse(rawArtID)
		if pErr != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid article_id")
			return
		}
		assets, err = s.queries.ListMediaAssetsByArticle(r.Context(), sqlc.ListMediaAssetsByArticleParams{
			SiteID:    siteRow.ID,
			ArticleID: pgtype.UUID{Bytes: artID, Valid: true},
		})
	} else {
		assets, err = s.queries.ListMediaAssetsBySite(r.Context(), siteRow.ID)
	}
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to list media assets")
		return
	}
	if assets == nil {
		assets = []sqlc.MediaAsset{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"backend": s.storage.Backend(),
		"assets":  assets,
	})
}

func (s *Service) HandleDelete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid media id")
		return
	}
	asset, err := s.queries.GetMediaAssetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "media asset not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to load media asset")
		return
	}

	if err := s.storage.Delete(r.Context(), asset.ObjectKey); err != nil && s.logger != nil {
		s.logger.Warn("media_storage_delete_failed", "key", asset.ObjectKey, "error", err.Error())
	}
	if err := s.queries.DeleteMediaAsset(r.Context(), id); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to delete media record")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

// HandleServeLocalUpload safely serves locally stored uploaded images at GET /uploads/*.
func (s *Service) HandleServeLocalUpload(w http.ResponseWriter, r *http.Request) {
	local, ok := s.storage.(*LocalStorage)
	if !ok {
		http.NotFound(w, r)
		return
	}
	rawKey := chi.URLParam(r, "*")
	if rawKey == "" {
		rawKey = strings.TrimPrefix(r.URL.Path, "/uploads/")
	}
	cleanKey := strings.TrimPrefix(path.Clean("/"+rawKey), "/")
	targetPath, err := local.resolveSafePath(cleanKey)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	info, err := os.Stat(targetPath)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if strings.HasSuffix(strings.ToLower(targetPath), ".svg") {
		w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "sandbox")
	}
	http.ServeFile(w, r, targetPath)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}
