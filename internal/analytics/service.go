package analytics

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/site"
)

type Service struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
}

func NewService(pool *pgxpool.Pool, queries *sqlc.Queries) *Service {
	return &Service{pool: pool, queries: queries}
}

func (s *Service) HandleClusterAnalytics(w http.ResponseWriter, r *http.Request) {
	window := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("window")))
	if window != "day90" {
		window = "day60"
	}
	minAgeDays := 21
	if window == "day90" {
		minAgeDays = 30
	}

	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "site not found")
		return
	}
	clusters, err := s.queries.ListClustersBySite(r.Context(), siteRow.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load clusters")
		return
	}

	var (
		totalPublished int
		totalImpr      int64
		totalClicks    int64
		totalRevUSD    float64
		out            = make([]ClusterMetrics, 0, len(clusters))
	)

	for _, c := range clusters {
		cm, err := s.computeClusterMetrics(r.Context(), c, minAgeDays)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "failed to aggregate cluster metrics")
			return
		}
		cm.Decision, cm.DecisionRationale = EvaluateCluster(window, cm)
		totalPublished += cm.TotalPublished
		totalImpr += cm.Impressions
		totalClicks += cm.Clicks
		totalRevUSD += cm.AffiliateRevenueUSD
		out = append(out, cm)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"window":       window,
		"min_age_days": minAgeDays,
		"allowed_decisions": func() []string {
			if window == "day90" {
				return []string{"SCALE", "WATCH", "KILL"}
			}
			return []string{"SCALE", "WATCH"}
		}(),
		"kill_allowed": window == "day90",
		"gsc_caveat":   "Dữ liệu Google Search Console API có độ trễ 2-3 ngày và chỉ mang tính mẫu đại diện, không phải toàn bộ chỉ mục Google.",
		"kpis": map[string]any{
			"total_published":       totalPublished,
			"total_impressions":     totalImpr,
			"total_clicks":          totalClicks,
			"affiliate_revenue_usd": round2(totalRevUSD),
		},
		"clusters": out,
	})
}

