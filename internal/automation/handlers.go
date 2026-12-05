package automation

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/orca/query-forge/internal/ai"
	"github.com/orca/query-forge/internal/analytics"
	"github.com/orca/query-forge/internal/auth"
	"github.com/orca/query-forge/internal/pipeline"
	"github.com/orca/query-forge/internal/scoring"
)

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

// HandleGetDashboard serves GET /api/admin/automation/dashboard — the owner's
// unified daily screen combining status, quota, spend, pending review, QA flagged,
// needs update, pending comments, scored topic queue, cluster GSC status, and run logs.
func (s *Service) HandleGetDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	siteRow, err := s.defaultSite(ctx)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "site not found")
		return
	}

	cfg := s.GetSettings(ctx)
	quota := s.EvaluateQuota(ctx, cfg, time.Now())
	ks := s.EvaluateAndEnforceKillSwitch(ctx, 0)
	cfg = s.GetSettings(ctx) // reload in case kill switch just paused it
	aiSpend, serpSpend := s.ComputeMonthToDateSpend(ctx, cfg.Timezone)

	window := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("window")))
	if window != "day90" && window != "day60" {
		if quota.DaysSinceLaunch >= 90 {
			window = "day90"
		} else {
			window = "day60"
		}
	}

	// 1. Load articles for "Chờ duyệt" (noindex), "Bị QA gắn cờ", and "Cần cập nhật"
	type dashboardArticle struct {
		ID                      uuid.UUID                  `json:"id"`
		Slug                    string                     `json:"slug"`
		ClusterID               uuid.UUID                  `json:"cluster_id"`
		ClusterSlug             string                     `json:"cluster_slug"`
		ClusterName             string                     `json:"cluster_name"`
		Title                   string                     `json:"title"`
		MetaDescription         string                     `json:"meta_description"`
		DirectAnswer            string                     `json:"direct_answer"`
		ScopeLimitations        string                     `json:"scope_limitations"`
		BodyMarkdown            string                     `json:"body_markdown"`
		References              []ai.ReferenceItem         `json:"references_json"`
		Status                  string                     `json:"status"`
		IndexStatus             string                     `json:"index_status"`
		DraftProvider           string                     `json:"draft_provider"`
		DraftModel              string                     `json:"draft_model"`
		QAProvider              string                     `json:"qa_provider"`
		QAModel                 string                     `json:"qa_model"`
		ClaimMap                []pipeline.ClaimEntry      `json:"claim_map_json"`
		TopClaims               []pipeline.ClaimEntry      `json:"top_claims"`
		QAFlags                 []pipeline.QAFlag          `json:"qa_flags_json"`
		UnresolvedBlockingFlags int                        `json:"unresolved_blocking_flags"`
		HumanClaimChecks        []pipeline.HumanClaimCheck `json:"human_claim_checks_json"`
		NeedsRefresh            bool                       `json:"needs_refresh"`
		RefreshReason           string                     `json:"refresh_reason"`
		OpenErrorReports        int                        `json:"open_error_reports"`
		OwnerRewriteCount       int                        `json:"owner_rewrite_count"`
		RejectedMode            string                     `json:"rejected_mode"`
		LatestQAScore           int                        `json:"latest_qa_score"`
		LatestQAPassed          bool                       `json:"latest_qa_passed"`
		LatestQAFindings        []string                   `json:"latest_qa_findings"`
		UpdatedAt               time.Time                  `json:"updated_at"`
	}

	pendingReview := []dashboardArticle{}
	qaFlagged := []dashboardArticle{}
	needsUpdate := []dashboardArticle{}

	arows, err := s.pool.Query(ctx, `
		SELECT a.id, a.slug, a.cluster_id, c.slug, c.name, a.title, a.meta_description,
		       a.direct_answer, a.scope_limitations, a.body_markdown, a.references_json,
		       a.status, a.index_status, a.draft_provider, a.draft_model, a.qa_provider, a.qa_model,
		       a.claim_map_json, a.qa_flags_json, a.human_claim_checks_json,
		       a.needs_refresh, a.refresh_reason, a.owner_rewrite_count, a.rejected_mode, a.updated_at,
		       COALESCE((SELECT COUNT(*)::int FROM error_reports er WHERE er.article_id = a.id AND er.status = 'open'), 0),
		       COALESCE((SELECT qr.quality_score FROM qa_reviews qr WHERE qr.article_id = a.id ORDER BY qr.created_at DESC LIMIT 1), 0),
		       COALESCE((SELECT qr.passed FROM qa_reviews qr WHERE qr.article_id = a.id ORDER BY qr.created_at DESC LIMIT 1), false),
		       COALESCE((SELECT qr.findings_json FROM qa_reviews qr WHERE qr.article_id = a.id ORDER BY qr.created_at DESC LIMIT 1), '[]'::jsonb)
		FROM articles a
		JOIN clusters c ON c.id = a.cluster_id
		WHERE a.site_id = $1 AND a.rejected_mode = ''
		ORDER BY a.updated_at DESC
	`, siteRow.ID)
	if err == nil {
		defer arows.Close()
		for arows.Next() {
			var it dashboardArticle
			var refsRaw, claimsRaw, flagsRaw, checksRaw, findingsRaw []byte
			if arows.Scan(
				&it.ID, &it.Slug, &it.ClusterID, &it.ClusterSlug, &it.ClusterName, &it.Title, &it.MetaDescription,
				&it.DirectAnswer, &it.ScopeLimitations, &it.BodyMarkdown, &refsRaw,
				&it.Status, &it.IndexStatus, &it.DraftProvider, &it.DraftModel, &it.QAProvider, &it.QAModel,
				&claimsRaw, &flagsRaw, &checksRaw,
				&it.NeedsRefresh, &it.RefreshReason, &it.OwnerRewriteCount, &it.RejectedMode, &it.UpdatedAt,
				&it.OpenErrorReports, &it.LatestQAScore, &it.LatestQAPassed, &findingsRaw,
			) != nil {
				continue
			}
			_ = json.Unmarshal(refsRaw, &it.References)
			if it.References == nil {
				it.References = []ai.ReferenceItem{}
			}
			it.ClaimMap = pipeline.ParseClaimMap(claimsRaw)
			if it.ClaimMap == nil {
				it.ClaimMap = []pipeline.ClaimEntry{}
			}
			it.TopClaims = pipeline.SelectTopClaimsForReview(it.ClaimMap, 3)
			if it.TopClaims == nil {
				it.TopClaims = []pipeline.ClaimEntry{}
			}
			it.QAFlags = pipeline.ParseQAFlags(flagsRaw)
			if it.QAFlags == nil {
				it.QAFlags = []pipeline.QAFlag{}
			}
			it.UnresolvedBlockingFlags = pipeline.CountUnresolvedBlockingFlags(flagsRaw)
			it.HumanClaimChecks = pipeline.ParseHumanClaimChecks(checksRaw)
			if it.HumanClaimChecks == nil {
				it.HumanClaimChecks = []pipeline.HumanClaimCheck{}
			}
			_ = json.Unmarshal(findingsRaw, &it.LatestQAFindings)
			if it.LatestQAFindings == nil {
				it.LatestQAFindings = []string{}
			}

			if it.Status == "published" && it.IndexStatus == "noindex" {
				pendingReview = append(pendingReview, it)
			}
			if it.UnresolvedBlockingFlags > 0 {
				qaFlagged = append(qaFlagged, it)
			}
			if it.NeedsRefresh || it.OpenErrorReports > 0 {
				needsUpdate = append(needsUpdate, it)
			}
		}
	}

	// 2. "Bình luận chờ duyệt"
	type pendingComment struct {
		ID           uuid.UUID `json:"id"`
		ArticleID    uuid.UUID `json:"article_id"`
		ArticleTitle string    `json:"article_title"`
		ArticleSlug  string    `json:"article_slug"`
		ClusterSlug  string    `json:"cluster_slug"`
		CommentType  string    `json:"comment_type"`
		AuthorName   string    `json:"author_name"`
		Body         string    `json:"body"`
		Status       string    `json:"status"`
		CreatedAt    time.Time `json:"created_at"`
	}
	pendingComments := []pendingComment{}
	if crows, cErr := s.pool.Query(ctx, `
		SELECT ac.id, ac.article_id, a.title, a.slug, c.slug, ac.comment_type, ac.author_name, ac.body, ac.status, ac.created_at
		FROM article_comments ac
		JOIN articles a ON a.id = ac.article_id
		JOIN clusters c ON c.id = a.cluster_id
		WHERE ac.site_id = $1 AND ac.status = 'pending' AND ac.is_editorial_reply = FALSE
		ORDER BY (ac.comment_type = 'error_report') DESC, ac.created_at DESC
		LIMIT 40
	`, siteRow.ID); cErr == nil {
		defer crows.Close()
		for crows.Next() {
			var pc pendingComment
			if crows.Scan(&pc.ID, &pc.ArticleID, &pc.ArticleTitle, &pc.ArticleSlug, &pc.ClusterSlug, &pc.CommentType, &pc.AuthorName, &pc.Body, &pc.Status, &pc.CreatedAt) == nil {
				pendingComments = append(pendingComments, pc)
			}
		}
	}

	// 3. "Hàng chờ chủ đề" (scored topics with breakdown + provenance + pin/skip/block)
	type queuedTopic struct {
		ID                    uuid.UUID                 `json:"id"`
		ClusterID             uuid.UUID                 `json:"cluster_id"`
		ClusterSlug           string                    `json:"cluster_slug"`
		ClusterName           string                    `json:"cluster_name"`
		CanonicalQueryVI      string                    `json:"canonical_query_vi"`
		OriginalQuestion      string                    `json:"original_question"`
		Status                string                    `json:"status"`
		TotalScore            int                       `json:"total_score"`
		Confidence            string                    `json:"confidence"`
		RoutingBucket         string                    `json:"routing_bucket"`
		GatesPassed           bool                      `json:"gates_passed"`
		Breakdown             []scoring.FactorBreakdown `json:"breakdown_json"`
		Pinned                bool                      `json:"pinned"`
		Skipped               bool                      `json:"skipped"`
		Blocked               bool                      `json:"blocked"`
		UpdateTargetArticleID *uuid.UUID                `json:"update_target_article_id,omitempty"`
		SimilarityScore       float64                   `json:"similarity_score"`
		UpdatedAt             time.Time                 `json:"updated_at"`
	}
	topicQueue := []queuedTopic{}
	if trows, tErr := s.pool.Query(ctx, `
		SELECT t.id, t.cluster_id, c.slug, c.name, t.canonical_query_vi, t.original_question, t.status,
		       COALESCE(sa.total_score, 0)::int, COALESCE(sa.confidence, ''), COALESCE(sa.routing_bucket, ''),
		       COALESCE(sa.gates_passed, false), COALESCE(sa.breakdown_json, '[]'::jsonb),
		       t.pinned, t.skipped, t.blocked, t.update_target_article_id, t.similarity_score, t.updated_at
		FROM topics t
		JOIN clusters c ON c.id = t.cluster_id
		LEFT JOIN topic_seo_analyses sa ON sa.topic_id = t.id
		LEFT JOIN articles a ON a.topic_id = t.id
		WHERE t.site_id = $1 AND a.id IS NULL AND t.status <> 'merged'
		ORDER BY t.pinned DESC, t.blocked ASC, t.skipped ASC, COALESCE(sa.total_score, 0) DESC, t.updated_at DESC
		LIMIT 60
	`, siteRow.ID); tErr == nil {
		defer trows.Close()
		for trows.Next() {
			var qt queuedTopic
			var bdRaw []byte
			if trows.Scan(
				&qt.ID, &qt.ClusterID, &qt.ClusterSlug, &qt.ClusterName, &qt.CanonicalQueryVI, &qt.OriginalQuestion, &qt.Status,
				&qt.TotalScore, &qt.Confidence, &qt.RoutingBucket, &qt.GatesPassed, &bdRaw,
				&qt.Pinned, &qt.Skipped, &qt.Blocked, &qt.UpdateTargetArticleID, &qt.SimilarityScore, &qt.UpdatedAt,
			) == nil {
				_ = json.Unmarshal(bdRaw, &qt.Breakdown)
				if qt.Breakdown == nil {
					qt.Breakdown = []scoring.FactorBreakdown{}
				}
				topicQueue = append(topicQueue, qt)
			}
		}
	}

	// 4. "Theo cụm" (per-cluster published/indexed, GSC impressions/clicks/CTR, SCALE/WATCH/KILL)
	clusters := s.loadClusterSummary(ctx, siteRow.ID, window)

	// 5. "Nhật ký chạy" (runs + avg cost/article)
	runs := s.ListRuns(ctx, 25)
	var avgCostPerArticle float64
	_ = s.pool.QueryRow(ctx, `
		SELECT COALESCE(AVG(sub.cost), 0)::double precision
		FROM (
			SELECT ref_id, SUM(cost_usd) AS cost
			FROM api_spend_logs
			WHERE ref_id <> ''
			GROUP BY ref_id
		) sub
	`).Scan(&avgCostPerArticle)

	writeJSON(w, http.StatusOK, map[string]any{
		"settings": cfg,
		"quota":    quota,
		"kill_switch": ks,
		"spend": map[string]any{
			"month_ai_usd":         aiSpend,
			"month_ai_cap_usd":     cfg.KSMonthlyAICapUSD,
			"month_serp_usd":       serpSpend,
			"month_serp_cap_usd":   cfg.KSMonthlySERPCapUSD,
			"avg_cost_per_article": avgCostPerArticle,
		},
		"window":           window,
		"pending_review":   pendingReview,
		"qa_flagged":       qaFlagged,
		"needs_update":     needsUpdate,
		"pending_comments": pendingComments,
		"topic_queue":      topicQueue,
		"clusters":         clusters,
		"runs":             runs,
	})
}

