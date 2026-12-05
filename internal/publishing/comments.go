package publishing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/site"
)

const (
	CommentRateLimitWindowMax = 5
	turnstileVerifyEndpoint   = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
)

type PublicComment struct {
	ID             uuid.UUID       `json:"id"`
	ArticleID      uuid.UUID       `json:"article_id"`
	CommentType    string          `json:"comment_type"`
	AuthorName     string          `json:"author_name"`
	Body           string          `json:"body"`
	UpdatedArticle bool            `json:"updated_article"`
	CreatedAt      time.Time       `json:"created_at"`
	Replies        []EditorialReply `json:"replies"`
}

type EditorialReply struct {
	ID         uuid.UUID `json:"id"`
	AuthorName string    `json:"author_name"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
}

func groupPublicComments(rows []sqlc.ListApprovedCommentsByArticleRow) []PublicComment {
	top := make([]PublicComment, 0)
	indexByID := make(map[uuid.UUID]int)
	var orphanReplies []sqlc.ListApprovedCommentsByArticleRow

	for _, r := range rows {
		if !r.IsEditorialReply && !r.ParentID.Valid {
			indexByID[r.ID] = len(top)
			top = append(top, PublicComment{
				ID:             r.ID,
				ArticleID:      r.ArticleID,
				CommentType:    r.CommentType,
				AuthorName:     r.AuthorName,
				Body:           r.Body,
				UpdatedArticle: r.UpdatedArticle,
				CreatedAt:      r.CreatedAt,
				Replies:        []EditorialReply{},
			})
		} else {
			orphanReplies = append(orphanReplies, r)
		}
	}

	for _, r := range orphanReplies {
		if !r.ParentID.Valid {
			continue
		}
		parentID := uuid.UUID(r.ParentID.Bytes)
		if idx, ok := indexByID[parentID]; ok {
			top[idx].Replies = append(top[idx].Replies, EditorialReply{
				ID:         r.ID,
				AuthorName: r.AuthorName,
				Body:       r.Body,
				CreatedAt:  r.CreatedAt,
			})
		}
	}

	return top
}

type createCommentRequest struct {
	CommentType    string `json:"comment_type"`
	AuthorName     string `json:"author_name"`
	AuthorEmail    string `json:"author_email"`
	Body           string `json:"body"`
	Website        string `json:"website"` // Honeypot field — must stay empty
	TurnstileToken string `json:"turnstile_token"`
}

func (s *Service) verifyTurnstile(ctx context.Context, token, remoteIP string) error {
	secret := strings.TrimSpace(os.Getenv("TURNSTILE_SECRET_KEY"))
	if secret == "" {
		return nil // Turnstile optional when key is not configured (e.g. local dev)
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return errors.New("Vui lòng hoàn tất bước xác minh trước khi gửi.")
	}
	form := url.Values{}
	form.Set("secret", secret)
	form.Set("response", token)
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, turnstileVerifyEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return errors.New("không thể kiểm tra xác minh chống spam")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := s.httpClient
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("không thể kết nối dịch vụ xác minh chống spam")
	}
	defer resp.Body.Close()

	var parsed struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil || !parsed.Success {
		return errors.New("Không thể xác minh. Vui lòng thử lại.")
	}
	return nil
}

func hashClientIP(r *http.Request) (ip string, hash string) {
	ip = strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(ip); err == nil && host != "" {
		ip = host
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		if first := strings.TrimSpace(strings.Split(xff, ",")[0]); first != "" {
			ip = first
		}
	}
	salt := strings.TrimSpace(os.Getenv("APP_SECRET"))
	sum := sha256.Sum256([]byte(salt + ":" + ip))
	return ip, hex.EncodeToString(sum[:])
}

func normalizeQuestionKey(input string) string {
	var b strings.Builder
	prevSpace := false
	for _, r := range strings.ToLower(strings.TrimSpace(input)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			prevSpace = false
		} else if !prevSpace {
			b.WriteRune(' ')
			prevSpace = true
		}
	}
	out := strings.TrimSpace(b.String())
	if len(out) > 120 {
		out = out[:120]
	}
	return out
}

func truncateRunes(s string, maxLen int) string {
	rs := []rune(strings.TrimSpace(s))
	if len(rs) <= maxLen {
		return string(rs)
	}
	return string(rs[:maxLen])
}

func (s *Service) HandlePublicListArticleComments(w http.ResponseWriter, r *http.Request) {
	articleID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid article id")
		return
	}
	rows, err := s.queries.ListApprovedCommentsByArticle(r.Context(), articleID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load comments")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"comments": groupPublicComments(rows),
	})
}

func (s *Service) HandlePublicCreateComment(w http.ResponseWriter, r *http.Request) {
	articleID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid article id")
		return
	}

	var req createCommentRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Dữ liệu biểu mẫu không hợp lệ.")
		return
	}

	// Anti-spam 1: Honeypot check
	if strings.TrimSpace(req.Website) != "" {
		writeJSONError(w, http.StatusBadRequest, "Bình luận có dấu hiệu được gửi tự động.")
		return
	}

	commentType := strings.ToLower(strings.TrimSpace(req.CommentType))
	if commentType == "" {
		commentType = "question"
	}
	if commentType != "question" && commentType != "error_report" {
		writeJSONError(w, http.StatusBadRequest, "Loại bình luận không hợp lệ.")
		return
	}

	authorName := strings.TrimSpace(req.AuthorName)
	if len([]rune(authorName)) < 2 || len([]rune(authorName)) > 80 {
		writeJSONError(w, http.StatusBadRequest, "Vui lòng nhập tên từ 2 đến 80 ký tự.")
		return
	}

	authorEmail := strings.TrimSpace(req.AuthorEmail)
	if authorEmail != "" {
		if len(authorEmail) > 160 || !strings.Contains(authorEmail, "@") || !strings.Contains(authorEmail, ".") {
			writeJSONError(w, http.StatusBadRequest, "Địa chỉ email không hợp lệ.")
			return
		}
	}

	body := strings.TrimSpace(req.Body)
	if len([]rune(body)) < 8 || len([]rune(body)) > 2000 {
		writeJSONError(w, http.StatusBadRequest, "Bình luận phải dài từ 8 đến 2.000 ký tự.")
		return
	}

	remoteIP, ipHash := hashClientIP(r)

	// Anti-spam 2: Cloudflare Turnstile verification (when configured)
	if err := s.verifyTurnstile(r.Context(), req.TurnstileToken, remoteIP); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Anti-spam 3: Rate limiting per hashed IP (max 5 submissions per 10 minutes)
	recentCount, err := s.queries.CountRecentCommentsByIPHash(r.Context(), ipHash)
	if err == nil && recentCount >= CommentRateLimitWindowMax {
		writeJSONError(w, http.StatusTooManyRequests, "Bạn gửi bình luận quá nhanh. Vui lòng thử lại sau vài phút.")
		return
	}

	art, err := s.queries.GetArticleByID(r.Context(), articleID)
	if err != nil || art.Status != "published" {
		writeJSONError(w, http.StatusNotFound, "Không tìm thấy bài viết.")
		return
	}

	tx, err := s.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "không thể lưu bình luận")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := s.queries.WithTx(tx)

	var linkedTopicID pgtype.UUID
	var linkedErrorReportID pgtype.UUID

	if commentType == "question" {
		// Route "Hỏi thêm" into the pipeline's question queue with source = 'comment'
		src, srcErr := qtx.GetSourceBySiteAndPlatform(r.Context(), sqlc.GetSourceBySiteAndPlatformParams{
			SiteID:   art.SiteID,
			Platform: "comment",
		})
		if errors.Is(srcErr, pgx.ErrNoRows) {
			src, srcErr = qtx.EnsureSource(r.Context(), sqlc.EnsureSourceParams{
				SiteID:                     art.SiteID,
				Platform:                   "comment",
				Name:                       "Bình luận độc giả (Hỏi thêm)",
				IsEnabled:                  true,
				RequiresCommercialLicense:  false,
				CommercialLicenseConfirmed: true,
				LicenseNote:                "Câu hỏi tiếp theo do độc giả gửi trực tiếp trong mục Thảo luận trên Hỏi Đúng Chỗ.",
				ConfigJson:                 []byte(`{}`),
				RateLimitRpm:               60,
			})
		}
		if srcErr == nil {
			questionTitle := truncateRunes(body, 140)
			extID := "comment-" + uuid.NewString()
			clusterSlug := ""
			if cl, clErr := qtx.GetClusterByID(r.Context(), art.ClusterID); clErr == nil {
				clusterSlug = cl.Slug
			}
			sourceURL := ""
			if clusterSlug != "" {
				sourceURL = "/" + clusterSlug + "/" + art.Slug + "#sec-comments"
			}
			rawItem, rawErr := qtx.UpsertRawItem(r.Context(), sqlc.UpsertRawItemParams{
				SiteID:           art.SiteID,
				SourceID:         src.ID,
				ExternalID:       extID,
				SourceUrl:        sourceURL,
				Title:            questionTitle,
				ExcerptSanitized: truncateRunes(body, 400),
				Language:         "vi",
				EngagementJson:   []byte(`{"source":"comment"}`),
				LicenseTag:       "reader-comment",
				ExpiresAt:        pgtype.Timestamptz{},
			})
			if rawErr == nil {
				topic, tErr := qtx.CreateTopic(r.Context(), sqlc.CreateTopicParams{
					SiteID:             art.SiteID,
					ClusterID:          art.ClusterID,
					PrimaryRawItemID:   pgtype.UUID{Bytes: rawItem.ID, Valid: true},
					OriginalQuestion:   body,
					CanonicalQueryVi:   questionTitle,
					NormalizedQueryKey: normalizeQuestionKey(questionTitle) + "-" + uuid.NewString()[:6],
					SearchIntent:       "troubleshooting",
					Status:             "discovered",
					MonetizationNote:   "Từ bình luận Hỏi thêm trên bài: " + art.Title,
				})
				if tErr == nil {
					_ = qtx.LinkTopicSource(r.Context(), sqlc.LinkTopicSourceParams{
						TopicID:   topic.ID,
						RawItemID: rawItem.ID,
					})
					linkedTopicID = pgtype.UUID{Bytes: topic.ID, Valid: true}
				}
			}
		}
	} else {
		// Route "Báo nội dung sai hoặc đã cũ" into that article's fact-check queue
		// AND immediately demote the article back to noindex until re-approved.
		rep, repErr := qtx.InsertErrorReport(r.Context(), sqlc.InsertErrorReportParams{
			SiteID:       art.SiteID,
			ArticleID:    art.ID,
			ReporterNote: body,
		})
		if repErr == nil {
			linkedErrorReportID = pgtype.UUID{Bytes: rep.ID, Valid: true}
		}
		_, _ = tx.Exec(r.Context(), `UPDATE articles SET index_status = 'noindex', updated_at = NOW() WHERE id = $1`, art.ID)
	}

	comment, err := qtx.InsertArticleComment(r.Context(), sqlc.InsertArticleCommentParams{
		SiteID:              art.SiteID,
		ArticleID:           art.ID,
		ParentID:            pgtype.UUID{},
		CommentType:         commentType,
		IsEditorialReply:    false,
		AuthorName:          authorName,
		AuthorEmail:         authorEmail,
		Body:                body,
		Status:              "pending",
		UpdatedArticle:      false,
		LinkedTopicID:       linkedTopicID,
		LinkedErrorReportID: linkedErrorReportID,
		IpHash:              ipHash,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "không thể lưu bình luận")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "không thể hoàn tất lưu bình luận")
		return
	}
	if commentType == "error_report" {
		s.RevalidateArticlePath(r.Context(), art.ClusterID, art.Slug)
	}

	// Never return author_email or ip_hash in public response
	writeJSON(w, http.StatusCreated, map[string]any{
		"comment": map[string]any{
			"id":           comment.ID,
			"article_id":   comment.ArticleID,
			"comment_type": comment.CommentType,
			"author_name":  comment.AuthorName,
			"body":         comment.Body,
			"status":       comment.Status,
			"created_at":   comment.CreatedAt,
		},
		"message": "Chúng tôi đã nhận được bình luận của bạn. Bình luận sẽ hiển thị sau khi được duyệt.",
	})
}

// --- Admin Comment Moderation Handlers ---

func (s *Service) HandleAdminListComments(w http.ResponseWriter, r *http.Request) {
	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "site not found")
		return
	}

	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	if statusFilter == "all" {
		statusFilter = ""
	}
	typeFilter := strings.TrimSpace(r.URL.Query().Get("type"))
	if typeFilter == "all" {
		typeFilter = ""
	}

	rows, err := s.queries.ListCommentsForAdmin(r.Context(), sqlc.ListCommentsForAdminParams{
		SiteID:       siteRow.ID,
		StatusFilter: statusFilter,
		TypeFilter:   typeFilter,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load comments")
		return
	}

	replyRows, _ := s.queries.ListEditorialRepliesForSite(r.Context(), siteRow.ID)
	repliesByParent := make(map[uuid.UUID][]EditorialReply)
	for _, rr := range replyRows {
		if !rr.ParentID.Valid {
			continue
		}
		pid := uuid.UUID(rr.ParentID.Bytes)
		repliesByParent[pid] = append(repliesByParent[pid], EditorialReply{
			ID:         rr.ID,
			AuthorName: rr.AuthorName,
			Body:       rr.Body,
			CreatedAt:  rr.CreatedAt,
		})
	}

	type adminCommentItem struct {
		sqlc.ListCommentsForAdminRow
		Replies []EditorialReply `json:"replies"`
	}
	items := make([]adminCommentItem, 0, len(rows))
	for _, row := range rows {
		reps := repliesByParent[row.ID]
		if reps == nil {
			reps = []EditorialReply{}
		}
		items = append(items, adminCommentItem{
			ListCommentsForAdminRow: row,
			Replies:                 reps,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"comments": items})
}

type moderateCommentRequest struct {
	Status         *string `json:"status"`
	UpdatedArticle *bool   `json:"updated_article"`
}

func (s *Service) HandleAdminModerateComment(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid comment id")
		return
	}

	existing, err := s.queries.GetArticleCommentByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "comment not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to load comment")
		return
	}

	var req moderateCommentRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	nextStatus := existing.Status
	if req.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*req.Status))
		if st != "pending" && st != "approved" && st != "rejected" && st != "spam" {
			writeJSONError(w, http.StatusBadRequest, "status must be pending, approved, rejected, or spam")
			return
		}
		nextStatus = st
	}

	nextUpdated := existing.UpdatedArticle
	if req.UpdatedArticle != nil {
		nextUpdated = *req.UpdatedArticle
	}

	updated, err := s.queries.UpdateArticleCommentModeration(r.Context(), sqlc.UpdateArticleCommentModerationParams{
		ID:             id,
		Status:         nextStatus,
		UpdatedArticle: nextUpdated,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to update comment")
		return
	}

	// If marked as "Đã cập nhật vào bài" and linked to an error report, resolve the error report
	if nextUpdated && existing.LinkedErrorReportID.Valid {
		_, _ = s.queries.UpdateErrorReportStatus(r.Context(), sqlc.UpdateErrorReportStatusParams{
			ID:     uuid.UUID(existing.LinkedErrorReportID.Bytes),
			Status: "resolved",
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"comment": updated})
}

type replyCommentRequest struct {
	Body               string `json:"body"`
	MarkUpdatedArticle bool   `json:"mark_updated_article"`
}

func (s *Service) HandleAdminReplyComment(w http.ResponseWriter, r *http.Request) {
	parentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid comment id")
		return
	}

	parent, err := s.queries.GetArticleCommentByID(r.Context(), parentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "comment not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to load comment")
		return
	}

	var req replyCommentRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	body := strings.TrimSpace(req.Body)
	if len([]rune(body)) < 4 || len([]rune(body)) > 2000 {
		writeJSONError(w, http.StatusBadRequest, "reply body must be between 4 and 2000 characters")
		return
	}

	// Ensure parent comment is approved when replying
	if parent.Status != "approved" || (req.MarkUpdatedArticle && !parent.UpdatedArticle) {
		updatedFlag := parent.UpdatedArticle || req.MarkUpdatedArticle
		_, _ = s.queries.UpdateArticleCommentModeration(r.Context(), sqlc.UpdateArticleCommentModerationParams{
			ID:             parent.ID,
			Status:         "approved",
			UpdatedArticle: updatedFlag,
		})
		if req.MarkUpdatedArticle && parent.LinkedErrorReportID.Valid {
			_, _ = s.queries.UpdateErrorReportStatus(r.Context(), sqlc.UpdateErrorReportStatusParams{
				ID:     uuid.UUID(parent.LinkedErrorReportID.Bytes),
				Status: "resolved",
			})
		}
	}

	reply, err := s.queries.InsertArticleComment(r.Context(), sqlc.InsertArticleCommentParams{
		SiteID:              parent.SiteID,
		ArticleID:           parent.ArticleID,
		ParentID:            pgtype.UUID{Bytes: parent.ID, Valid: true},
		CommentType:         parent.CommentType,
		IsEditorialReply:    true,
		AuthorName:          "Hỏi Đúng Chỗ",
		AuthorEmail:         "",
		Body:                body,
		Status:              "approved",
		UpdatedArticle:      false,
		LinkedTopicID:       pgtype.UUID{},
		LinkedErrorReportID: pgtype.UUID{},
		IpHash:              "",
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to save reply")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{"reply": reply})
}

// --- Public Curated Homepage Handler (max ~15 articles) ---

func (s *Service) HandlePublicHomepage(w http.ResponseWriter, r *http.Request) {
	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "site not found")
		return
	}

	allArticles, err := s.queries.ListPublishedArticlesBySite(r.Context(), sqlc.ListPublishedArticlesBySiteParams{
		SiteID:      siteRow.ID,
		ClusterSlug: "",
		SearchQuery: "",
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load homepage articles")
		return
	}

	clusters, err := s.queries.ListClustersBySite(r.Context(), siteRow.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load clusters")
		return
	}

	var featured *sqlc.ListPublishedArticlesBySiteRow
	curated := make([]sqlc.ListPublishedArticlesBySiteRow, 0, 3)

	if len(allArticles) > 0 {
		f := allArticles[0]
		featured = &f
		// Pick up to 3 curated articles (preferring distinct clusters for editorial breadth)
		usedCluster := map[string]bool{f.ClusterSlug: true}
		pickedID := map[uuid.UUID]bool{f.ID: true}
		for _, a := range allArticles[1:] {
			if len(curated) >= 3 {
				break
			}
			if !usedCluster[a.ClusterSlug] {
				curated = append(curated, a)
				usedCluster[a.ClusterSlug] = true
				pickedID[a.ID] = true
			}
		}
		for _, a := range allArticles[1:] {
			if len(curated) >= 3 {
				break
			}
			if !pickedID[a.ID] {
				curated = append(curated, a)
				pickedID[a.ID] = true
			}
		}
	}

	// Build 4 category blocks (canonical order) with up to 3 latest titles each
	canonicalOrder := map[string]int{
		"email-workspace":   1,
		"ban-hang-quoc-te":  2,
		"tu-dong-hoa":       3,
		"wordpress-hosting": 4,
	}

	byCluster := make(map[string][]sqlc.ListPublishedArticlesBySiteRow)
	for _, a := range allArticles {
		byCluster[a.ClusterSlug] = append(byCluster[a.ClusterSlug], a)
	}

	type categoryBlock struct {
		Slug                  string                                `json:"slug"`
		Name                  string                                `json:"name"`
		Description           string                                `json:"description"`
		PublishedArticleCount int32                                 `json:"published_article_count"`
		IsIndexable           bool                                  `json:"is_indexable"`
		Articles              []sqlc.ListPublishedArticlesBySiteRow `json:"articles"`
	}

	orderedClusters := make([]sqlc.Cluster, 0, 4)
	for _, c := range clusters {
		if _, ok := canonicalOrder[c.Slug]; ok && c.Status != "killed" {
			orderedClusters = append(orderedClusters, c)
		}
	}
	// Simple insertion sort by canonical order
	for i := 1; i < len(orderedClusters); i++ {
		for j := i; j > 0 && canonicalOrder[orderedClusters[j].Slug] < canonicalOrder[orderedClusters[j-1].Slug]; j-- {
			orderedClusters[j], orderedClusters[j-1] = orderedClusters[j-1], orderedClusters[j]
		}
	}

	blocks := make([]categoryBlock, 0, len(orderedClusters))
	for _, c := range orderedClusters {
		list := byCluster[c.Slug]
		if len(list) > 3 {
			list = list[:3]
		}
		if list == nil {
			list = []sqlc.ListPublishedArticlesBySiteRow{}
		}
		minThreshold := maxInt32(c.MinPublishedArticles, siteRow.HubMinPublishedArticles)
		blocks = append(blocks, categoryBlock{
			Slug:                  c.Slug,
			Name:                  c.Name,
			Description:           c.Description,
			PublishedArticleCount: c.PublishedArticleCount,
			IsIndexable:           c.Status != "killed" && c.PublishedArticleCount >= minThreshold,
			Articles:              list,
		})
	}

	var featuredPayload any
	if featured != nil {
		refCount := 0
		if s.pool != nil {
			_ = s.pool.QueryRow(r.Context(), `SELECT jsonb_array_length(references_json) FROM articles WHERE id = $1`, featured.ID).Scan(&refCount)
		}
		type featuredWithCount struct {
			sqlc.ListPublishedArticlesBySiteRow
			ReferencesCount int `json:"references_count"`
		}
		featuredPayload = featuredWithCount{
			ListPublishedArticlesBySiteRow: *featured,
			ReferencesCount:                refCount,
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"featured":   featuredPayload,
		"curated":    curated,
		"categories": blocks,
	})
}

func parsePositiveInt(raw string, def, max int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 1 {
		return def
	}
	if max > 0 && n > max {
		return max
	}
	return n
}
