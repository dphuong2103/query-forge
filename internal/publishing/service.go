package publishing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/orca/query-forge/internal/ai"
	"github.com/orca/query-forge/internal/auth"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/jobs"
	"github.com/orca/query-forge/internal/pipeline"
	"github.com/orca/query-forge/internal/site"
)

var (
	ErrNotEligibleToPublish = errors.New("article must be approved (ready_to_publish) with a complete human fact-check checklist before publishing")
	ErrUnresolvedQAFlags    = errors.New("article has unresolved verification flags and cannot be published")
	ErrDailyPublishCapHit   = errors.New("daily publish cap reached for today")
)

type ProcessScheduledArgs struct{}

func (ProcessScheduledArgs) Kind() string { return "publishing.process_scheduled" }

func (ProcessScheduledArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.DefaultQueue, MaxAttempts: 2}
}

type Service struct {
	pool             *pgxpool.Pool
	queries          *sqlc.Queries
	logger           *slog.Logger
	revalidateURL    string
	revalidateSecret string
	httpClient       *http.Client
}

func NewService(pool *pgxpool.Pool, queries *sqlc.Queries, logger *slog.Logger) *Service {
	revURL := strings.TrimSpace(os.Getenv("WEB_REVALIDATE_URL"))
	revSecret := strings.TrimSpace(os.Getenv("ISR_REVALIDATE_SECRET"))
	if revURL == "" && revSecret != "" {
		if base := strings.TrimRight(strings.TrimSpace(os.Getenv("NEXT_PUBLIC_SITE_URL")), "/"); base != "" {
			revURL = base + "/api/revalidate"
		}
	}
	return &Service{
		pool:             pool,
		queries:          queries,
		logger:           logger,
		revalidateURL:    revURL,
		revalidateSecret: revSecret,
		httpClient:       &http.Client{Timeout: 5 * time.Second},
	}
}

func (s *Service) RegisterWorkers(workers *river.Workers) {
	river.AddWorker(workers, &processScheduledWorker{svc: s})
}

type processScheduledWorker struct {
	river.WorkerDefaults[ProcessScheduledArgs]
	svc *Service
}

func (w *processScheduledWorker) Work(ctx context.Context, _ *river.Job[ProcessScheduledArgs]) error {
	_, err := w.svc.ProcessDueScheduledArticles(ctx)
	return err
}

func (s *Service) ProcessDueScheduledArticles(ctx context.Context) (int, error) {
	due, err := s.queries.ListDueScheduledArticles(ctx)
	if err != nil {
		return 0, err
	}
	published := 0
	for _, item := range due {
		key := "sched:" + item.ID.String() + ":" + time.Now().UTC().Format("20060102")
		_, err := s.PublishArticle(ctx, item.ID, key, "Xuất bản tự động theo lịch hẹn đã phê duyệt.", item.ReviewerID)
		if err != nil {
			if errors.Is(err, ErrDailyPublishCapHit) {
				if s.logger != nil {
					s.logger.Info("scheduled_publish_paused_daily_cap", "article_id", item.ID.String())
				}
				break
			}
			if s.logger != nil {
				s.logger.Warn("scheduled_publish_failed", "article_id", item.ID.String(), "error", err.Error())
			}
			continue
		}
		published++
	}
	return published, nil
}

func (s *Service) triggerRevalidate(clusterSlug, articleSlug string) {
	if s.revalidateURL == "" || s.revalidateSecret == "" || s.httpClient == nil {
		return
	}
	paths := []string{"/", "/sitemap.xml", "/rss.xml"}
	if clusterSlug != "" {
		paths = append(paths, "/"+clusterSlug)
		if articleSlug != "" {
			paths = append(paths, "/"+clusterSlug+"/"+articleSlug)
		}
	}
	payload, err := json.Marshal(map[string]any{"paths": paths})
	if err != nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.revalidateURL, bytes.NewReader(payload))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Revalidate-Secret", s.revalidateSecret)
		resp, err := s.httpClient.Do(req)
		if err != nil {
			if s.logger != nil {
				s.logger.Warn("isr_revalidate_failed", "url", s.revalidateURL, "error", err.Error())
			}
			return
		}
		_ = resp.Body.Close()
	}()
}