type clusterDashboardRow struct {
	ClusterID         string  `json:"cluster_id"`
	ClusterSlug       string  `json:"cluster_slug"`
	ClusterName       string  `json:"cluster_name"`
	PublishedCount    int     `json:"published_count"`
	IndexedCount      int     `json:"indexed_count"`
	NoIndexCount      int     `json:"noindex_count"`
	Impressions       int64   `json:"impressions"`
	Clicks            int64   `json:"clicks"`
	CTRPct            float64 `json:"ctr_pct"`
	Decision          string  `json:"decision"`
	DecisionRationale string  `json:"decision_rationale"`
}

func (s *Service) loadClusterSummary(ctx context.Context, siteID uuid.UUID, window string) []clusterDashboardRow {
	clusters, err := s.queries.ListClustersBySite(ctx, siteID)
	if err != nil {
		return []clusterDashboardRow{}
	}
	minAgeDays := 21
	if window == "day90" {
		minAgeDays = 30
	}
	cutoff := time.Now().UTC().Add(-time.Duration(minAgeDays) * 24 * time.Hour)
	out := make([]clusterDashboardRow, 0, len(clusters))
	for _, c := range clusters {
		var pubCnt, idxCnt, noidxCnt, eligible, eligIndexed, eligImpr, eligClicks, eligTop10 int
		var impr, imprCurr, imprPrev, clicks, affClicks, affConv int64
		var avgRevMin float64
		_ = s.pool.QueryRow(ctx, `
			WITH pub AS (
				SELECT a.id, a.index_status, a.reviewer_minutes, (a.published_at <= $2) AS is_eligible
				FROM articles a
				WHERE a.cluster_id = $1 AND a.status = 'published' AND a.rejected_mode = ''
			), agg AS (
				SELECT p.id, p.index_status, p.is_eligible, p.reviewer_minutes,
				       COALESCE(BOOL_OR(m.is_indexed), p.index_status = 'index') AS is_idx,
				       COALESCE(SUM(m.impressions), 0)::bigint AS impr,
				       COALESCE(SUM(m.impressions) FILTER (WHERE m.metric_date >= CURRENT_DATE - 7), 0)::bigint AS impr_curr,
				       COALESCE(SUM(m.impressions) FILTER (WHERE m.metric_date >= CURRENT_DATE - 14 AND m.metric_date < CURRENT_DATE - 7), 0)::bigint AS impr_prev,
				       COALESCE(SUM(m.clicks), 0)::bigint AS clicks,
				       COALESCE(AVG(NULLIF(m.avg_position, 0)), 0)::double precision AS avg_pos,
				       COALESCE(SUM(m.affiliate_outbound_clicks), 0)::bigint AS aff_clicks,
				       COALESCE(SUM(m.affiliate_conversions), 0)::bigint AS aff_conv
				FROM pub p
				LEFT JOIN article_daily_metrics m ON m.article_id = p.id
				GROUP BY p.id, p.index_status, p.is_eligible, p.reviewer_minutes
			)
			SELECT
				COUNT(*)::int,
				COUNT(*) FILTER (WHERE index_status = 'index')::int,
				COUNT(*) FILTER (WHERE index_status = 'noindex')::int,
				COUNT(*) FILTER (WHERE is_eligible)::int,
				COUNT(*) FILTER (WHERE is_eligible AND is_idx)::int,
				COUNT(*) FILTER (WHERE is_eligible AND impr > 0)::int,
				COUNT(*) FILTER (WHERE is_eligible AND clicks > 0)::int,
				COUNT(*) FILTER (WHERE is_eligible AND avg_pos > 0 AND avg_pos <= 10)::int,
				COALESCE(SUM(impr), 0)::bigint,
				COALESCE(SUM(impr_curr), 0)::bigint,
				COALESCE(SUM(impr_prev), 0)::bigint,
				COALESCE(SUM(clicks), 0)::bigint,
				COALESCE(SUM(aff_clicks), 0)::bigint,
				COALESCE(SUM(aff_conv), 0)::bigint,
				COALESCE(AVG(NULLIF(reviewer_minutes, 0)), 0)::double precision
			FROM agg
		`, c.ID, cutoff).Scan(
			&pubCnt, &idxCnt, &noidxCnt, &eligible, &eligIndexed, &eligImpr, &eligClicks, &eligTop10,
			&impr, &imprCurr, &imprPrev, &clicks, &affClicks, &affConv, &avgRevMin,
		)

		cm := analytics.ClusterMetrics{
			ClusterID:        c.ID.String(),
			ClusterSlug:      c.Slug,
			ClusterName:      c.Name,
			ClusterStatus:    c.Status,
			TotalPublished:   pubCnt,
			EligibleArticles: eligible,
			Impressions:      impr,
			Clicks:           clicks,
			AvgReviewMinutes: avgRevMin,
		}
		if eligible > 0 {
			cm.IndexationRatePct = (float64(eligIndexed) / float64(eligible)) * 100
			cm.ArticlesWithImpressions = (float64(eligImpr) / float64(eligible)) * 100
			cm.ArticlesWithClicksPct = (float64(eligClicks) / float64(eligible)) * 100
			cm.PctTop10 = (float64(eligTop10) / float64(eligible)) * 100
		}
		if impr > 0 {
			cm.CTRPct = (float64(clicks) / float64(impr)) * 100
		}
		if imprPrev > 0 {
			cm.WoWImpressionGrowthPct = (float64(imprCurr-imprPrev) / float64(imprPrev)) * 100
		} else if imprCurr > 0 {
			cm.WoWImpressionGrowthPct = 100
		}
		if clicks > 0 {
			cm.AffiliateCTRPct = (float64(affClicks) / float64(clicks)) * 100
		}
		cm.AffiliateConversions = affConv

		dec, rat := analytics.EvaluateCluster(window, cm)
		out = append(out, clusterDashboardRow{
			ClusterID:         c.ID.String(),
			ClusterSlug:       c.Slug,
			ClusterName:       c.Name,
			PublishedCount:    pubCnt,
			IndexedCount:      idxCnt,
			NoIndexCount:      noidxCnt,
			Impressions:       impr,
			Clicks:            clicks,
			CTRPct:            cm.CTRPct,
			Decision:          dec,
			DecisionRationale: rat,
		})
	}
	return out
}

