package automation

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

type KillSwitchMetrics struct {
	QAFlagRate7dPct         float64 `json:"qa_flag_rate_7d_pct"`
	IndexedDropWoWPct       float64 `json:"indexed_drop_wow_pct"`
	GSCManualAction         bool    `json:"gsc_manual_action"`
	MonthAISpendUSD         float64 `json:"month_ai_spend_usd"`
	MonthSERPSpendUSD       float64 `json:"month_serp_spend_usd"`
	LastSourceFetchFailPct  float64 `json:"last_source_fetch_fail_pct"`
	ErrorReports7dCount     int     `json:"error_reports_7d_count"`
}

type KillSwitchEvaluation struct {
	Triggered bool              `json:"triggered"`
	Reasons   []string          `json:"reasons"`
	Metrics   KillSwitchMetrics `json:"metrics"`
}

// EvaluateKillSwitchPure checks all 6 automatic pause conditions deterministically.
func EvaluateKillSwitchPure(cfg Settings, m KillSwitchMetrics) KillSwitchEvaluation {
	var reasons []string
	if m.QAFlagRate7dPct > cfg.KSQAFlagRate7dPct {
		reasons = append(reasons, fmt.Sprintf("Tỷ lệ bài bị gắn cờ QA 7 ngày qua đạt %.1f%% (> ngưỡng %.1f%%)", m.QAFlagRate7dPct, cfg.KSQAFlagRate7dPct))
	}
	if m.IndexedDropWoWPct > cfg.KSIndexedDropWoWPct {
		reasons = append(reasons, fmt.Sprintf("Số trang được Google index giảm %.1f%% so với tuần trước (> ngưỡng %.1f%%)", m.IndexedDropWoWPct, cfg.KSIndexedDropWoWPct))
	}
	if m.GSCManualAction {
		note := strings.TrimSpace(cfg.GSCManualActionNote)
		if note != "" {
			reasons = append(reasons, fmt.Sprintf("Google Search Console báo Manual Action: %s", note))
		} else {
			reasons = append(reasons, "Google Search Console báo Manual Action")
		}
	}
	if m.MonthAISpendUSD >= cfg.KSMonthlyAICapUSD {
		reasons = append(reasons, fmt.Sprintf("Chi phí AI API trong tháng đạt $%.2f (>= trần $%.2f)", m.MonthAISpendUSD, cfg.KSMonthlyAICapUSD))
	}
	if m.MonthSERPSpendUSD >= cfg.KSMonthlySERPCapUSD {
		reasons = append(reasons, fmt.Sprintf("Chi phí DataForSEO SERP trong tháng đạt $%.2f (>= trần $%.2f)", m.MonthSERPSpendUSD, cfg.KSMonthlySERPCapUSD))
	}
	if m.LastSourceFetchFailPct > cfg.KSSourceFetchFailPct {
		reasons = append(reasons, fmt.Sprintf("Tỷ lệ lỗi tải trang nguồn đạt %.1f%% (> ngưỡng %.1f%%)", m.LastSourceFetchFailPct, cfg.KSSourceFetchFailPct))
	}
	if m.ErrorReports7dCount >= cfg.KSErrorReports7dMax {
		reasons = append(reasons, fmt.Sprintf("Có %d phản hồi «Báo nội dung sai» trong 7 ngày qua (>= ngưỡng %d)", m.ErrorReports7dCount, cfg.KSErrorReports7dMax))
	}
	return KillSwitchEvaluation{
		Triggered: len(reasons) > 0,
		Reasons:   reasons,
		Metrics:   m,
	}
}

// ComputeMonthToDateSpend returns month-to-date AI and DataForSEO SERP spend in Asia/Ho_Chi_Minh.
func (s *Service) ComputeMonthToDateSpend(ctx context.Context, tz string) (aiUSD float64, serpUSD float64) {
	if s.pool == nil {
		return 0, 0
	}
	loc := VietnamLocation(tz)
	nowVN := time.Now().In(loc)
	monthStartUTC := time.Date(nowVN.Year(), nowVN.Month(), 1, 0, 0, 0, 0, loc).UTC()
	_ = s.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(cost_usd) FILTER (WHERE category = 'ai'), 0)::double precision,
			COALESCE(SUM(cost_usd) FILTER (WHERE category = 'serp'), 0)::double precision
		FROM api_spend_logs
		WHERE created_at >= $1
	`, monthStartUTC).Scan(&aiUSD, &serpUSD)
	return math.Round(aiUSD*10000) / 10000, math.Round(serpUSD*10000) / 10000
}

// EvaluateAndEnforceKillSwitch inspects all 6 kill-switch conditions; if any is
// breached, it automatically pauses the pipeline and logs the exact reasons.
func (s *Service) EvaluateAndEnforceKillSwitch(ctx context.Context, lastSourceFetchFailPct float64) KillSwitchEvaluation {
	cfg := s.GetSettings(ctx)
	quota := s.EvaluateQuota(ctx, cfg, time.Now())
	aiSpend, serpSpend := s.ComputeMonthToDateSpend(ctx, cfg.Timezone)

	var (
		errReports7d int
		indexedDrop  float64
	)
	if s.pool != nil {
		_ = s.pool.QueryRow(ctx, `
			SELECT COUNT(*)::int FROM error_reports
			WHERE created_at >= NOW() - INTERVAL '7 days'
		`).Scan(&errReports7d)

		// Check Search Console indexed pages WoW drop (preferring explicit GSC weekly snapshot, falling back to article_daily_metrics).
		prevW := cfg.GSCIndexedPrevWeek
		currW := cfg.GSCIndexedCurrWeek
		if prevW == 0 && currW == 0 {
			_ = s.pool.QueryRow(ctx, `
				SELECT
					COUNT(DISTINCT article_id) FILTER (WHERE metric_date >= CURRENT_DATE - 7 AND is_indexed)::int,
					COUNT(DISTINCT article_id) FILTER (WHERE metric_date >= CURRENT_DATE - 14 AND metric_date < CURRENT_DATE - 7 AND is_indexed)::int
				FROM article_daily_metrics
			`).Scan(&currW, &prevW)
		}
		if prevW > 0 && currW < prevW {
			indexedDrop = (float64(prevW-currW) / float64(prevW)) * 100.0
		}
	}

	metrics := KillSwitchMetrics{
		QAFlagRate7dPct:        quota.QAFlagRate7dPct,
		IndexedDropWoWPct:      math.Round(indexedDrop*10) / 10,
		GSCManualAction:        cfg.GSCManualAction,
		MonthAISpendUSD:        aiSpend,
		MonthSERPSpendUSD:      serpSpend,
		LastSourceFetchFailPct: math.Round(lastSourceFetchFailPct*10) / 10,
		ErrorReports7dCount:    errReports7d,
	}

	eval := EvaluateKillSwitchPure(cfg, metrics)
	if eval.Triggered && !cfg.Paused && s.pool != nil {
		reason := strings.Join(eval.Reasons, " | ")
		_, _ = s.PausePipeline(ctx, pgtype.UUID{}, "kill_switch", reason)
	}
	return eval
}