// RevalidateArticlePath looks up the cluster slug and triggers ISR revalidation
// for the article, its cluster hub, homepage, and sitemap.
func (s *Service) RevalidateArticlePath(ctx context.Context, clusterID uuid.UUID, slug string) {
	clusterSlug := ""
	if c, err := s.queries.GetClusterByID(ctx, clusterID); err == nil {
		clusterSlug = c.Slug
	}
	s.triggerRevalidate(clusterSlug, slug)
}

// AutoPublishNoIndex publishes an article automatically in NOINDEX mode right
// after QA completes with zero unresolved blocking flags. Human approval (with
// the 3-claim verification gate) is still required to switch index_status -> 'index'.
func (s *Service) AutoPublishNoIndex(ctx context.Context, articleID uuid.UUID, publisherID pgtype.UUID) error {
	return s.autoPublish(ctx, articleID, publisherID, false)
}

// AutoPublishIndex publishes an article directly in public INDEX mode right after
// cross-vendor QA passes with zero unresolved blocking flags (hands-free mode).
func (s *Service) AutoPublishIndex(ctx context.Context, articleID uuid.UUID, publisherID pgtype.UUID) error {
	return s.autoPublish(ctx, articleID, publisherID, true)
}

func (s *Service) autoPublish(ctx context.Context, articleID uuid.UUID, publisherID pgtype.UUID, indexPublic bool) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	qtx := s.queries.WithTx(tx)

	art, err := qtx.GetArticleByID(ctx, articleID)
	if err != nil {
		return err
	}
	var flagsRaw, claimMapRaw []byte
	if err := tx.QueryRow(ctx, `SELECT qa_flags_json, claim_map_json FROM articles WHERE id = $1`, articleID).Scan(&flagsRaw, &claimMapRaw); err == nil {
		if pipeline.CountUnresolvedBlockingFlags(flagsRaw) > 0 {
			return ErrUnresolvedQAFlags
		}
	}

	if rep, rErr := qtx.GetResearchReportByTopicID(ctx, art.TopicID); rErr == nil {
		var sources []ai.ResearchSource
		var refs []ai.ReferenceItem
		_ = json.Unmarshal(rep.SourcesJson, &sources)
		_ = json.Unmarshal(art.ReferencesJson, &refs)
		for _, vc := range pipeline.ParseClaimMap(claimMapRaw) {
			if vc.Verified && strings.TrimSpace(vc.SourceURL) != "" {
				sources = append(sources, ai.ResearchSource{URL: vc.SourceURL})
			}
		}
		qa := pipeline.RunDeterministicQA(art.DirectAnswer, art.ScopeLimitations, art.BodyMarkdown, refs, sources)
		if !qa.Passed {
			return errors.New("deterministic QA failed: " + qa.RevisionRequest)
		}
	}

	nextVer, err := qtx.NextArticleVersionNumber(ctx, art.ID)
	if err != nil {
		return err
	}
	changeNote := "Tự động xuất bản chế độ noindex sau khi qua kiểm định QA tự động (chờ biên tập viên duyệt để lập chỉ mục)."
	indexVal := "noindex"
	idempPrefix := "autonoindex:"
	if indexPublic {
		changeNote = "Tự động xuất bản & lập chỉ mục công khai (INDEX) sau khi vượt qua kiểm định QA chéo hãng với 0 cờ chặn."
		indexVal = "index"
		idempPrefix = "autoindex:"
	}
	actionName := "publish"
	if art.PublishedAt.Valid {
		actionName = "update"
	}

	if _, err := qtx.InsertArticleVersion(ctx, sqlc.InsertArticleVersionParams{
		ArticleID:          art.ID,
		VersionNumber:      nextVer,
		Slug:               art.Slug,
		Title:              art.Title,
		MetaTitle:          art.MetaTitle,
		MetaDescription:    art.MetaDescription,
		DirectAnswer:       art.DirectAnswer,
		ScopeLimitations:   art.ScopeLimitations,
		BodyMarkdown:       art.BodyMarkdown,
		FaqJson:            art.FaqJson,
		ReferencesJson:     art.ReferencesJson,
		AffiliateToolsJson: art.AffiliateToolsJson,
		ChangeNote:         changeNote,
		PublishedBy:        publisherID,
	}); err != nil {
		return err
	}

	publishedArt, err := qtx.MarkArticlePublished(ctx, art.ID)
	if err != nil {
		return err
	}
	if indexPublic {
		if _, err := tx.Exec(ctx, `UPDATE articles SET index_status = 'index', updated_at = NOW() WHERE id = $1`, art.ID); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(ctx, `UPDATE articles SET index_status = $2 WHERE id = $1`, art.ID, indexVal); err != nil {
			return err
		}
	}
	if _, err := qtx.InsertPublishEvent(ctx, sqlc.InsertPublishEventParams{
		SiteID:           art.SiteID,
		ArticleID:        art.ID,
		IdempotencyKey:   idempPrefix + art.ID.String() + ":" + uuid.NewString(),
		Action:           actionName,
		IsInitialPublish: !art.PublishedAt.Valid,
	}); err != nil {
		return err
	}
	if err := qtx.RecountClusterPublishedArticles(ctx, art.ClusterID); err != nil {
		return err
	}
	clusterSlug := ""
	if c, cErr := qtx.GetClusterByID(ctx, art.ClusterID); cErr == nil {
		clusterSlug = c.Slug
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.triggerRevalidate(clusterSlug, publishedArt.Slug)
	return nil
}