func (s *Service) HandleGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"settings":  s.GetSettings(r.Context()),
		"defaults":  DefaultSettings(),
		"changelog": s.ListSettingsChangelog(r.Context(), 40),
	})
}

func (s *Service) HandleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Settings Settings `json:"settings"`
		Reason   string   `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "JSON cấu hình không hợp lệ")
		return
	}
	var adminID pgtype.UUID
	adminName := "Admin"
	if adm, ok := auth.FromContext(r.Context()); ok {
		adminID = pgtype.UUID{Bytes: adm.ID, Valid: true}
		if strings.TrimSpace(adm.DisplayName) != "" {
			adminName = adm.DisplayName
		} else {
			adminName = adm.Email
		}
	}
	updated, err := s.UpdateSettings(r.Context(), body.Settings, adminID, adminName, body.Reason)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"settings":  updated,
		"changelog": s.ListSettingsChangelog(r.Context(), 40),
	})
}

func (s *Service) HandlePause(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&body)
	var adminID pgtype.UUID
	adminName := "Admin"
	if adm, ok := auth.FromContext(r.Context()); ok {
		adminID = pgtype.UUID{Bytes: adm.ID, Valid: true}
		adminName = adm.Email
	}
	updated, err := s.PausePipeline(r.Context(), adminID, adminName, body.Reason)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": updated})
}

func (s *Service) HandleResume(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	var adminID pgtype.UUID
	adminName := "Admin"
	if adm, ok := auth.FromContext(r.Context()); ok {
		adminID = pgtype.UUID{Bytes: adm.ID, Valid: true}
		adminName = adm.Email
	}
	updated, err := s.ResumePipeline(r.Context(), adminID, adminName, body.Reason)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": updated})
}

func (s *Service) HandleTriggerRun(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Stage  string `json:"stage"`
		DryRun bool   `json:"dry_run"`
		Sync   bool   `json:"sync"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	stage := strings.ToLower(strings.TrimSpace(body.Stage))
	if stage == "" {
		stage = "full_dry_run"
		body.DryRun = true
	}
	if body.Sync {
		run, err := s.RunStageSync(r.Context(), stage, body.DryRun)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"run": run})
		return
	}
	run, err := s.StartStageAsync(r.Context(), stage, body.DryRun)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"run": run})
}

