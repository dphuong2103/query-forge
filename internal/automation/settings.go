package automation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/orca/query-forge/internal/ai"
	"github.com/orca/query-forge/internal/clirunner"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/discovery"
	"github.com/orca/query-forge/internal/publishing"
	"github.com/orca/query-forge/internal/site"
)

// VietnamLocation returns Asia/Ho_Chi_Minh timezone (falling back to fixed UTC+7
// if tzdata is missing in minimal containers).
func VietnamLocation(tzName string) *time.Location {
	if strings.TrimSpace(tzName) == "" {
		tzName = "Asia/Ho_Chi_Minh"
	}
	if loc, err := time.LoadLocation(tzName); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)
}

type Settings struct {
	Timezone   string `json:"timezone"`
	LaunchDate string `json:"launch_date"` // YYYY-MM-DD

	CollectTime    string `json:"collect_time"`
	NormalizeTime  string `json:"normalize_time"`
	ScoreTime      string `json:"score_time"`
	DraftTime      string `json:"draft_time"`
	RefreshWeekday int    `json:"refresh_weekday"` // 0=Sunday .. 6=Saturday
	RefreshTime    string `json:"refresh_time"`

	ScoreDailyLimit           int     `json:"score_daily_limit"`
	EligibleScoreMin          int     `json:"eligible_score_min"`
	BacklogScoreMin           int     `json:"backlog_score_min"`
	DedupeSimilarityThreshold float64 `json:"dedupe_similarity_threshold"`
	HighScoreRatioPct         int     `json:"high_score_ratio_pct"`
	ClusterBalanceUntilDay    int     `json:"cluster_balance_until_day"`
	ClusterWeeklyMinArticles  int     `json:"cluster_weekly_min_articles"`

	RampInitialDays          int     `json:"ramp_initial_days"`
	RampInitialQuota         int     `json:"ramp_initial_quota"`
	RampStep2Quota           int     `json:"ramp_step2_quota"`
	RampMaxQAFlagRatePct     float64 `json:"ramp_max_qa_flag_rate_pct"`
	RampMaxPendingReview     int     `json:"ramp_max_pending_review"`
	HardDailyCap             int     `json:"hard_daily_cap"`
	BackpressurePendingLimit int     `json:"backpressure_pending_limit"`
	StaleUpdateReservedSlots int     `json:"stale_update_reserved_slots"`
	MaxOwnerRewrites         int     `json:"max_owner_rewrites"`
	AutoPublishIndex         bool    `json:"auto_publish_index"`

	KSQAFlagRate7dPct    float64 `json:"ks_qa_flag_rate_7d_pct"`
	KSIndexedDropWoWPct  float64 `json:"ks_indexed_drop_wow_pct"`
	KSMonthlyAICapUSD    float64 `json:"ks_monthly_ai_cap_usd"`
	KSMonthlySERPCapUSD  float64 `json:"ks_monthly_serp_cap_usd"`
	KSSourceFetchFailPct float64 `json:"ks_source_fetch_fail_pct"`
	KSErrorReports7dMax  int     `json:"ks_error_reports_7d_max"`

	Paused              bool       `json:"paused"`
	PauseReason         string     `json:"pause_reason"`
	PausedAt            *time.Time `json:"paused_at,omitempty"`
	PausedBy            string     `json:"paused_by"`
	GSCManualAction     bool       `json:"gsc_manual_action"`
	GSCManualActionNote string     `json:"gsc_manual_action_note"`
	GSCIndexedCurrWeek  int        `json:"gsc_indexed_curr_week"`
	GSCIndexedPrevWeek  int        `json:"gsc_indexed_prev_week"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type SettingsChangelogEntry struct {
	ID            uuid.UUID      `json:"id"`
	ChangedByName string         `json:"changed_by_name"`
	Action        string         `json:"action"`
	Reason        string         `json:"reason"`
	Diff          map[string]any `json:"diff_json"`
	CreatedAt     time.Time      `json:"created_at"`
}

func DefaultSettings() Settings {
	return Settings{
		Timezone:                  "Asia/Ho_Chi_Minh",
		LaunchDate:                time.Now().In(VietnamLocation("Asia/Ho_Chi_Minh")).Format("2006-01-02"),
		CollectTime:               "01:00",
		NormalizeTime:             "02:00",
		ScoreTime:                 "03:00",
		DraftTime:                 "04:00",
		RefreshWeekday:            0,
		RefreshTime:               "05:00",
		ScoreDailyLimit:           30,
		EligibleScoreMin:          75,
		BacklogScoreMin:           60,
		DedupeSimilarityThreshold: 0.85,
		HighScoreRatioPct:         70,
		ClusterBalanceUntilDay:    60,
		ClusterWeeklyMinArticles:  1,
		RampInitialDays:           14,
		RampInitialQuota:          1,
		RampStep2Quota:            2,
		RampMaxQAFlagRatePct:      20.0,
		RampMaxPendingReview:      3,
		HardDailyCap:              3,
		BackpressurePendingLimit:  5,
		StaleUpdateReservedSlots:  1,
		MaxOwnerRewrites:          2,
		AutoPublishIndex:          true,
		KSQAFlagRate7dPct:         30.0,
		KSIndexedDropWoWPct:       20.0,
		KSMonthlyAICapUSD:         50.0,
		KSMonthlySERPCapUSD:       25.0,
		KSSourceFetchFailPct:      20.0,
		KSErrorReports7dMax:       3,
	}
}

type Service struct {
	pool          *pgxpool.Pool
	queries       *sqlc.Queries
	discoverySvc  *discovery.Service
	cliSvc        *clirunner.Service
	publishingSvc *publishing.Service
	fetcher       *ai.SafeFetcher
	logger        *slog.Logger

	mu         sync.Mutex
	activeRuns map[uuid.UUID]context.CancelFunc
}

func NewService(
	pool *pgxpool.Pool,
	queries *sqlc.Queries,
	discoverySvc *discovery.Service,
	cliSvc *clirunner.Service,
	publishingSvc *publishing.Service,
	logger *slog.Logger,
) *Service {
	f := ai.NewSafeFetcher()
	f.RequestTimeout = 15 * time.Second
	return &Service{
		pool:          pool,
		queries:       queries,
		discoverySvc:  discoverySvc,
		cliSvc:        cliSvc,
		publishingSvc: publishingSvc,
		fetcher:       f,
		logger:        logger,
		activeRuns:    make(map[uuid.UUID]context.CancelFunc),
	}
}

func (s *Service) defaultSite(ctx context.Context) (sqlc.GetSiteBySlugRow, error) {
	return s.queries.GetSiteBySlug(ctx, site.DefaultSiteSlug)
}

var hhmmRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func normalizeHHMM(val, fallback string) string {
	v := strings.TrimSpace(val)
	if hhmmRe.MatchString(v) {
		return v
	}
	return fallback
}

func (s *Service) GetSettings(ctx context.Context) Settings {
	def := DefaultSettings()
	if s.pool == nil {
		return def
	}
	var cfg Settings
	var launchDate time.Time
	var refreshDay int16
	err := s.pool.QueryRow(ctx, `
		SELECT timezone, launch_date,
		       collect_time, normalize_time, score_time, draft_time, refresh_weekday, refresh_time,
		       score_daily_limit, eligible_score_min, backlog_score_min, dedupe_similarity_threshold,
		       high_score_ratio_pct, cluster_balance_until_day, cluster_weekly_min_articles,
		       ramp_initial_days, ramp_initial_quota, ramp_step2_quota, ramp_max_qa_flag_rate_pct,
		       ramp_max_pending_review, hard_daily_cap, backpressure_pending_limit,
		       stale_update_reserved_slots, max_owner_rewrites, auto_publish_index,
		       ks_qa_flag_rate_7d_pct, ks_indexed_drop_wow_pct, ks_monthly_ai_cap_usd,
		       ks_monthly_serp_cap_usd, ks_source_fetch_fail_pct, ks_error_reports_7d_max,
		       paused, pause_reason, paused_at, paused_by,
		       gsc_manual_action, gsc_manual_action_note, gsc_indexed_curr_week, gsc_indexed_prev_week,
		       updated_at
		FROM automation_settings WHERE id = 1
	`).Scan(
		&cfg.Timezone, &launchDate,
		&cfg.CollectTime, &cfg.NormalizeTime, &cfg.ScoreTime, &cfg.DraftTime, &refreshDay, &cfg.RefreshTime,
		&cfg.ScoreDailyLimit, &cfg.EligibleScoreMin, &cfg.BacklogScoreMin, &cfg.DedupeSimilarityThreshold,
		&cfg.HighScoreRatioPct, &cfg.ClusterBalanceUntilDay, &cfg.ClusterWeeklyMinArticles,
		&cfg.RampInitialDays, &cfg.RampInitialQuota, &cfg.RampStep2Quota, &cfg.RampMaxQAFlagRatePct,
		&cfg.RampMaxPendingReview, &cfg.HardDailyCap, &cfg.BackpressurePendingLimit,
		&cfg.StaleUpdateReservedSlots, &cfg.MaxOwnerRewrites, &cfg.AutoPublishIndex,
		&cfg.KSQAFlagRate7dPct, &cfg.KSIndexedDropWoWPct, &cfg.KSMonthlyAICapUSD,
		&cfg.KSMonthlySERPCapUSD, &cfg.KSSourceFetchFailPct, &cfg.KSErrorReports7dMax,
		&cfg.Paused, &cfg.PauseReason, &cfg.PausedAt, &cfg.PausedBy,
		&cfg.GSCManualAction, &cfg.GSCManualActionNote, &cfg.GSCIndexedCurrWeek, &cfg.GSCIndexedPrevWeek,
		&cfg.UpdatedAt,
	)
	if err != nil {
		return def
	}
	cfg.LaunchDate = launchDate.Format("2006-01-02")
	cfg.RefreshWeekday = int(refreshDay)
	return cfg
}

func (s *Service) UpdateSettings(ctx context.Context, next Settings, adminID pgtype.UUID, adminName, reason string) (Settings, error) {
	prev := s.GetSettings(ctx)
	def := DefaultSettings()

	next.Timezone = strings.TrimSpace(next.Timezone)
	if next.Timezone == "" {
		next.Timezone = def.Timezone
	}
	if _, err := time.Parse("2006-01-02", strings.TrimSpace(next.LaunchDate)); err != nil {
		next.LaunchDate = prev.LaunchDate
	}
	next.CollectTime = normalizeHHMM(next.CollectTime, prev.CollectTime)
	next.NormalizeTime = normalizeHHMM(next.NormalizeTime, prev.NormalizeTime)
	next.ScoreTime = normalizeHHMM(next.ScoreTime, prev.ScoreTime)
	next.DraftTime = normalizeHHMM(next.DraftTime, prev.DraftTime)
	next.RefreshTime = normalizeHHMM(next.RefreshTime, prev.RefreshTime)
	if next.RefreshWeekday < 0 || next.RefreshWeekday > 6 {
		next.RefreshWeekday = 0
	}
	if next.ScoreDailyLimit < 1 {
		next.ScoreDailyLimit = 1
	}
	if next.ScoreDailyLimit > 200 {
		next.ScoreDailyLimit = 200
	}
	if next.EligibleScoreMin < 1 || next.EligibleScoreMin > 100 {
		next.EligibleScoreMin = 75
	}
	if next.BacklogScoreMin < 0 || next.BacklogScoreMin >= next.EligibleScoreMin {
		next.BacklogScoreMin = 60
	}
	if next.DedupeSimilarityThreshold < 0.5 || next.DedupeSimilarityThreshold > 1.0 {
		next.DedupeSimilarityThreshold = 0.85
	}
	if next.HighScoreRatioPct < 0 || next.HighScoreRatioPct > 100 {
		next.HighScoreRatioPct = 70
	}
	if next.ClusterBalanceUntilDay < 1 {
		next.ClusterBalanceUntilDay = 60
	}
	if next.ClusterWeeklyMinArticles < 0 {
		next.ClusterWeeklyMinArticles = 0
	}
	if next.RampInitialDays < 0 {
		next.RampInitialDays = 14
	}
	if next.RampInitialQuota < 1 {
		next.RampInitialQuota = 1
	}
	if next.RampStep2Quota < 1 {
		next.RampStep2Quota = 2
	}
	if next.HardDailyCap < 1 {
		next.HardDailyCap = 3
	}
	if next.BackpressurePendingLimit < 1 {
		next.BackpressurePendingLimit = 5
	}
	if next.StaleUpdateReservedSlots < 0 {
		next.StaleUpdateReservedSlots = 0
	}
	if next.MaxOwnerRewrites < 1 {
		next.MaxOwnerRewrites = 2
	}
	if next.KSMonthlyAICapUSD < 1 {
		next.KSMonthlyAICapUSD = 50
	}
	if next.KSMonthlySERPCapUSD < 1 {
		next.KSMonthlySERPCapUSD = 25
	}
	if next.KSErrorReports7dMax < 1 {
		next.KSErrorReports7dMax = 3
	}

	// Preserve pause state via explicit pause/resume endpoints only.
	next.Paused = prev.Paused
	next.PauseReason = prev.PauseReason
	next.PausedAt = prev.PausedAt
	next.PausedBy = prev.PausedBy

	_, err := s.pool.Exec(ctx, `
		UPDATE automation_settings SET
			timezone = $1, launch_date = $2::date,
			collect_time = $3, normalize_time = $4, score_time = $5, draft_time = $6,
			refresh_weekday = $7, refresh_time = $8,
			score_daily_limit = $9, eligible_score_min = $10, backlog_score_min = $11,
			dedupe_similarity_threshold = $12, high_score_ratio_pct = $13,
			cluster_balance_until_day = $14, cluster_weekly_min_articles = $15,
			ramp_initial_days = $16, ramp_initial_quota = $17, ramp_step2_quota = $18,
			ramp_max_qa_flag_rate_pct = $19, ramp_max_pending_review = $20,
			hard_daily_cap = $21, backpressure_pending_limit = $22,
			stale_update_reserved_slots = $23, max_owner_rewrites = $24,
			ks_qa_flag_rate_7d_pct = $25, ks_indexed_drop_wow_pct = $26,
			ks_monthly_ai_cap_usd = $27, ks_monthly_serp_cap_usd = $28,
			ks_source_fetch_fail_pct = $29, ks_error_reports_7d_max = $30,
			gsc_manual_action = $31, gsc_manual_action_note = $32,
			gsc_indexed_curr_week = $33, gsc_indexed_prev_week = $34,
			auto_publish_index = $35,
			updated_at = NOW()
		WHERE id = 1
	`,
		next.Timezone, next.LaunchDate,
		next.CollectTime, next.NormalizeTime, next.ScoreTime, next.DraftTime,
		int16(next.RefreshWeekday), next.RefreshTime,
		next.ScoreDailyLimit, next.EligibleScoreMin, next.BacklogScoreMin,
		next.DedupeSimilarityThreshold, next.HighScoreRatioPct,
		next.ClusterBalanceUntilDay, next.ClusterWeeklyMinArticles,
		next.RampInitialDays, next.RampInitialQuota, next.RampStep2Quota,
		next.RampMaxQAFlagRatePct, next.RampMaxPendingReview,
		next.HardDailyCap, next.BackpressurePendingLimit,
		next.StaleUpdateReservedSlots, next.MaxOwnerRewrites,
		next.KSQAFlagRate7dPct, next.KSIndexedDropWoWPct,
		next.KSMonthlyAICapUSD, next.KSMonthlySERPCapUSD,
		next.KSSourceFetchFailPct, next.KSErrorReports7dMax,
		next.GSCManualAction, strings.TrimSpace(next.GSCManualActionNote),
		next.GSCIndexedCurrWeek, next.GSCIndexedPrevWeek,
		next.AutoPublishIndex,
	)
	if err != nil {
		return Settings{}, err
	}

	updated := s.GetSettings(ctx)
	diff := computeSettingsDiff(prev, updated)
	if len(diff) > 0 || strings.TrimSpace(reason) != "" {
		s.recordSettingsChange(ctx, adminID, adminName, "update_settings", strings.TrimSpace(reason), diff)
	}
	return updated, nil
}

func (s *Service) PausePipeline(ctx context.Context, adminID pgtype.UUID, actorName, reason string) (Settings, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "Tạm dừng thủ công bởi quản trị viên"
	}
	if strings.TrimSpace(actorName) == "" {
		actorName = "kill_switch"
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE automation_settings
		SET paused = TRUE, pause_reason = $1, paused_at = NOW(), paused_by = $2, updated_at = NOW()
		WHERE id = 1
	`, reason, actorName)
	if err != nil {
		return Settings{}, err
	}
	s.recordSettingsChange(ctx, adminID, actorName, "pause_pipeline", reason, map[string]any{
		"paused": map[string]any{"from": false, "to": true},
	})
	return s.GetSettings(ctx), nil
}