type PublishResult struct {
	Article    sqlc.Article        `json:"article"`
	Version    sqlc.ArticleVersion `json:"version"`
	Idempotent bool                `json:"idempotent"`
}

func (s *Service) PublishArticle(ctx context.Context, articleID uuid.UUID, idempotencyKey, changeNote string, publisherID pgtype.UUID) (PublishResult, error) {
	if strings.TrimSpace(idempotencyKey) == "" {
		idempotencyKey = "pub:" + articleID.String() + ":" + uuid.NewString()
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return PublishResult{}, err
	}
	defer tx.Rollback(ctx)

	qtx := s.queries.WithTx(tx)

	// Idempotent check: if this exact publish key already succeeded, return current state cleanly.
	if ev, err := qtx.GetPublishEventByKey(ctx, idempotencyKey); err == nil && ev.ArticleID == articleID {
		art, aErr := qtx.GetArticleByID(ctx, articleID)
		if aErr != nil {
			return PublishResult{}, aErr
		}
		versions, _ := qtx.ListArticleVersions(ctx, articleID)
		var latest sqlc.ArticleVersion
		if len(versions) > 0 {
			v := versions[0]
			latest = sqlc.ArticleVersion{
				ID:                 v.ID,
				ArticleID:          v.ArticleID,
				VersionNumber:      v.VersionNumber,
				Slug:               v.Slug,
				Title:              v.Title,
				MetaTitle:          v.MetaTitle,
				MetaDescription:    v.MetaDescription,
				DirectAnswer:       v.DirectAnswer,
				ScopeLimitations:   v.ScopeLimitations,
				BodyMarkdown:       v.BodyMarkdown,
				FaqJson:            v.FaqJson,
				ReferencesJson:     v.ReferencesJson,
				AffiliateToolsJson: v.AffiliateToolsJson,
				ChangeNote:         v.ChangeNote,
				PublishedBy:        v.PublishedBy,
				PublishedAt:        v.PublishedAt,
			}
		}
		return PublishResult{Article: art, Version: latest, Idempotent: true}, nil
	}

	art, err := qtx.GetArticleByID(ctx, articleID)
	if err != nil {
		return PublishResult{}, err
	}

	// Hard gate: never publish an article with unresolved blocking QA/claim/recommendation flags.
	var flagsRaw []byte
	var currentIndexStatus string
	if err := tx.QueryRow(ctx, `SELECT qa_flags_json, index_status FROM articles WHERE id = $1`, articleID).Scan(&flagsRaw, &currentIndexStatus); err == nil {
		if pipeline.CountUnresolvedBlockingFlags(flagsRaw) > 0 {
			return PublishResult{}, ErrUnresolvedQAFlags
		}
	}

	if art.Status != "ready_to_publish" && art.Status != "scheduled" && art.Status != "published" {
		return PublishResult{}, ErrNotEligibleToPublish
	}

	var checklist pipeline.HumanChecklist
	if err := json.Unmarshal(art.HumanChecklistJson, &checklist); err != nil || !checklist.IsComplete() {
		return PublishResult{}, ErrNotEligibleToPublish
	}

	siteRow, err := qtx.GetSiteByID(ctx, art.SiteID)
	if err != nil {
		return PublishResult{}, err
	}

	isInitial := !art.PublishedAt.Valid
	if isInitial {
		todayCount, err := qtx.CountTodayInitialPublishes(ctx, art.SiteID)
		if err != nil {
			return PublishResult{}, err
		}
		if todayCount >= int64(siteRow.DailyPublishCap) {
			return PublishResult{}, ErrDailyPublishCapHit
		}
	}

	nextVer, err := qtx.NextArticleVersionNumber(ctx, art.ID)
	if err != nil {
		return PublishResult{}, err
	}
	if strings.TrimSpace(changeNote) == "" {
		if nextVer == 1 {
			changeNote = "Xuất bản bài viết gốc sau khi đối chiếu tài liệu chính thức."
		} else {
			changeNote = "Cập nhật nội dung và kiểm chứng lại nguồn tham khảo."
		}
	}

	ver, err := qtx.InsertArticleVersion(ctx, sqlc.InsertArticleVersionParams{
		ArticleID:          art.ID,
		VersionNumber:      nextVer,
		Slug:               art.Slug,
		Title:              art.Title,
		MetaTitle:          art.MetaTitle,
		MetaDescription:    art.MetaDescription,
		DirectAnswer:       art.DirectAnswer,
		ScopeLimitations:   art.ScopeLimitations,
		BodyMarkdown:       art.BodyMarkdown,
		FaqJson:            art.FaqJson,
		ReferencesJson:     art.ReferencesJson,
		AffiliateToolsJson: art.AffiliateToolsJson,
		ChangeNote:         strings.TrimSpace(changeNote),
		PublishedBy:        publisherID,
	})
	if err != nil {
		return PublishResult{}, err
	}

	publishedArt, err := qtx.MarkArticlePublished(ctx, art.ID)
	if err != nil {
		return PublishResult{}, err
	}

	action := "publish"
	if !isInitial {
		action = "update"
	}
	if _, err := qtx.InsertPublishEvent(ctx, sqlc.InsertPublishEventParams{
		SiteID:           art.SiteID,
		ArticleID:        art.ID,
		IdempotencyKey:   idempotencyKey,
		Action:           action,
		IsInitialPublish: isInitial,
	}); err != nil {
		return PublishResult{}, err
	}

	if err := qtx.RecountClusterPublishedArticles(ctx, art.ClusterID); err != nil {
		return PublishResult{}, err
	}

	clusterSlug := ""
	if c, cErr := qtx.GetClusterByID(ctx, art.ClusterID); cErr == nil {
		clusterSlug = c.Slug
	}

	if err := tx.Commit(ctx); err != nil {
		return PublishResult{}, err
	}
	s.triggerRevalidate(clusterSlug, publishedArt.Slug)
	return PublishResult{Article: publishedArt, Version: ver, Idempotent: false}, nil
}