func (s *Service) HandleGetRun(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid run id")
		return
	}
	run, err := s.GetRun(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "run not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run})
}

func (s *Service) HandleListRuns(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"runs": s.ListRuns(r.Context(), 30)})
}

// HandleTopicTriage supports owner actions in "Hàng chờ chủ đề": pin, unpin, skip, unskip, block, unblock.
func (s *Service) HandleTopicTriage(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid topic id")
		return
	}
	var body struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	var q string
	switch strings.ToLower(strings.TrimSpace(body.Action)) {
	case "pin":
		q = `UPDATE topics SET pinned = TRUE, skipped = FALSE, blocked = FALSE, updated_at = NOW() WHERE id = $1`
	case "unpin":
		q = `UPDATE topics SET pinned = FALSE, updated_at = NOW() WHERE id = $1`
	case "skip":
		q = `UPDATE topics SET skipped = TRUE, pinned = FALSE, updated_at = NOW() WHERE id = $1`
	case "unskip":
		q = `UPDATE topics SET skipped = FALSE, updated_at = NOW() WHERE id = $1`
	case "block":
		q = `UPDATE topics SET blocked = TRUE, pinned = FALSE, status = 'rejected', reject_reason = 'Bị chủ trang chặn thủ công trên dashboard', updated_at = NOW() WHERE id = $1`
	case "unblock":
		q = `UPDATE topics SET blocked = FALSE, status = 'analyzed', reject_reason = '', updated_at = NOW() WHERE id = $1`
	default:
		writeJSONError(w, http.StatusBadRequest, "action must be pin|unpin|skip|unskip|block|unblock")
		return
	}
	if _, err := s.pool.Exec(r.Context(), q, id); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// HandleRequestOwnerRewrite enforces max 2 rewrites (configurable), logs the note,