func (s *Service) computeClusterMetrics(ctx context.Context, c sqlc.Cluster, minAgeDays int) (ClusterMetrics, error) {
	cm := ClusterMetrics{
		ClusterID:     c.ID.String(),
		ClusterSlug:   c.Slug,
		ClusterName:   c.Name,
		ClusterStatus: c.Status,
	}

	cutoff := time.Now().UTC().Add(-time.Duration(minAgeDays) * 24 * time.Hour)

	const q = `
WITH pub AS (
    SELECT a.id, a.topic_id, a.reviewer_minutes, a.published_at,
           (a.published_at <= $2) AS is_eligible
    FROM articles a
    WHERE a.cluster_id = $1 AND a.status = 'published'
),
agg_m AS (
    SELECT
        p.id,
        p.is_eligible,
        p.reviewer_minutes,
        COALESCE(BOOL_OR(m.is_indexed), false) AS indexed,
        COALESCE(SUM(m.impressions), 0)::bigint AS impr,
        COALESCE(SUM(m.impressions) FILTER (WHERE m.metric_date >= CURRENT_DATE - 7), 0)::bigint AS impr_curr_7d,
        COALESCE(SUM(m.impressions) FILTER (WHERE m.metric_date >= CURRENT_DATE - 14 AND m.metric_date < CURRENT_DATE - 7), 0)::bigint AS impr_prev_7d,
        COALESCE(SUM(m.clicks), 0)::bigint AS clicks,
        COALESCE(AVG(NULLIF(m.avg_position, 0)), 0)::double precision AS avg_pos,
        COALESCE(SUM(m.affiliate_outbound_clicks), 0)::bigint AS aff_clicks,
        COALESCE(SUM(m.affiliate_conversions), 0)::bigint AS aff_conv,
        COALESCE(SUM(m.affiliate_revenue_usd), 0)::double precision AS aff_rev,
        COALESCE((SELECT SUM(l.cost_usd) FROM api_spend_logs l WHERE l.ref_id = p.topic_id::text), 0)::double precision AS art_cost
    FROM pub p
    LEFT JOIN article_daily_metrics m ON m.article_id = p.id
    GROUP BY p.id, p.is_eligible, p.reviewer_minutes, p.topic_id
)
SELECT
    COUNT(*)::int AS total_pub,
    COUNT(*) FILTER (WHERE is_eligible)::int AS eligible,
    COUNT(*) FILTER (WHERE is_eligible AND indexed)::int AS eligible_indexed,
    COUNT(*) FILTER (WHERE is_eligible AND impr > 0)::int AS eligible_with_impr,
    COUNT(*) FILTER (WHERE is_eligible AND clicks > 0)::int AS eligible_with_clicks,
    COUNT(*) FILTER (WHERE is_eligible AND avg_pos > 0 AND avg_pos <= 20)::int AS eligible_top20,
    COUNT(*) FILTER (WHERE is_eligible AND avg_pos > 0 AND avg_pos <= 10)::int AS eligible_top10,
    COALESCE(SUM(impr), 0)::bigint,
    COALESCE(SUM(impr_curr_7d), 0)::bigint,
    COALESCE(SUM(impr_prev_7d), 0)::bigint,
    COALESCE(SUM(clicks), 0)::bigint,
    COALESCE(AVG(NULLIF(avg_pos, 0)), 0)::double precision,
    COALESCE(SUM(aff_clicks), 0)::bigint,
    COALESCE(SUM(aff_conv), 0)::bigint,
    COALESCE(SUM(aff_rev), 0)::double precision,
    COALESCE(AVG(NULLIF(reviewer_minutes, 0)), 0)::double precision,
    COALESCE(AVG(art_cost), 0)::double precision
FROM agg_m;`

	var (
		totalPub, eligible, eligIndexed, eligWithImpr, eligWithClicks, eligTop20, eligTop10 int
		impr, imprCurr7d, imprPrev7d, clicks, affClicks, affConv                            int64
		avgPos, affRev, avgReviewMin, avgCost                                               float64
	)

	err := s.pool.QueryRow(ctx, q, c.ID, cutoff).Scan(
		&totalPub, &eligible, &eligIndexed, &eligWithImpr, &eligWithClicks, &eligTop20, &eligTop10,
		&impr, &imprCurr7d, &imprPrev7d, &clicks, &avgPos, &affClicks, &affConv, &affRev, &avgReviewMin, &avgCost,
	)
	if err != nil {
		return cm, err
	}

	cm.TotalPublished = totalPub
	cm.EligibleArticles = eligible
	cm.Impressions = impr
	cm.Clicks = clicks
	cm.AvgPosition = round2(avgPos)
	cm.AffiliateOutboundClicks = affClicks
	cm.AffiliateConversions = affConv
	cm.AffiliateRevenueUSD = round2(affRev)
	cm.AvgReviewMinutes = round2(avgReviewMin)
	cm.AvgCostPerArticleUSD = round4(avgCost)

	if totalPub > 0 {
		cm.ImpressionsPerArticle = round2(float64(impr) / float64(totalPub))
		cm.RevenuePerArticleUSD = round2(affRev / float64(totalPub))
	}
	if eligible > 0 {
		cm.IndexationRatePct = round2(float64(eligIndexed) * 100 / float64(eligible))
		cm.ArticlesWithImpressions = round2(float64(eligWithImpr) * 100 / float64(eligible))
		cm.ArticlesWithClicksPct = round2(float64(eligWithClicks) * 100 / float64(eligible))
		cm.PctTop20 = round2(float64(eligTop20) * 100 / float64(eligible))
		cm.PctTop10 = round2(float64(eligTop10) * 100 / float64(eligible))
	}
	if impr > 0 {
		cm.CTRPct = round2(float64(clicks) * 100 / float64(impr))
	}
	if clicks > 0 {
		cm.AffiliateCTRPct = round2(float64(affClicks) * 100 / float64(clicks))
	}
	if imprPrev7d > 0 {
		cm.WoWImpressionGrowthPct = round2(float64(imprCurr7d-imprPrev7d) * 100 / float64(imprPrev7d))
	} else if imprCurr7d > 0 {
		cm.WoWImpressionGrowthPct = 100.0
	}
	return cm, nil
}

type ingestMetricRequest struct {
	ArticleID               string  `json:"article_id"`
	MetricDate              string  `json:"metric_date"` // YYYY-MM-DD
	IsIndexed               bool    `json:"is_indexed"`
	Impressions             int32   `json:"impressions"`
	Clicks                  int32   `json:"clicks"`
	AvgPosition             float64 `json:"avg_position"`
	AffiliateOutboundClicks int32   `json:"affiliate_outbound_clicks"`
	AffiliateConversions    int32   `json:"affiliate_conversions"`
	AffiliateRevenueUSD     float64 `json:"affiliate_revenue_usd"`
	DataSource              string  `json:"data_source"`
}