func (s *Service) UnpublishArticle(ctx context.Context, articleID uuid.UUID) (sqlc.Article, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return sqlc.Article{}, err
	}
	defer tx.Rollback(ctx)
	qtx := s.queries.WithTx(tx)

	art, err := qtx.GetArticleByID(ctx, articleID)
	if err != nil {
		return sqlc.Article{}, err
	}
	updated, err := qtx.MarkArticleUnpublished(ctx, articleID)
	if err != nil {
		return sqlc.Article{}, err
	}
	_, _ = qtx.InsertPublishEvent(ctx, sqlc.InsertPublishEventParams{
		SiteID:           art.SiteID,
		ArticleID:        art.ID,
		IdempotencyKey:   "unpub:" + articleID.String() + ":" + uuid.NewString(),
		Action:           "unpublish",
		IsInitialPublish: false,
	})
	if err := qtx.RecountClusterPublishedArticles(ctx, art.ClusterID); err != nil {
		return sqlc.Article{}, err
	}
	clusterSlug := ""
	if c, cErr := qtx.GetClusterByID(ctx, art.ClusterID); cErr == nil {
		clusterSlug = c.Slug
	}
	if err := tx.Commit(ctx); err != nil {
		return sqlc.Article{}, err
	}
	s.triggerRevalidate(clusterSlug, art.Slug)
	return updated, nil
}

