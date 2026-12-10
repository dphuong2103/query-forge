package automation

import (
	"context"
	"math"
	"time"
)

// QuotaStatus summarizes the exact daily publishing quota, ramp tier,
// backpressure lock, and reserved refresh slots for the current Asia/Ho_Chi_Minh day.
type QuotaStatus struct {
	DateVN                 string  `json:"date_vn"`
	DaysSinceLaunch        int     `json:"days_since_launch"`
	RampStage              string  `json:"ramp_stage"` // initial_ramp | ramped_up | ramp_held_back | backpressure_paused
	RampRationale          string  `json:"ramp_rationale"`
	PendingReviewCount     int     `json:"pending_review_count"`
	BackpressureLimit      int     `json:"backpressure_limit"`
	BackpressureActive     bool    `json:"backpressure_active"`
	QAFlagRate7dPct        float64 `json:"qa_flag_rate_7d_pct"`
	QATotalRuns7d          int     `json:"qa_total_runs_7d"`
	QAFlaggedRuns7d        int     `json:"qa_flagged_runs_7d"`
	EffectiveDailyQuota    int     `json:"effective_daily_quota"`
	HardDailyCap           int     `json:"hard_daily_cap"`
	TodayUsed              int     `json:"today_used"`
	RemainingToday         int     `json:"remaining_today"`
	StaleArticlesCount     int     `json:"stale_articles_count"`
	ReservedForUpdates     int     `json:"reserved_for_updates"`
	AvailableForNewDrafts  int     `json:"available_for_new_drafts"`
}

// ComputeQuotaPure computes the deterministic quota/ramp/backpressure decision
// from live metrics so it can be unit-tested cleanly without DB coupling.
func ComputeQuotaPure(
	cfg Settings,
	daysSinceLaunch int,
	pendingReview int,
	qaFlagRate7dPct float64,
	todayUsed int,
	staleCount int,
) QuotaStatus {
	if daysSinceLaunch < 1 {
		daysSinceLaunch = 1
	}
	hardCap := cfg.HardDailyCap
	if hardCap < 1 {
		hardCap = 3
	}

	st := QuotaStatus{
		DaysSinceLaunch:    daysSinceLaunch,
		PendingReviewCount: pendingReview,
		BackpressureLimit:  cfg.BackpressurePendingLimit,
		QAFlagRate7dPct:    math.Round(qaFlagRate7dPct*10) / 10,
		HardDailyCap:       hardCap,
		TodayUsed:          todayUsed,
		StaleArticlesCount: staleCount,
	}

	// Backpressure: in manual-review mode, if >= 5 articles are pending review, stop drafting completely.
	// In hands-free Auto-Publish (INDEX) mode, clean articles publish directly as index without waiting for manual review.
	if !cfg.AutoPublishIndex && pendingReview >= cfg.BackpressurePendingLimit {
		st.BackpressureActive = true
		st.RampStage = "backpressure_paused"
		st.RampRationale = "Tạm dừng viết mới do có >= giới hạn bài chờ duyệt (backpressure)."
		st.EffectiveDailyQuota = 0
		st.RemainingToday = 0
		return st
	}

	// Ramp: days 1-14 -> initial quota. From day 15 -> step2 quota ONLY IF 7d QA flag rate < threshold
	// (and pending review < limit when manual review is active).
	quota := cfg.RampInitialQuota
	pendingOK := cfg.AutoPublishIndex || pendingReview < cfg.RampMaxPendingReview
	if daysSinceLaunch <= cfg.RampInitialDays {
		st.RampStage = "initial_ramp"
		if cfg.AutoPublishIndex {
			st.RampRationale = "Tự động xuất bản (INDEX) — Giai đoạn khởi động (Ngày 1–14)."
		} else {
			st.RampRationale = "Giai đoạn khởi động (Ngày 1–14): giữ nhịp ổn định."
		}
	} else if qaFlagRate7dPct < cfg.RampMaxQAFlagRatePct && pendingOK {
		quota = cfg.RampStep2Quota
		st.RampStage = "ramped_up"
		if cfg.AutoPublishIndex {
			st.RampRationale = "Tự động xuất bản (INDEX) — Từ Ngày 15+ với tỷ lệ cờ QA 7 ngày đạt chuẩn."
		} else {
			st.RampRationale = "Từ Ngày 15+ với tỷ lệ cờ QA 7 ngày < 20% và < 3 bài chờ duyệt."
		}
	} else {
		st.RampStage = "ramp_held_back"
		if cfg.AutoPublishIndex {
			st.RampRationale = "Đã qua Ngày 15 nhưng giữ mức khởi động do tỷ lệ cờ QA 7 ngày >= ngưỡng cho phép."
		} else {
			st.RampRationale = "Đã qua Ngày 15 nhưng giữ mức 1 bài/ngày do cờ QA 7 ngày >= 20% hoặc >= 3 bài chờ duyệt."
		}
	}

	if quota > hardCap {
		quota = hardCap
	}
	if quota < 0 {
		quota = 0
	}
	st.EffectiveDailyQuota = quota

	rem := quota - todayUsed
	if rem < 0 {
		rem = 0
	}
	// Never exceed hard cap even if todayUsed came from manual/update publishes.
	hardRem := hardCap - todayUsed
	if hardRem < 0 {
		hardRem = 0
	}
	if rem > hardRem {
		rem = hardRem
	}
	st.RemainingToday = rem

	// While stale articles exist, reserve 1 slot/day for updates (counting toward daily cap).
	if staleCount > 0 && rem > 0 && cfg.StaleUpdateReservedSlots > 0 {
		res := cfg.StaleUpdateReservedSlots
		if res > rem {
			res = rem
		}
		if res > staleCount {
			res = staleCount
		}
		st.ReservedForUpdates = res
	}
	st.AvailableForNewDrafts = rem - st.ReservedForUpdates
	if st.AvailableForNewDrafts < 0 {
		st.AvailableForNewDrafts = 0
	}
	return st
}

