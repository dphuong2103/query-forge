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

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/orca/query-forge/internal/db"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/observability"
	"github.com/orca/query-forge/internal/publishing"
	"github.com/orca/query-forge/internal/site"
)

func TestReaderCommentsModerationAndPipelineRouting(t *testing.T) {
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

	q := sqlc.New(pool)
	sRow, err := q.GetSiteBySlug(ctx, site.DefaultSiteSlug)
	if err != nil {
		t.Fatalf("get default site: %v", err)
	}

	// Pick any published article
	published, err := q.ListPublishedArticlesBySite(ctx, sqlc.ListPublishedArticlesBySiteParams{
		SiteID:      sRow.ID,
		ClusterSlug: "",
		SearchQuery: "",
	})
	if err != nil || len(published) == 0 {
		t.Skip("no published article available for comment integration test")
	}
	articleID := published[0].ID

	svc := publishing.NewService(pool, q, observability.NewLogger("error", nil))
	r := chi.NewRouter()
	r.Get("/api/public/articles/{id}/comments", svc.HandlePublicListArticleComments)
	r.Post("/api/public/articles/{id}/comments", svc.HandlePublicCreateComment)
	r.Get("/api/admin/comments", svc.HandleAdminListComments)
	r.Patch("/api/admin/comments/{id}", svc.HandleAdminModerateComment)
	r.Post("/api/admin/comments/{id}/reply", svc.HandleAdminReplyComment)

	testIP := "198.51.100." + uuid.NewString()[:1]
	if testIP[len(testIP)-1] < '1' || testIP[len(testIP)-1] > '9' {
		testIP = "198.51.100.77"
	}
	uniqueIP := "198.51.100." + string(rune('1'+(time.Now().UnixNano()%9))) + string(rune('0'+(time.Now().UnixNano()/7%10)))

	var createdCommentIDs []uuid.UUID
	var createdTopicIDs []uuid.UUID
	var createdReportIDs []uuid.UUID
	t.Cleanup(func() {
		for _, id := range createdCommentIDs {
			_, _ = pool.Exec(context.Background(), "DELETE FROM article_comments WHERE parent_id = $1 OR id = $1", id)
		}
		for _, id := range createdTopicIDs {
			_, _ = pool.Exec(context.Background(), "DELETE FROM topics WHERE id = $1", id)
		}
		for _, id := range createdReportIDs {
			_, _ = pool.Exec(context.Background(), "DELETE FROM error_reports WHERE id = $1", id)
		}
	})

	// 1. Honeypot filled -> 400
	hpPayload, _ := json.Marshal(map[string]any{
		"comment_type": "question",
		"author_name":  "Spam Bot",
		"body":         "This is spam content from a bot.",
		"website":      "https://spam.example.com",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/public/articles/"+articleID.String()+"/comments", bytes.NewReader(hpPayload))
	req.RemoteAddr = uniqueIP + ":12345"
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("honeypot POST = %d, want 400", rec.Code)
	}

	// 2. Submit "Hỏi thêm" -> 201 pending + enters question queue with source='comment'
	qPayload, _ := json.Marshal(map[string]any{
		"comment_type": "question",
		"author_name":  "Nguyễn Văn Test",
		"author_email": "private-reader@example.com",
		"body":         "Mình làm tới bước 3 trên Cloudflare nhưng bản ghi DKIM chưa xác thực được.",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/public/articles/"+articleID.String()+"/comments", bytes.NewReader(qPayload))
	req.RemoteAddr = uniqueIP + ":12346"
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("question comment POST = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("private-reader@example.com")) {
		t.Fatalf("public response must NEVER expose author_email")
	}
	var qResp struct {
		Comment struct {
			ID     uuid.UUID `json:"id"`
			Status string    `json:"status"`
		} `json:"comment"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &qResp)
	createdCommentIDs = append(createdCommentIDs, qResp.Comment.ID)
	if qResp.Comment.Status != "pending" {
		t.Fatalf("expected pending status, got %q", qResp.Comment.Status)
	}

	dbComment, err := q.GetArticleCommentByID(ctx, qResp.Comment.ID)
	if err != nil {
		t.Fatalf("fetch comment from db: %v", err)
	}
	if !dbComment.LinkedTopicID.Valid {
		t.Fatalf("expected question comment to create a topic in question queue")
	}
	createdTopicIDs = append(createdTopicIDs, uuid.UUID(dbComment.LinkedTopicID.Bytes))

	// Verify topic source is 'comment'
	var srcPlatform string
	err = pool.QueryRow(ctx, `
		SELECT s.platform FROM topics t
		JOIN raw_items ri ON ri.id = t.primary_raw_item_id
		JOIN sources s ON s.id = ri.source_id
		WHERE t.id = $1`, uuid.UUID(dbComment.LinkedTopicID.Bytes)).Scan(&srcPlatform)
	if err != nil || srcPlatform != "comment" {
		t.Fatalf("expected linked topic source platform='comment', got %q (err=%v)", srcPlatform, err)
	}

	// 3. Submit "Báo nội dung sai hoặc đã cũ" -> 201 pending + enters error_reports fact-check queue + reverts article to noindex
	_, _ = pool.Exec(ctx, `UPDATE articles SET index_status = 'index' WHERE id = $1`, articleID)
	errPayload, _ := json.Marshal(map[string]any{
		"comment_type": "error_report",
		"author_name":  "Trần Thị Kiểm",
		"body":         "Giao diện Google Admin Console đã đổi tên mục Xác thực email sang mục mới.",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/public/articles/"+articleID.String()+"/comments", bytes.NewReader(errPayload))
	req.RemoteAddr = uniqueIP + ":12347"
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("error_report comment POST = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var errResp struct {
		Comment struct {
			ID uuid.UUID `json:"id"`
		} `json:"comment"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
	createdCommentIDs = append(createdCommentIDs, errResp.Comment.ID)

	dbErrComment, err := q.GetArticleCommentByID(ctx, errResp.Comment.ID)
	if err != nil || !dbErrComment.LinkedErrorReportID.Valid {
		t.Fatalf("expected error_report comment to create error_reports fact-check entry")
	}
	createdReportIDs = append(createdReportIDs, uuid.UUID(dbErrComment.LinkedErrorReportID.Bytes))

	var revertedIndexStatus string
	if err := pool.QueryRow(ctx, `SELECT index_status FROM articles WHERE id = $1`, articleID).Scan(&revertedIndexStatus); err != nil || revertedIndexStatus != "noindex" {
		t.Fatalf("expected error_report comment to revert index_status to 'noindex', got %q (err=%v)", revertedIndexStatus, err)
	}

	// 4. Before approval, neither comment appears on public GET
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/articles/"+articleID.String()+"/comments", nil))
	if bytes.Contains(rec.Body.Bytes(), []byte(qResp.Comment.ID.String())) {
		t.Fatalf("pending comment should not be visible publicly before moderation")
	}

	// 5. Admin approves + replies + marks updated_article on error report comment
	replyPayload, _ := json.Marshal(map[string]any{
		"body":                 "Cảm ơn bạn đã báo, chúng tôi đã kiểm tra và cập nhật hướng dẫn mới nhất.",
		"mark_updated_article": true,
	})
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/admin/comments/"+errResp.Comment.ID.String()+"/reply", bytes.NewReader(replyPayload)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("admin reply POST = %d, want 201: %s", rec.Code, rec.Body.String())
	}

	// Verify public GET now shows the approved comment with updated_article=true and reply, without email
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/articles/"+articleID.String()+"/comments", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("public list comments = %d, want 200", rec.Code)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("Trần Thị Kiểm")) || !bytes.Contains(rec.Body.Bytes(), []byte(`"updated_article":true`)) {
		t.Fatalf("expected approved comment with updated_article=true in public output: %s", rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("Cảm ơn bạn đã báo")) {
		t.Fatalf("expected editorial reply in public output: %s", rec.Body.String())
	}

	// 6. Rate limiting: submit 3 more (total 5) then 6th must return 429
	for i := 0; i < 4; i++ {
		p, _ := json.Marshal(map[string]any{
			"comment_type": "question",
			"author_name":  "Rate Limit Tester",
			"body":         "Kiểm tra giới hạn tốc độ gửi bình luận chống spam #" + uuid.NewString()[:6],
		})
		req = httptest.NewRequest(http.MethodPost, "/api/public/articles/"+articleID.String()+"/comments", bytes.NewReader(p))
		req.RemoteAddr = uniqueIP + ":12350"
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if i < 3 {
			if rec.Code != http.StatusCreated {
				t.Fatalf("comment #%d = %d, want 201: %s", i+3, rec.Code, rec.Body.String())
			}
			var tmp struct {
				Comment struct {
					ID uuid.UUID `json:"id"`
				} `json:"comment"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &tmp)
			createdCommentIDs = append(createdCommentIDs, tmp.Comment.ID)
			if c, e := q.GetArticleCommentByID(ctx, tmp.Comment.ID); e == nil && c.LinkedTopicID.Valid {
				createdTopicIDs = append(createdTopicIDs, uuid.UUID(c.LinkedTopicID.Bytes))
			}
		} else {
			if rec.Code != http.StatusTooManyRequests {
				t.Fatalf("6th comment from same IP = %d, want 429", rec.Code)
			}
		}
	}
}