// --- Admin HTTP Handlers ---

type publishRequest struct {
	IdempotencyKey string `json:"idempotency_key"`
	ChangeNote     string `json:"change_note"`
}

func (s *Service) HandlePublishArticle(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid article id")
		return
	}
	var req publishRequest
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req)

	var pubBy pgtype.UUID
	if admin, ok := auth.FromContext(r.Context()); ok {
		pubBy = pgtype.UUID{Bytes: admin.ID, Valid: true}
	}

	res, err := s.PublishArticle(r.Context(), id, req.IdempotencyKey, req.ChangeNote, pubBy)
	if err != nil {
		switch {
		case errors.Is(err, ErrUnresolvedQAFlags):
			writeJSONError(w, http.StatusConflict, err.Error())
		case errors.Is(err, ErrNotEligibleToPublish):
			writeJSONError(w, http.StatusConflict, err.Error())
		case errors.Is(err, ErrDailyPublishCapHit):
			writeJSONError(w, http.StatusTooManyRequests, err.Error())
		case errors.Is(err, pgx.ErrNoRows):
			writeJSONError(w, http.StatusNotFound, "article not found")
		default:
			writeJSONError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type scheduleRequest struct {
	ScheduledFor string `json:"scheduled_for"`
}

func (s *Service) HandleScheduleArticle(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid article id")
		return
	}
	var req scheduleRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	ts, err := time.Parse(time.RFC3339, strings.TrimSpace(req.ScheduledFor))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "scheduled_for must be RFC3339 timestamp")
		return
	}
	art, err := s.queries.GetArticleByID(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "article not found")
		return
	}
	if art.Status != "ready_to_publish" && art.Status != "scheduled" {
		writeJSONError(w, http.StatusConflict, ErrNotEligibleToPublish.Error())
		return
	}
	updated, err := s.queries.MarkArticleScheduled(r.Context(), sqlc.MarkArticleScheduledParams{
		ID:           id,
		ScheduledFor: pgtype.Timestamptz{Time: ts.UTC(), Valid: true},
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to schedule article")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"article": updated})
}

func (s *Service) HandleUnpublishArticle(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid article id")
		return
	}
	updated, err := s.UnpublishArticle(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "article not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"article": updated})
}

func (s *Service) HandleAdminScheduleList(w http.ResponseWriter, r *http.Request) {
	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "site not found")
		return
	}
	items, err := s.queries.ListScheduledArticlesBySite(r.Context(), siteRow.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load schedule")
		return
	}
	todayCount, _ := s.queries.CountTodayInitialPublishes(r.Context(), siteRow.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"items":             items,
		"today_published":   todayCount,
		"daily_publish_cap": siteRow.DailyPublishCap,
		"auto_publish":      siteRow.AutoPublish,
	})
}

// --- Public Read-Only HTTP Handlers ---