func (s *Service) ResumePipeline(ctx context.Context, adminID pgtype.UUID, adminName, reason string) (Settings, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return Settings{}, errors.New("vui lòng nhập lý do khôi phục pipeline để lưu nhật ký kiểm toán")
	}
	if strings.TrimSpace(adminName) == "" {
		adminName = "Admin"
	}
	prev := s.GetSettings(ctx)
	_, err := s.pool.Exec(ctx, `
		UPDATE automation_settings
		SET paused = FALSE, pause_reason = '', paused_at = NULL, paused_by = '', updated_at = NOW()
		WHERE id = 1
	`)
	if err != nil {
		return Settings{}, err
	}
	s.recordSettingsChange(ctx, adminID, adminName, "resume_pipeline", reason, map[string]any{
		"paused":            map[string]any{"from": prev.Paused, "to": false},
		"prev_pause_reason": prev.PauseReason,
	})
	return s.GetSettings(ctx), nil
}

func (s *Service) ListSettingsChangelog(ctx context.Context, limit int) []SettingsChangelogEntry {
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, changed_by_name, action, reason, diff_json, created_at
		FROM automation_settings_changelog
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return []SettingsChangelogEntry{}
	}
	defer rows.Close()
	out := make([]SettingsChangelogEntry, 0)
	for rows.Next() {
		var e SettingsChangelogEntry
		var diffRaw []byte
		if rows.Scan(&e.ID, &e.ChangedByName, &e.Action, &e.Reason, &diffRaw, &e.CreatedAt) == nil {
			_ = json.Unmarshal(diffRaw, &e.Diff)
			if e.Diff == nil {
				e.Diff = map[string]any{}
			}
			out = append(out, e)
		}
	}
	return out
}

func (s *Service) recordSettingsChange(ctx context.Context, adminID pgtype.UUID, actorName, action, reason string, diff map[string]any) {
	if s.pool == nil {
		return
	}
	if strings.TrimSpace(actorName) == "" {
		actorName = "System"
	}
	diffBytes, _ := json.Marshal(diff)
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO automation_settings_changelog (changed_by, changed_by_name, action, reason, diff_json)
		VALUES ($1, $2, $3, $4, $5)
	`, adminID, actorName, action, reason, diffBytes)
}

func computeSettingsDiff(prev, next Settings) map[string]any {
	toMap := func(st Settings) map[string]any {
		b, _ := json.Marshal(st)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		return m
	}
	pm := toMap(prev)
	nm := toMap(next)
	diff := map[string]any{}
	ignore := map[string]bool{"updated_at": true, "paused_at": true}
	for k, nv := range nm {
		if ignore[k] {
			continue
		}
		if pv, ok := pm[k]; !ok || !reflect.DeepEqual(pv, nv) {
			diff[k] = map[string]any{"from": pv, "to": nv}
		}
	}
	return diff
}

func formatJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}