// and triggers an AI rewrite run via CLIRunnerService.
func (s *Service) HandleRequestOwnerRewrite(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid article id")
		return
	}
	var body struct {
		Note string `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<15)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	note := strings.TrimSpace(body.Note)
	if note == "" {
		writeJSONError(w, http.StatusBadRequest, "vui lòng nhập ghi chú yêu cầu viết lại")
		return
	}
	cfg := s.GetSettings(r.Context())
	var currentRewrites int
	if err := s.pool.QueryRow(r.Context(), `SELECT owner_rewrite_count FROM articles WHERE id = $1`, id).Scan(&currentRewrites); err != nil {
		writeJSONError(w, http.StatusNotFound, "article not found")
		return
	}
	if currentRewrites >= cfg.MaxOwnerRewrites {
		writeJSONError(w, http.StatusConflict, "Bài viết đã đạt giới hạn viết lại tối đa ("+string(rune('0'+cfg.MaxOwnerRewrites))+" lần). Hãy sửa thủ công hoặc từ chối bài.")
		return
	}
	if s.cliSvc == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "AI runner chưa sẵn sàng")
		return
	}
	var createdBy pgtype.UUID
	if adm, ok := auth.FromContext(r.Context()); ok {
		createdBy = pgtype.UUID{Bytes: adm.ID, Valid: true}
	}
	run, err := s.cliSvc.StartArticleRevision(r.Context(), id, note, "", "", nil, createdBy)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	_, _ = s.pool.Exec(r.Context(), `UPDATE articles SET owner_rewrite_count = owner_rewrite_count + 1, index_status = 'noindex', updated_at = NOW() WHERE id = $1`, id)
	writeJSON(w, http.StatusAccepted, map[string]any{
		"run":                 run,
		"owner_rewrite_count": currentRewrites + 1,
		"max_owner_rewrites":  cfg.MaxOwnerRewrites,
	})
}

// HandleRejectArticle handles owner "Từ chối" action from the review screen:
// either unpublish + return HTTP 410 Gone ("gone_410") or keep published as noindex ("keep_noindex").
func (s *Service) HandleRejectArticle(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid article id")
		return
	}
	var body struct {
		Mode   string `json:"mode"` // gone_410 | keep_noindex
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	mode := strings.ToLower(strings.TrimSpace(body.Mode))
	if mode != "gone_410" && mode != "keep_noindex" {
		writeJSONError(w, http.StatusBadRequest, "mode must be gone_410 or keep_noindex")
		return
	}
	var clusterID uuid.UUID
	var slug string
	if err := s.pool.QueryRow(r.Context(), `SELECT cluster_id, slug FROM articles WHERE id = $1`, id).Scan(&clusterID, &slug); err != nil {
		writeJSONError(w, http.StatusNotFound, "article not found")
		return
	}

	if mode == "gone_410" {
		_, err = s.pool.Exec(r.Context(), `
			UPDATE articles
			SET status = 'needs_revision', index_status = 'noindex', rejected_mode = 'gone_410', updated_at = NOW()
			WHERE id = $1
		`, id)
		if err == nil {
			_ = s.queries.RecountClusterPublishedArticles(r.Context(), clusterID)
		}
	} else {
		_, err = s.pool.Exec(r.Context(), `
			UPDATE articles
			SET index_status = 'noindex', rejected_mode = 'keep_noindex', updated_at = NOW()
			WHERE id = $1
		`, id)
	}
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.publishingSvc != nil {
		s.publishingSvc.RevalidateArticlePath(r.Context(), clusterID, slug)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "rejected_mode": mode})
}