func (s *Service) HandlePublicListArticles(w http.ResponseWriter, r *http.Request) {
	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "site not found")
		return
	}
	clusterSlug := strings.TrimSpace(r.URL.Query().Get("cluster"))
	searchQuery := strings.TrimSpace(r.URL.Query().Get("q"))

	rows, err := s.queries.ListPublishedArticlesBySite(r.Context(), sqlc.ListPublishedArticlesBySiteParams{
		SiteID:      siteRow.ID,
		ClusterSlug: clusterSlug,
		SearchQuery: searchQuery,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load articles")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"articles": rows})
}

func (s *Service) HandlePublicArticleDetail(w http.ResponseWriter, r *http.Request) {
	clusterSlug := strings.TrimSpace(chi.URLParam(r, "cluster"))
	articleSlug := strings.TrimSpace(chi.URLParam(r, "slug"))
	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "site not found")
		return
	}
	art, err := s.queries.GetPublishedArticleBySlug(r.Context(), sqlc.GetPublishedArticleBySlugParams{
		SiteID: siteRow.ID,
		Slug:   clusterSlug,
		Slug_2: articleSlug,
	})
	if err != nil {
		if s.pool != nil {
			var rejMode string
			if qErr := s.pool.QueryRow(r.Context(), `
				SELECT a.rejected_mode
				FROM articles a
				JOIN clusters c ON c.id = a.cluster_id
				WHERE a.site_id = $1 AND c.slug = $2 AND a.slug = $3
				LIMIT 1
			`, siteRow.ID, clusterSlug, articleSlug).Scan(&rejMode); qErr == nil && rejMode == "gone_410" {
				writeJSON(w, http.StatusGone, map[string]any{"error": "article permanently removed", "gone": true})
				return
			}
		}
		writeJSONError(w, http.StatusNotFound, "article not found")
		return
	}
	versions, _ := s.queries.ListArticleVersions(r.Context(), art.ID)
	commentRows, _ := s.queries.ListApprovedCommentsByArticle(r.Context(), art.ID)
	related, _ := s.queries.ListPublishedArticlesBySite(r.Context(), sqlc.ListPublishedArticlesBySiteParams{
		SiteID:      siteRow.ID,
		ClusterSlug: clusterSlug,
		SearchQuery: "",
	})
	filteredRelated := make([]sqlc.ListPublishedArticlesBySiteRow, 0, 3)
	for _, rel := range related {
		if rel.ID != art.ID && len(filteredRelated) < 3 {
			filteredRelated = append(filteredRelated, rel)
		}
	}

	indexStatus := "noindex"
	if s.pool != nil {
		_ = s.pool.QueryRow(r.Context(), `SELECT index_status FROM articles WHERE id = $1`, art.ID).Scan(&indexStatus)
		if indexStatus == "" {
			indexStatus = "noindex"
		}
	}
	var refs []ai.ReferenceItem
	_ = json.Unmarshal(art.ReferencesJson, &refs)

	type publicArticleWithIndex struct {
		sqlc.GetPublishedArticleBySlugRow
		IndexStatus     string `json:"index_status"`
		ReferencesCount int    `json:"references_count"`
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"article": publicArticleWithIndex{
			GetPublishedArticleBySlugRow: art,
			IndexStatus:                  indexStatus,
			ReferencesCount:              len(refs),
		},
		"versions": versions,
		"comments": groupPublicComments(commentRows),
		"related":  filteredRelated,
	})
}

func (s *Service) HandlePublicClusterHub(w http.ResponseWriter, r *http.Request) {
	clusterSlug := strings.TrimSpace(chi.URLParam(r, "cluster"))
	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "site not found")
		return
	}
	c, err := s.queries.GetClusterBySiteAndSlug(r.Context(), sqlc.GetClusterBySiteAndSlugParams{
		SiteID: siteRow.ID,
		Slug:   clusterSlug,
	})
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "cluster not found")
		return
	}
	page := parsePositiveInt(r.URL.Query().Get("page"), 1, 1000)
	perPage := parsePositiveInt(r.URL.Query().Get("per_page"), 12, 50)
	offset := int32((page - 1) * perPage)

	total, _ := s.queries.CountPublishedArticlesByCluster(r.Context(), sqlc.CountPublishedArticlesByClusterParams{
		SiteID: siteRow.ID,
		Slug:   clusterSlug,
	})
	articles, _ := s.queries.ListPublishedArticlesByClusterPaginated(r.Context(), sqlc.ListPublishedArticlesByClusterPaginatedParams{
		SiteID: siteRow.ID,
		Slug:   clusterSlug,
		Limit:  int32(perPage),
		Offset: offset,
	})
	if articles == nil {
		articles = []sqlc.ListPublishedArticlesByClusterPaginatedRow{}
	}
	totalPages := int((total + int64(perPage) - 1) / int64(perPage))
	if totalPages < 1 {
		totalPages = 1
	}

	minThreshold := maxInt32(c.MinPublishedArticles, siteRow.HubMinPublishedArticles)
	isIndexable := c.Status != "killed" && int32(total) >= minThreshold

	writeJSON(w, http.StatusOK, map[string]any{
		"cluster":      c,
		"articles":     articles,
		"page":         page,
		"per_page":     perPage,
		"total":        total,
		"total_pages":  totalPages,
		"is_indexable": isIndexable,
		"min_articles": minThreshold,
	})
}

