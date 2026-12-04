package analytics

type ClusterMetrics struct {
	ClusterID               string  `json:"cluster_id"`
	ClusterSlug             string  `json:"cluster_slug"`
	ClusterName             string  `json:"cluster_name"`
	ClusterStatus           string  `json:"cluster_status"`
	TotalPublished          int     `json:"total_published"`
	EligibleArticles        int     `json:"eligible_articles"`
	IndexationRatePct       float64 `json:"indexation_rate_pct"`
	Impressions             int64   `json:"impressions"`
	ImpressionsPerArticle   float64 `json:"impressions_per_article"`
	ArticlesWithImpressions float64 `json:"articles_with_impressions_pct"`
	WoWImpressionGrowthPct  float64 `json:"wow_impression_growth_pct"`
	Clicks                  int64   `json:"clicks"`
	ArticlesWithClicksPct   float64 `json:"articles_with_clicks_pct"`
	CTRPct                  float64 `json:"ctr_pct"`
	AvgPosition             float64 `json:"avg_position"`
	PctTop20                float64 `json:"pct_top20"`
	PctTop10                float64 `json:"pct_top10"`
	AffiliateOutboundClicks int64   `json:"affiliate_outbound_clicks"`
	AffiliateCTRPct         float64 `json:"affiliate_ctr_pct"`
	AffiliateConversions    int64   `json:"affiliate_conversions"`
	AffiliateRevenueUSD     float64 `json:"affiliate_revenue_usd"`
	RevenuePerArticleUSD    float64 `json:"revenue_per_article_usd"`
	AvgReviewMinutes        float64 `json:"avg_review_minutes"`
	AvgCostPerArticleUSD    float64 `json:"avg_cost_per_article_usd"`
	Decision                string  `json:"decision"`
	DecisionRationale       string  `json:"decision_rationale"`
}

// EvaluateCluster enforces revised Section 5.3 rules:
// - Day 60 (`window == "day60"`): Leading indicators ONLY (indexation, impressions/article, WoW growth, review time).
//   Only SCALE or WATCH allowed; KILL is strictly forbidden at Day 60 (new domain needs 3-6 months for trust).
// - Day 90 (`window == "day90"`): SCALE, WATCH, or KILL allowed using clicks, Top 10, CTR, and affiliate conversion/CTR.
func EvaluateCluster(window string, m ClusterMetrics) (decision string, rationale string) {
	if window != "day90" {
		// Day 60: Leading indicators only, SCALE or WATCH only (NEVER KILL).
		if m.EligibleArticles == 0 {
			return "WATCH", "Chưa đủ bài viết đạt độ tuổi >= 21 ngày để đánh giá Ngày 60 (chỉ SCALE hoặc WATCH; chưa cho phép KILL trước Ngày 90)."
		}
		if m.IndexationRatePct >= 80.0 &&
			m.ArticlesWithImpressions >= 40.0 &&
			m.WoWImpressionGrowthPct > 0 &&
			(m.AvgReviewMinutes == 0 || m.AvgReviewMinutes <= 20.0) {
			return "SCALE", "Đạt toàn bộ chỉ báo sớm Ngày 60 (Index >= 80%, >= 40% bài có hiển thị, tăng trưởng WoW dương, review <= 20 phút/bài)."
		}
		return "WATCH", "Theo dõi tới Ngày 90 và tối ưu kỹ thuật SEO/tiêu đề (Ngày 60 chỉ dùng chỉ báo sớm; không áp ngưỡng thứ hạng và không KILL trước Ngày 90)."
	}

	// Day 90: SCALE / WATCH / KILL
	if m.EligibleArticles == 0 {
		return "WATCH", "Chưa đủ bài viết đạt độ tuổi >= 30 ngày cho đánh giá Ngày 90."
	}
	if m.IndexationRatePct >= 85.0 &&
		m.ArticlesWithClicksPct >= 30.0 &&
		m.PctTop10 >= 15.0 &&
		(m.AffiliateCTRPct >= 2.0 || m.AffiliateConversions > 0) {
		return "SCALE", "Đạt ngưỡng Ngày 90 (Index >= 85%, >= 30% bài có click, >= 15% Top 10, affiliate CTR >= 2% hoặc có chuyển đổi) — mở rộng lên 50-100+ bài."
	}
	if m.IndexationRatePct < 65.0 ||
		m.ArticlesWithClicksPct < 10.0 ||
		(m.Impressions > 0 && m.CTRPct < 0.8) ||
		(m.Clicks >= 50 && m.AffiliateCTRPct == 0 && m.AffiliateConversions == 0) {
		return "KILL", "Không đạt ngưỡng Ngày 90 — ngừng viết mới, gộp/noindex các trang mỏng không có lượt hiển thị và chuyển ngân sách sang cụm SCALE."
	}
	return "WATCH", "Tạm dừng viết mới; chạy sprint 30 ngày tối ưu tiêu đề, meta, Trả lời nhanh và vị trí CTA affiliate."
}