func (s *Service) HandleIngestMetric(w http.ResponseWriter, r *http.Request) {
	var req ingestMetricRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	artID, err := uuid.Parse(strings.TrimSpace(req.ArticleID))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid article_id")
		return
	}
	d, err := time.Parse("2006-01-02", strings.TrimSpace(req.MetricDate))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "metric_date must be YYYY-MM-DD")
		return
	}
	art, err := s.queries.GetArticleByID(r.Context(), artID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "article not found")
		return
	}
	ds := strings.TrimSpace(req.DataSource)
	if ds == "" {
		ds = "gsc_api"
	}
	row, err := s.queries.UpsertArticleDailyMetric(r.Context(), sqlc.UpsertArticleDailyMetricParams{
		SiteID:                  art.SiteID,
		ArticleID:               art.ID,
		MetricDate:              pgtype.Date{Time: d, Valid: true},
		IsIndexed:               req.IsIndexed,
		Impressions:             req.Impressions,
		Clicks:                  req.Clicks,
		AvgPosition:             req.AvgPosition,
		AffiliateOutboundClicks: req.AffiliateOutboundClicks,
		AffiliateConversions:    req.AffiliateConversions,
		AffiliateRevenueUsd:     req.AffiliateRevenueUSD,
		DataSource:              ds,
	})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"metric": row})
}

type riverJobView struct {
	ID          int64      `json:"id"`
	Kind        string     `json:"kind"`
	State       string     `json:"state"`
	Queue       string     `json:"queue"`
	Attempt     int        `json:"attempt"`
	MaxAttempts int        `json:"max_attempts"`
	CreatedAt   time.Time  `json:"created_at"`
	FinalizedAt *time.Time `json:"finalized_at,omitempty"`
	ErrorsCount int        `json:"errors_count"`
}

func (s *Service) HandleListJobs(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(), `
		SELECT id, kind, state::text, queue, attempt, max_attempts, created_at, finalized_at,
		       COALESCE(array_length(errors, 1), 0) AS errors_count
		FROM river_job
		ORDER BY id DESC
		LIMIT 50`)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to list jobs")
		return
	}
	defer rows.Close()

	jobs := make([]riverJobView, 0)
	for rows.Next() {
		var j riverJobView
		if err := rows.Scan(&j.ID, &j.Kind, &j.State, &j.Queue, &j.Attempt, &j.MaxAttempts, &j.CreatedAt, &j.FinalizedAt, &j.ErrorsCount); err == nil {
			jobs = append(jobs, j)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs})
}

func (s *Service) HandleRetryJob(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid job id")
		return
	}
	tag, err := s.pool.Exec(r.Context(), `
		UPDATE river_job
		SET state = 'available',
		    max_attempts = GREATEST(max_attempts, attempt + 1),
		    scheduled_at = now(),
		    finalized_at = NULL
		WHERE id = $1 AND state IN ('discarded', 'cancelled', 'retryable')`, id)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to retry job")
		return
	}
	if tag.RowsAffected() == 0 {
		writeJSONError(w, http.StatusConflict, "job is not in a retryable/discarded state")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"retried": true, "job_id": id})
}

func (s *Service) HandleOpsCosts(w http.ResponseWriter, r *http.Request) {
	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "site not found")
		return
	}
	summary, err := s.queries.SummarizeAPISpendBySite(r.Context(), siteRow.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to summarize spend")
		return
	}
	logs, _ := s.queries.ListRecentAPISpendLogs(r.Context(), siteRow.ID)
	prompts, _ := s.queries.ListPromptVersionsBySite(r.Context(), siteRow.ID)

	writeJSON(w, http.StatusOK, map[string]any{
		"summary": summary,
		"budgets": map[string]any{
			"daily_ai_budget_usd":   siteRow.DailyAiBudgetUsd,
			"daily_serp_budget_usd": siteRow.DailySerpBudgetUsd,
			"per_job_ai_budget_usd": siteRow.PerJobAiBudgetUsd,
		},
		"logs":    logs,
		"prompts": prompts,
	})
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}