// EvaluateQuota queries live DB state for the current Asia/Ho_Chi_Minh day and
// returns QuotaStatus. Failed previous days never carry over to double-publish.
func (s *Service) EvaluateQuota(ctx context.Context, cfg Settings, now time.Time) QuotaStatus {
	loc := VietnamLocation(cfg.Timezone)
	nowVN := now.In(loc)
	dateVN := nowVN.Format("2006-01-02")

	launchTime, err := time.ParseInLocation("2006-01-02", cfg.LaunchDate, loc)
	if err != nil {
		launchTime = nowVN
	}
	daysSinceLaunch := int(nowVN.Sub(launchTime).Hours()/24) + 1
	if daysSinceLaunch < 1 {
		daysSinceLaunch = 1
	}

	startOfDayVN := time.Date(nowVN.Year(), nowVN.Month(), nowVN.Day(), 0, 0, 0, 0, loc).UTC()
	endOfDayVN := startOfDayVN.Add(24 * time.Hour)

	var (
		pendingReview int
		todayUsed     int
		staleCount    int
		qaTotal7d     int
		qaFlagged7d   int
	)

	if s.pool != nil {
		// Articles published as noindex awaiting owner approval (excluding rejected).
		_ = s.pool.QueryRow(ctx, `
			SELECT COUNT(*)::int FROM articles
			WHERE status = 'published' AND index_status = 'noindex' AND rejected_mode = ''
		`).Scan(&pendingReview)

		// Today's publishes + updates + auto_publish_noindex in Asia/Ho_Chi_Minh window.
		_ = s.pool.QueryRow(ctx, `
			SELECT COUNT(*)::int FROM publish_events
			WHERE action IN ('publish', 'update', 'auto_publish_noindex')
			  AND created_at >= $1 AND created_at < $2
		`, startOfDayVN, endOfDayVN).Scan(&todayUsed)

		// Stale articles needing refresh or having open reader error reports.
		_ = s.pool.QueryRow(ctx, `
			SELECT COUNT(DISTINCT a.id)::int
			FROM articles a
			LEFT JOIN error_reports er ON er.article_id = a.id AND er.status = 'open'
			WHERE a.rejected_mode = ''
			  AND (a.needs_refresh = TRUE OR er.id IS NOT NULL)
		`).Scan(&staleCount)

		// 7-day QA flag rate (reviews with passed=false or unresolved blocking flags).
		_ = s.pool.QueryRow(ctx, `
			SELECT
				COUNT(*)::int,
				COUNT(*) FILTER (WHERE passed = FALSE)::int
			FROM qa_reviews
			WHERE created_at >= NOW() - INTERVAL '7 days'
		`).Scan(&qaTotal7d, &qaFlagged7d)
	}

	qaFlagRate := 0.0
	if qaTotal7d > 0 {
		qaFlagRate = (float64(qaFlagged7d) / float64(qaTotal7d)) * 100.0
	}

	st := ComputeQuotaPure(cfg, daysSinceLaunch, pendingReview, qaFlagRate, todayUsed, staleCount)
	st.DateVN = dateVN
	st.QATotalRuns7d = qaTotal7d
	st.QAFlaggedRuns7d = qaFlagged7d
	return st
}