func (s *Service) HandlePublicSitemap(w http.ResponseWriter, r *http.Request) {
	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "site not found")
		return
	}
	articles, _ := s.queries.ListPublishedArticlesBySite(r.Context(), sqlc.ListPublishedArticlesBySiteParams{
		SiteID:      siteRow.ID,
		ClusterSlug: "",
		SearchQuery: "",
	})
	hubs, _ := s.queries.ListPublicActiveHubsBySite(r.Context(), sqlc.ListPublicActiveHubsBySiteParams{
		SiteID:          siteRow.ID,
		SiteMinArticles: siteRow.HubMinPublishedArticles,
	})

	indexableArticleIDs := map[uuid.UUID]bool{}
	if s.pool != nil {
		if rows, qErr := s.pool.Query(r.Context(), `SELECT id FROM articles WHERE site_id = $1 AND status = 'published' AND index_status = 'index'`, siteRow.ID); qErr == nil {
			defer rows.Close()
			for rows.Next() {
				var aid uuid.UUID
				if rows.Scan(&aid) == nil {
					indexableArticleIDs[aid] = true
				}
			}
		}
	}

	type entry struct {
		Path    string    `json:"path"`
		LastMod time.Time `json:"last_mod"`
	}
	var entries []entry
	for _, h := range hubs {
		entries = append(entries, entry{Path: "/" + h.Slug, LastMod: h.UpdatedAt})
	}
	for _, a := range articles {
		if s.pool != nil && !indexableArticleIDs[a.ID] {
			continue
		}
		entries = append(entries, entry{Path: "/" + a.ClusterSlug + "/" + a.Slug, LastMod: a.UpdatedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

type errorReportRequest struct {
	Note string `json:"note"`
}

func (s *Service) HandlePublicReportError(w http.ResponseWriter, r *http.Request) {
	articleID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid article id")
		return
	}
	var req errorReportRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	note := strings.TrimSpace(req.Note)
	if len([]rune(note)) < 5 || len([]rune(note)) > 1000 {
		writeJSONError(w, http.StatusBadRequest, "note must be between 5 and 1000 characters")
		return
	}
	art, err := s.queries.GetArticleByID(r.Context(), articleID)
	if err != nil || art.Status != "published" {
		writeJSONError(w, http.StatusNotFound, "article not found")
		return
	}
	rep, err := s.queries.InsertErrorReport(r.Context(), sqlc.InsertErrorReportParams{
		SiteID:       art.SiteID,
		ArticleID:    art.ID,
		ReporterNote: note,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to record report")
		return
	}
	// Revert article to noindex until re-approved after a reader reports inaccurate/outdated content.
	if s.pool != nil {
		_, _ = s.pool.Exec(r.Context(), `UPDATE articles SET index_status = 'noindex', updated_at = NOW() WHERE id = $1`, art.ID)
	}
	s.RevalidateArticlePath(r.Context(), art.ClusterID, art.Slug)
	writeJSON(w, http.StatusCreated, map[string]any{"report": rep})
}

func (s *Service) HandlePublicListByTag(w http.ResponseWriter, r *http.Request) {
	rawTag := strings.TrimSpace(chi.URLParam(r, "tag"))
	if decoded, err := url.PathUnescape(rawTag); err == nil {
		rawTag = strings.TrimSpace(decoded)
	}
	tag := strings.ToLower(rawTag)
	if tag == "" {
		writeJSONError(w, http.StatusBadRequest, "tag is required")
		return
	}
	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "site not found")
		return
	}
	articles, err := s.queries.ListPublishedArticlesByTag(r.Context(), sqlc.ListPublishedArticlesByTagParams{
		SiteID: siteRow.ID,
		Tag:    tag,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load articles by tag")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tag":      tag,
		"articles": articles,
	})
}

func (s *Service) HandleListErrorReports(w http.ResponseWriter, r *http.Request) {
	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "site not found")
		return
	}
	reports, err := s.queries.ListErrorReportsBySite(r.Context(), siteRow.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load error reports")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reports": reports})
}

type updateErrorReportRequest struct {
	Status string `json:"status"`
}

func (s *Service) HandleUpdateErrorReport(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid report id")
		return
	}
	var req updateErrorReportRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	status := strings.TrimSpace(req.Status)
	if status != "open" && status != "resolved" {
		writeJSONError(w, http.StatusBadRequest, "status must be open or resolved")
		return
	}
	updated, err := s.queries.UpdateErrorReportStatus(r.Context(), sqlc.UpdateErrorReportStatusParams{
		ID:     id,
		Status: status,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "error report not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to update error report")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"report": updated})
}

func maxInt32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}
