package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/orca/query-forge/internal/ai"
	"github.com/orca/query-forge/internal/pipeline"
	"github.com/orca/query-forge/internal/scoring"
)

type AutomationRun struct {
	ID             uuid.UUID      `json:"id"`
	RunDateVN      string         `json:"run_date_vn"`
	Stage          string         `json:"stage"`
	DryRun         bool           `json:"dry_run"`
	Status         string         `json:"status"`
	Attempts       int            `json:"attempts"`
	ItemsProcessed int            `json:"items_processed"`
	ItemsSucceeded int            `json:"items_succeeded"`
	ItemsFailed    int            `json:"items_failed"`
	CostUSD        float64        `json:"cost_usd"`
	Summary        map[string]any `json:"summary_json"`
	LogOutput      string         `json:"log_output"`
	ErrorMessage   string         `json:"error_message"`
	StartedAt      time.Time      `json:"started_at"`
	FinishedAt     *time.Time     `json:"finished_at,omitempty"`
	CreatedAt      time.Time      `json:"created_at"`
}

func (s *Service) HasCompletedStageToday(ctx context.Context, dateVN, stage string) bool {
	if s.pool == nil {
		return false
	}
	var exists bool
	_ = s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM automation_runs
			WHERE run_date_vn = $1 AND stage = $2 AND dry_run = FALSE AND status = 'completed'
		)
	`, dateVN, stage).Scan(&exists)
	return exists
}

func (s *Service) HasRunningStageToday(ctx context.Context, dateVN, stage string) bool {
	if s.pool == nil {
		return false
	}
	var exists bool
	_ = s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM automation_runs
			WHERE run_date_vn = $1 AND stage = $2 AND status = 'running' AND started_at >= NOW() - INTERVAL '2 hours'
		)
	`, dateVN, stage).Scan(&exists)
	return exists
}

// StartStageAsync creates an automation_runs row and executes the stage in background.
func (s *Service) StartStageAsync(ctx context.Context, stage string, dryRun bool) (AutomationRun, error) {
	switch stage {
	case "collect", "normalize", "score", "draft", "refresh", "full_dry_run":
	default:
		return AutomationRun{}, fmt.Errorf("stage không hợp lệ: %q", stage)
	}
	if stage == "full_dry_run" {
		dryRun = true
	}

	cfg := s.GetSettings(ctx)
	loc := VietnamLocation(cfg.Timezone)
	dateVN := time.Now().In(loc).Format("2006-01-02")

	if !dryRun && s.HasCompletedStageToday(ctx, dateVN, stage) {
		// Idempotent: return existing completed run for today instead of double-running.
		var existingID uuid.UUID
		if err := s.pool.QueryRow(ctx, `
			SELECT id FROM automation_runs
			WHERE run_date_vn = $1 AND stage = $2 AND dry_run = FALSE AND status = 'completed'
			ORDER BY created_at DESC LIMIT 1
		`, dateVN, stage).Scan(&existingID); err == nil {
			return s.GetRun(ctx, existingID)
		}
	}

	runID := uuid.New()
	initLog := fmt.Sprintf("▶ Khởi chạy bước %s (ngày %s Asia/Ho_Chi_Minh, dry_run=%v)...\n", stage, dateVN, dryRun)
	var run AutomationRun
	var sumRaw []byte
	var attempts int16
	err := s.pool.QueryRow(ctx, `
		INSERT INTO automation_runs (id, run_date_vn, stage, dry_run, status, attempts, log_output)
		VALUES ($1, $2, $3, $4, 'running', 1, $5)
		RETURNING id, run_date_vn, stage, dry_run, status, attempts, items_processed, items_succeeded, items_failed, cost_usd, summary_json, log_output, error_message, started_at, finished_at, created_at
	`, runID, dateVN, stage, dryRun, initLog).Scan(
		&run.ID, &run.RunDateVN, &run.Stage, &run.DryRun, &run.Status, &attempts,
		&run.ItemsProcessed, &run.ItemsSucceeded, &run.ItemsFailed, &run.CostUSD,
		&sumRaw, &run.LogOutput, &run.ErrorMessage, &run.StartedAt, &run.FinishedAt, &run.CreatedAt,
	)
	if err != nil {
		return AutomationRun{}, err
	}
	run.Attempts = int(attempts)
	_ = json.Unmarshal(sumRaw, &run.Summary)

	timeout := 20 * time.Minute
	if stage == "draft" {
		timeout = 90 * time.Minute
	}
	runCtx, cancel := context.WithTimeout(context.Background(), timeout)
	s.mu.Lock()
	s.activeRuns[runID] = cancel
	s.mu.Unlock()

	go func() {
		defer func() {
			cancel()
			s.mu.Lock()
			delete(s.activeRuns, runID)
			s.mu.Unlock()
		}()
		s.executeRun(runCtx, runID, dateVN, stage, dryRun, initLog)
	}()

	return run, nil
}

// RunStageSync executes a stage synchronously (used by River scheduler worker & tests).
func (s *Service) RunStageSync(ctx context.Context, stage string, dryRun bool) (AutomationRun, error) {
	if stage == "full_dry_run" {
		dryRun = true
	}
	cfg := s.GetSettings(ctx)
	loc := VietnamLocation(cfg.Timezone)
	dateVN := time.Now().In(loc).Format("2006-01-02")

	if !dryRun && s.HasCompletedStageToday(ctx, dateVN, stage) {
		var existingID uuid.UUID
		if err := s.pool.QueryRow(ctx, `
			SELECT id FROM automation_runs
			WHERE run_date_vn = $1 AND stage = $2 AND dry_run = FALSE AND status = 'completed'
			ORDER BY created_at DESC LIMIT 1
		`, dateVN, stage).Scan(&existingID); err == nil {
			return s.GetRun(ctx, existingID)
		}
	}

	runID := uuid.New()
	initLog := fmt.Sprintf("▶ Khởi chạy bước %s (ngày %s Asia/Ho_Chi_Minh, dry_run=%v)...\n", stage, dateVN, dryRun)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO automation_runs (id, run_date_vn, stage, dry_run, status, attempts, log_output)
		VALUES ($1, $2, $3, $4, 'running', 1, $5)
	`, runID, dateVN, stage, dryRun, initLog)
	if err != nil {
		return AutomationRun{}, err
	}
	s.executeRun(ctx, runID, dateVN, stage, dryRun, initLog)
	return s.GetRun(ctx, runID)
}

func (s *Service) executeRun(ctx context.Context, runID uuid.UUID, dateVN, stage string, dryRun bool, initLog string) {
	var logBuf bytes.Buffer
	logBuf.WriteString(initLog)
	logf := func(format string, args ...any) {
		fmt.Fprintf(&logBuf, format, args...)
		_, _ = s.pool.Exec(context.Background(), `UPDATE automation_runs SET log_output = $2 WHERE id = $1`, runID, logBuf.String())
	}

	finish := func(status string, processed, succeeded, failed int, costUSD float64, summary map[string]any, errMsg string) {
		if summary == nil {
			summary = map[string]any{}
		}
		sumBytes, _ := json.Marshal(summary)
		_, _ = s.pool.Exec(context.Background(), `
			UPDATE automation_runs
			SET status = $2, items_processed = $3, items_succeeded = $4, items_failed = $5,
			    cost_usd = $6, summary_json = $7, log_output = $8, error_message = $9, finished_at = NOW()
			WHERE id = $1
		`, runID, status, processed, succeeded, failed, math.Round(costUSD*10000)/10000, sumBytes, logBuf.String(), errMsg)
	}

	cfg := s.GetSettings(ctx)
	if !dryRun {
		ks := s.EvaluateAndEnforceKillSwitch(ctx, 0)
		cfg = s.GetSettings(ctx)
		if cfg.Paused {
			logf("⛔ Pipeline đang TẠM DỪNG: %s\n", cfg.PauseReason)
			finish("skipped_paused", 0, 0, 0, 0, map[string]any{"pause_reason": cfg.PauseReason, "kill_switch": ks}, cfg.PauseReason)
			return
		}
	}

	spendBefore := s.totalSpendTodayUSD(ctx)
	var (
		processed, succeeded, failed int
		summary                      map[string]any
		runErr                       error
		statusOverride               string
	)

	const maxStepRetries = 2
	for attempt := 1; attempt <= maxStepRetries+1; attempt++ {
		if attempt > 1 {
			_, _ = s.pool.Exec(context.Background(), `UPDATE automation_runs SET attempts = $2 WHERE id = $1`, runID, int16(attempt))
			logf("↻ Thử lại bước %s lần %d/%d...\n", stage, attempt, maxStepRetries+1)
		}
		switch stage {
		case "collect":
			processed, succeeded, failed, summary, runErr = s.execCollect(ctx, dryRun, logf)
		case "normalize":
			processed, succeeded, failed, summary, runErr = s.execNormalize(ctx, cfg, dryRun, logf)
		case "score":
			processed, succeeded, failed, summary, runErr = s.execScore(ctx, cfg, dryRun, logf)
		case "draft":
			statusOverride, processed, succeeded, failed, summary, runErr = s.execDraft(ctx, cfg, dryRun, logf)
		case "refresh":
			rRes, err := s.RunRefreshCore(ctx, dryRun, logf)
			processed, succeeded, failed = rRes.URLsChecked, rRes.URLsSucceeded, rRes.URLsFailed
			summary = map[string]any{"refresh": rRes}
			runErr = err
			if !dryRun && rRes.URLsChecked > 0 {
				s.EvaluateAndEnforceKillSwitch(ctx, rRes.FetchFailRatePct)
			}
		case "full_dry_run":
			processed, succeeded, failed, summary, runErr = s.execFullDryRun(ctx, cfg, logf)
		default:
			runErr = fmt.Errorf("unknown stage %q", stage)
		}
		if runErr == nil || errors.Is(runErr, context.Canceled) {
			break
		}
		logf("⚠ Lỗi lần %d: %v\n", attempt, runErr)
	}

	spendAfter := s.totalSpendTodayUSD(ctx)
	costDelta := spendAfter - spendBefore
	if costDelta < 0 {
		costDelta = 0
	}

	if runErr != nil {
		logf("✖ Bước %s thất bại: %v\n", stage, runErr)
		finish("failed", processed, succeeded, failed, costDelta, summary, runErr.Error())
		return
	}
	finalStatus := "completed"
	if statusOverride != "" {
		finalStatus = statusOverride
	}
	logf("✓ Hoàn tất bước %s (processed=%d, ok=%d, fail=%d, cost=$%.4f).\n", stage, processed, succeeded, failed, costDelta)
	finish(finalStatus, processed, succeeded, failed, costDelta, summary, "")
}

func (s *Service) totalSpendTodayUSD(ctx context.Context) float64 {
	if s.pool == nil {
		return 0
	}
	var sum float64
	_ = s.pool.QueryRow(ctx, `SELECT COALESCE(SUM(cost_usd), 0)::double precision FROM api_spend_logs WHERE created_at >= NOW() - INTERVAL '24 hours'`).Scan(&sum)
	return sum
}

// Stage 1 (01:00): Collect from Stack Exchange, GitHub, YouTube, and on-site "Hỏi thêm" comments.
func (s *Service) execCollect(ctx context.Context, dryRun bool, logf func(string, ...any)) (int, int, int, map[string]any, error) {
	siteRow, err := s.defaultSite(ctx)
	if err != nil {
		return 0, 0, 0, nil, err
	}
	sources, err := s.queries.ListSourcesBySite(ctx, siteRow.ID)
	if err != nil {
		return 0, 0, 0, nil, err
	}

	supported := map[string]bool{"stackexchange": true, "github": true, "youtube": true}
	var processed, succeeded, failed, totalIngested int
	perSource := map[string]any{}

	for _, src := range sources {
		if !src.IsEnabled || !supported[src.Platform] {
			continue
		}
		processed++
		if dryRun {
			logf("  [DRY-RUN] Kiểm tra nguồn %s (%s): đang bật\n", src.Name, src.Platform)
			succeeded++
			perSource[src.Platform] = "enabled (dry-run)"
			continue
		}
		var n int
		var cErr error
		for retry := 0; retry <= 2; retry++ {
			n, cErr = s.discoverySvc.RunCollection(ctx, src.ID)
			if cErr == nil {
				break
			}
		}
		if cErr != nil {
			failed++
			logf("  ✖ Thu thập %s (%s) lỗi: %v\n", src.Name, src.Platform, cErr)
			perSource[src.Platform] = "error: " + cErr.Error()
			continue
		}
		succeeded++
		totalIngested += n
		perSource[src.Platform] = n
		logf("  ✓ Thu thập %s (%s): +%d câu hỏi\n", src.Name, src.Platform, n)
	}

	// Also ensure any on-site "Hỏi thêm" comments without linked_topic_id are ingested.
	var unlinkedComments int
	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM article_comments
		WHERE comment_type = 'question' AND is_editorial_reply = FALSE AND linked_topic_id IS NULL
	`).Scan(&unlinkedComments)
	perSource["onsite_hoi_them_pending"] = unlinkedComments
	logf("  • Bình luận «Hỏi thêm» trên site chưa gắn chủ đề: %d\n", unlinkedComments)

	if !dryRun && processed > 0 {
		failRate := (float64(failed) / float64(processed)) * 100.0
		s.EvaluateAndEnforceKillSwitch(ctx, failRate)
	}

	return processed, succeeded, failed, map[string]any{
		"total_ingested": totalIngested,
		"sources":        perSource,
	}, nil
}

// Stage 2 (02:00): Normalize, dedupe against existing articles/queue/rejected, map to VN queries.
func (s *Service) execNormalize(ctx context.Context, cfg Settings, dryRun bool, logf func(string, ...any)) (int, int, int, map[string]any, error) {
	siteRow, err := s.defaultSite(ctx)
	if err != nil {
		return 0, 0, 0, nil, err
	}

	// Load existing articles + rejected/active normalized keys for dedupe.
	_, existingArticles, _, _, err := s.LoadSelectionState(ctx, siteRow.ID)
	if err != nil {
		return 0, 0, 0, nil, err
	}

	rejectedKeys := map[string]bool{}
	if rrows, qErr := s.pool.Query(ctx, `SELECT normalized_query_key FROM topics WHERE site_id = $1 AND status = 'rejected'`, siteRow.ID); qErr == nil {
		defer rrows.Close()
		for rrows.Next() {
			var k string
			if rrows.Scan(&k) == nil && k != "" {
				rejectedKeys[k] = true
			}
		}
	}

	seenQueueKeys := map[string]uuid.UUID{}
	rows, err := s.pool.Query(ctx, `
		SELECT id, original_question, canonical_query_vi, normalized_query_key, status
		FROM topics
		WHERE site_id = $1
		  AND status IN ('discovered', 'analyzed', 'approved')
		  AND NOT EXISTS (SELECT 1 FROM articles a WHERE a.topic_id = topics.id)
		ORDER BY created_at ASC
	`, siteRow.ID)
	if err != nil {
		return 0, 0, 0, nil, err
	}
	defer rows.Close()

	type rowItem struct {
		id         uuid.UUID
		orig, vi   string
		norm, stat string
	}
	var items []rowItem
	for rows.Next() {
		var it rowItem
		if rows.Scan(&it.id, &it.orig, &it.vi, &it.norm, &it.stat) == nil {
			items = append(items, it)
		}
	}

	var processed, dedupedQueue, dedupedRejected, linkedUpdate, mappedVI int
	for _, it := range items {
		processed++
		canon := strings.TrimSpace(it.vi)
		if canon == "" {
			canon = strings.TrimSpace(it.orig)
		}
		normKey := scoring.NormalizeQueryKey(canon)

		// 1. Dedupe against rejected items
		if rejectedKeys[normKey] && it.stat == "discovered" {
			dedupedRejected++
			logf("  • Bỏ qua «%s» (trùng chủ đề đã bị loại trước đó)\n", truncateStr(canon, 64))
			if !dryRun {
				_, _ = s.pool.Exec(ctx, `UPDATE topics SET status = 'rejected', reject_reason = 'Trùng câu hỏi đã bị loại trước đó', updated_at = NOW() WHERE id = $1`, it.id)
			}
			continue
		}

		// 2. Dedupe against active queue
		if prevID, dup := seenQueueKeys[normKey]; dup && prevID != it.id {
			dedupedQueue++
			logf("  • Gộp trùng trong hàng chờ: «%s»\n", truncateStr(canon, 64))
			if !dryRun {
				_, _ = s.pool.Exec(ctx, `UPDATE topics SET status = 'merged', merged_into_topic_id = $2, updated_at = NOW() WHERE id = $1`, it.id, prevID)
			}
			continue
		}
		seenQueueKeys[normKey] = it.id

		// 3. Dedupe against existing articles (>=85% similarity -> update existing article task)
		var bestArt *ExistingArticleRef
		bestSim := 0.0
		for i := range existingArticles {
			sim := ComputeTopicArticleSimilarity(canon, nil, existingArticles[i].Title, existingArticles[i].QueryKey, nil)
			if sim > bestSim {
				bestSim = sim
				bestArt = &existingArticles[i]
			}
		}
		if bestArt != nil && bestSim >= cfg.DedupeSimilarityThreshold {
			linkedUpdate++
			logf("  ↻ «%s» giống %.0f%% bài «%s» → chuyển thành tác vụ cập nhật bài sẵn có\n",
				truncateStr(canon, 52), bestSim*100, truncateStr(bestArt.Title, 52))
			if !dryRun {
				_, _ = s.pool.Exec(ctx, `
					UPDATE topics SET update_target_article_id = $2, similarity_score = $3, updated_at = NOW() WHERE id = $1
				`, it.id, bestArt.ID, bestSim)
				_, _ = s.pool.Exec(ctx, `
					UPDATE articles SET needs_refresh = TRUE, refresh_reason = $2, updated_at = NOW() WHERE id = $1
				`, bestArt.ID, fmt.Sprintf("Chủ đề mới «%s» trùng %.0f%% — ưu tiên cập nhật bài sẵn có.", truncateStr(canon, 80), bestSim*100))
			}
		}

		if normKey != it.norm && !dryRun {
			mappedVI++
			_, _ = s.pool.Exec(ctx, `UPDATE topics SET normalized_query_key = $2, updated_at = NOW() WHERE id = $1`, it.id, normKey)
		}
	}

	logf("✓ Normalize & Dedupe xong: %d chủ đề (trùng queue: %d, trùng rejected: %d, trùng >=85%% bài cũ → cập nhật: %d).\n",
		processed, dedupedQueue, dedupedRejected, linkedUpdate)
	return processed, processed, 0, map[string]any{
		"deduped_queue":        dedupedQueue,
		"deduped_rejected":     dedupedRejected,
		"linked_update_tasks":  linkedUpdate,
		"normalized_keys_sync": mappedVI,
	}, nil
}

// Stage 3 (03:00): VN SERP check + scoring, strictly capped to top 30 candidates/day.
func (s *Service) execScore(ctx context.Context, cfg Settings, dryRun bool, logf func(string, ...any)) (int, int, int, map[string]any, error) {
	siteRow, err := s.defaultSite(ctx)
	if err != nil {
		return 0, 0, 0, nil, err
	}
	limit := cfg.ScoreDailyLimit
	if limit <= 0 {
		limit = 30
	}

	rows, err := s.pool.Query(ctx, `
		SELECT t.id, t.canonical_query_vi
		FROM topics t
		LEFT JOIN seo_analyses sa ON sa.topic_id = t.id
		WHERE t.site_id = $1
		  AND t.status IN ('discovered', 'analyzed')
		  AND t.blocked = FALSE
		  AND t.skipped = FALSE
		  AND sa.topic_id IS NULL
		ORDER BY t.pinned DESC, t.created_at DESC
		LIMIT $2
	`, siteRow.ID, limit)
	if err != nil {
		return 0, 0, 0, nil, err
	}
	defer rows.Close()

	type target struct {
		id    uuid.UUID
		query string
	}
	var targets []target
	for rows.Next() {
		var t target
		if rows.Scan(&t.id, &t.query) == nil {
			targets = append(targets, t)
		}
	}

	logf("▶ Chấm điểm VN SERP cho %d/%d ứng viên chưa chấm (giới hạn ngày: %d)...\n", len(targets), limit, limit)
	var succeeded, failed, eligible, backlog, rejected int
	for _, t := range targets {
		if dryRun {
			logf("  [DRY-RUN] Sẽ kiểm tra VN SERP & chấm điểm: «%s»\n", truncateStr(t.query, 70))
			succeeded++
			continue
		}
		eval, aErr := s.discoverySvc.AnalyzeTopic(ctx, t.id)
		if aErr != nil {
			failed++
			logf("  ✖ Lỗi chấm điểm «%s»: %v\n", truncateStr(t.query, 60), aErr)
			continue
		}
		succeeded++
		switch {
		case !eval.GatesPassed || eval.TotalScore < cfg.BacklogScoreMin:
			rejected++
			_, _ = s.pool.Exec(ctx, `
				UPDATE topics SET status = 'rejected',
				    reject_reason = COALESCE(NULLIF(reject_reason, ''), $2),
				    updated_at = NOW()
				WHERE id = $1 AND status <> 'rejected'
			`, t.id, fmt.Sprintf("Điểm SEO %d < %d (lưu kiểm toán)", eval.TotalScore, cfg.BacklogScoreMin))
			logf("  • %d điểm (< %d) → rejected: «%s»\n", eval.TotalScore, cfg.BacklogScoreMin, truncateStr(t.query, 60))
		case eval.TotalScore >= cfg.EligibleScoreMin:
			eligible++
			logf("  ✓ %d điểm (≥ %d) → đủ chuẩn tự viết: «%s»\n", eval.TotalScore, cfg.EligibleScoreMin, truncateStr(t.query, 60))
		default:
			backlog++
			logf("  • %d điểm (%d–%d) → hàng chờ dự phòng: «%s»\n", eval.TotalScore, cfg.BacklogScoreMin, cfg.EligibleScoreMin-1, truncateStr(t.query, 60))
		}
	}
	return len(targets), succeeded, failed, map[string]any{
		"daily_limit": limit,
		"eligible":    eligible,
		"backlog":     backlog,
		"rejected":    rejected,
	}, nil
}

// Stage 4 (04:00): Draft -> Cross-Vendor QA -> Auto-Publish as noindex up to today's quota.
func (s *Service) execDraft(ctx context.Context, cfg Settings, dryRun bool, logf func(string, ...any)) (string, int, int, int, map[string]any, error) {
	siteRow, err := s.defaultSite(ctx)
	if err != nil {
		return "", 0, 0, 0, nil, err
	}
	quota := s.EvaluateQuota(ctx, cfg, time.Now())
	logf("▶ Hạn mức hôm nay (%s · Ngày thứ %d): đã dùng %d/%d (hard cap %d) · chờ duyệt %d/%d · QA flag 7d %.1f%%\n",
		quota.DateVN, quota.DaysSinceLaunch, quota.TodayUsed, quota.EffectiveDailyQuota, quota.HardDailyCap,
		quota.PendingReviewCount, quota.BackpressureLimit, quota.QAFlagRate7dPct)

	if quota.BackpressureActive {
		logf("⏸ Backpressure kích hoạt: đang có %d bài chờ duyệt (>= %d) — dừng viết mới cho đến khi bạn duyệt bớt.\n",
			quota.PendingReviewCount, quota.BackpressureLimit)
		return "skipped_backpressure", 0, 0, 0, map[string]any{"quota": quota}, nil
	}
	if quota.RemainingToday <= 0 {
		logf("✓ Đã dùng hết hạn mức của ngày hôm nay (%d/%d).\n", quota.TodayUsed, quota.EffectiveDailyQuota)
		return "completed", 0, 0, 0, map[string]any{"quota": quota, "selected": []SelectedWorkItem{}}, nil
	}

	workPlan := make([]SelectedWorkItem, 0, quota.RemainingToday)

	// 1. Reserve 1 slot/day for stale articles while stale articles exist.
	if quota.ReservedForUpdates > 0 {
		srows, qErr := s.pool.Query(ctx, `
			SELECT DISTINCT a.id, a.cluster_id, c.slug, a.title, COALESCE(a.refresh_reason, 'Có báo lỗi hoặc nguồn thay đổi')
			FROM articles a
			JOIN clusters c ON c.id = a.cluster_id
			LEFT JOIN error_reports er ON er.article_id = a.id AND er.status = 'open'
			WHERE a.site_id = $1 AND a.rejected_mode = '' AND (a.needs_refresh = TRUE OR er.id IS NOT NULL)
			ORDER BY a.id
			LIMIT $2
		`, siteRow.ID, quota.ReservedForUpdates)
		if qErr == nil {
			defer srows.Close()
			for srows.Next() {
				var aid, cid uuid.UUID
				var cslug, title, reason string
				if srows.Scan(&aid, &cid, &cslug, &title, &reason) == nil {
					aidCopy := aid
					workPlan = append(workPlan, SelectedWorkItem{
						Kind:            "stale_refresh",
						ArticleID:       &aidCopy,
						ClusterID:       cid,
						ClusterSlug:     cslug,
						Title:           title,
						SelectionReason: "Slot ưu tiên cập nhật bài cũ/nguồn thay đổi: " + reason,
					})
				}
			}
		}
	}

	// 2. Fill remaining slots with selected topics (70/30 + weekly cluster floor + >=85% dedupe).
	newSlots := quota.RemainingToday - len(workPlan)
	if newSlots > 0 {
		candidates, existingArticles, clusterTotal, clusterWeek, err := s.LoadSelectionState(ctx, siteRow.ID)
		if err != nil {
			return "", 0, 0, 0, nil, err
		}
		picks := SelectTopicsPure(cfg, newSlots, quota.DaysSinceLaunch, candidates, existingArticles, clusterTotal, clusterWeek)
		workPlan = append(workPlan, picks...)
	}

	logf("▶ Đã chọn %d mục cho lượt hôm nay:\n", len(workPlan))
	for i, it := range workPlan {
		logf("  %d. [%s] %s (điểm: %d) — %s\n", i+1, it.Kind, it.Title, it.Score, it.SelectionReason)
	}

	if dryRun || len(workPlan) == 0 {
		return "completed", len(workPlan), len(workPlan), 0, map[string]any{
			"quota":    quota,
			"selected": workPlan,
		}, nil
	}

	var succeeded, failed int
	for _, it := range workPlan {
		if it.Kind == "stale_refresh" || it.Kind == "update_existing" {
			if it.ArticleID == nil || s.cliSvc == nil {
				failed++
				continue
			}
			instr := "Cập nhật bài viết theo tài liệu chính thức mới nhất (" + it.SelectionReason + "). Giữ nguyên định dạng, đảm bảo bảng Claims-to-Sources 3 cột có trích dẫn nguyên văn liên tục từ trang nguồn (KHÔNG ghép câu bằng dấu … và KHÔNG bọc markdown backtick trong trích dẫn)."
			run, rErr := s.cliSvc.StartArticleRevision(ctx, *it.ArticleID, instr, "", "", nil, pgtype.UUID{})
			if rErr != nil {
				failed++
				logf("  ✖ Không khởi chạy được cập nhật bài «%s»: %v\n", it.Title, rErr)
				continue
			}
			// Wait for revision + run cross-vendor QA (with automatic QA-fix retries if configured)
			if waitErr := s.waitCLIRun(ctx, run.ID); waitErr != nil {
				failed++
				logf("  ✖ Cập nhật bài «%s» lỗi: %v\n", it.Title, waitErr)
				continue
			}
			qaRes, qErr := s.cliSvc.RunUpgradedQAForArticle(ctx, *it.ArticleID, "", "", "", "", pgtype.UUID{}, nil, nil)
			if qErr != nil {
				failed++
				logf("  ✖ QA sau cập nhật bài «%s» lỗi: %v\n", it.Title, qErr)
				continue
			}
			loopCfg := s.cliSvc.GetLoopConfig(ctx)
			for revAttempt := 1; (!qaRes.Passed || qaRes.BlockingFlagsCount > 0) && loopCfg.AutoReviseOnQAFail && revAttempt <= loopCfg.MaxQAAutoRevisions; revAttempt++ {
				fixInstr := "Sửa triệt để các cờ QA sau để đạt 0 cờ chặn (chỉ giữ trích dẫn nguyên văn liên tục có thật trên trang nguồn, bỏ hoặc sửa mọi luận điểm không có trích dẫn khớp): " + qaRes.RevisionRequest
				fixRun, fErr := s.cliSvc.StartArticleRevision(ctx, *it.ArticleID, fixInstr, "", "", nil, pgtype.UUID{})
				if fErr != nil {
					break
				}
				if wErr := s.waitCLIRun(ctx, fixRun.ID); wErr != nil {
					break
				}
				if nextQA, nErr := s.cliSvc.RunUpgradedQAForArticle(ctx, *it.ArticleID, "", "", "", "", pgtype.UUID{}, nil, nil); nErr == nil {
					qaRes = nextQA
				} else {
					break
				}
			}
			_, _ = s.pool.Exec(ctx, `UPDATE articles SET needs_refresh = FALSE, refresh_reason = '' WHERE id = $1`, *it.ArticleID)
			succeeded++
			logf("  ✓ Cập nhật & QA chéo hãng xong: «%s» (score=%d, flags=%d, index=%s)\n", it.Title, qaRes.QualityScore, qaRes.BlockingFlagsCount, qaRes.IndexStatus)
			continue
		}

		// New article via E2E (Approve -> Research -> Draft -> Cross-Vendor QA -> Auto-Publish noindex)
		if it.TopicID == nil || s.cliSvc == nil {
			failed++
			continue
		}
		e2eRun, eErr := s.cliSvc.StartE2ERun(ctx, *it.TopicID, "", "", nil, pgtype.UUID{})
		if eErr != nil {
			failed++
			logf("  ✖ Không khởi chạy được E2E cho «%s»: %v\n", it.Title, eErr)
			continue
		}
		finalRun, wErr := s.waitE2ERun(ctx, e2eRun.ID)
		if wErr != nil || finalRun.Status != "completed" {
			failed++
			logf("  ✖ E2E cho «%s» dừng ở trạng thái %s (%s)\n", it.Title, finalRun.Status, finalRun.ErrorMessage)
			continue
		}
		succeeded++
		if cfg.AutoPublishIndex {
			logf("  ✓ E2E + QA chéo hãng + tự động xuất bản công khai (INDEX) xong cho «%s»\n", it.Title)
		} else {
			logf("  ✓ E2E + QA chéo hãng + xuất bản noindex xong cho «%s»\n", it.Title)
		}
	}

	return "completed", len(workPlan), succeeded, failed, map[string]any{
		"quota":    quota,
		"selected": workPlan,
	}, nil
}

func (s *Service) waitCLIRun(ctx context.Context, runID uuid.UUID) error {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			var st, errMsg string
			if err := s.pool.QueryRow(ctx, `SELECT status, error_message FROM cli_runs WHERE id = $1`, runID).Scan(&st, &errMsg); err != nil {
				return err
			}
			switch st {
			case "completed":
				return nil
			case "failed", "canceled", "needs_attention":
				return errors.New(errMsg)
			}
		}
	}
}

func (s *Service) waitE2ERun(ctx context.Context, runID uuid.UUID) (struct {
	Status       string
	ErrorMessage string
}, error) {
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return struct {
				Status       string
				ErrorMessage string
			}{Status: "canceled", ErrorMessage: ctx.Err().Error()}, ctx.Err()
		case <-ticker.C:
			var st, errMsg string
			if err := s.pool.QueryRow(ctx, `SELECT status, error_message FROM e2e_runs WHERE id = $1`, runID).Scan(&st, &errMsg); err != nil {
				return struct {
					Status       string
					ErrorMessage string
				}{}, err
			}
			if st != "queued" && st != "running" {
				return struct {
					Status       string
					ErrorMessage string
				}{Status: st, ErrorMessage: errMsg}, nil
			}
		}
	}
}

// execFullDryRun executes the full daily pipeline in strict DRY-RUN mode
// (NO publishing, NO live DB mutation of published articles), producing a clear
// step-by-step log: collected -> scored -> selected -> drafted -> QA result.
func (s *Service) execFullDryRun(ctx context.Context, cfg Settings, logf func(string, ...any)) (int, int, int, map[string]any, error) {
	siteRow, err := s.defaultSite(ctx)
	if err != nil {
		return 0, 0, 0, nil, err
	}

	logf("══════════════════════════════════════════════════════════════\n")
	logf("DRY-RUN PIPELINE TỰ ĐỘNG HẰNG NGÀY (KHÔNG XUẤT BẢN CÔNG KHAI)\n")
	logf("══════════════════════════════════════════════════════════════\n\n")

	// 1. COLLECT (01:00 preview)
	logf("── [01:00] BƯỚC 1: THU THẬP CÂU HỎI (COLLECT) ──\n")
	sources, _ := s.queries.ListSourcesBySite(ctx, siteRow.ID)
	enabledSources := []string{}
	for _, src := range sources {
		if src.IsEnabled {
			enabledSources = append(enabledSources, fmt.Sprintf("%s (%s)", src.Name, src.Platform))
		}
	}
	var totalTopicsInDB, commentQuestions int
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM topics WHERE site_id = $1`, siteRow.ID).Scan(&totalTopicsInDB)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM article_comments WHERE comment_type = 'question' AND is_editorial_reply = FALSE`).Scan(&commentQuestions)
	logf("  • Nguồn kích hoạt (%d): %s\n", len(enabledSources), strings.Join(enabledSources, ", "))
	logf("  • Tổng câu hỏi trong kho: %d · Câu hỏi «Hỏi thêm» từ bình luận: %d\n\n", totalTopicsInDB, commentQuestions)

	// 2. NORMALIZE & DEDUPE (02:00 preview)
	logf("── [02:00] BƯỚC 2: CHUẨN HÓA & CHỐNG TRÙNG (NORMALIZE & DEDUPE) ──\n")
	_, _, _, normSummary, _ := s.execNormalize(ctx, cfg, true, logf)
	logf("\n")

	// 3. SCORE (03:00 preview — top 30 candidates)
	logf("── [03:00] BƯỚC 3: KIỂM TRA VN SERP & CHẤM ĐIỂM (TOP %d/NGÀY) ──\n", cfg.ScoreDailyLimit)
	candidates, existingArticles, clusterTotal, clusterWeek, err := s.LoadSelectionState(ctx, siteRow.ID)
	if err != nil {
		return 0, 0, 0, nil, err
	}
	// If there are unscored topics, simulate scoring up to 5 samples in-memory without writing!
	var unscoredSamples []struct {
		id        uuid.UUID
		clusterID uuid.UUID
		query     string
		cluster   string
		cname     string
	}
	if urows, qErr := s.pool.Query(ctx, `
		SELECT t.id, t.cluster_id, t.canonical_query_vi, c.slug, c.name
		FROM topics t
		JOIN clusters c ON c.id = t.cluster_id
		LEFT JOIN seo_analyses sa ON sa.topic_id = t.id
		LEFT JOIN articles a ON a.topic_id = t.id
		WHERE t.site_id = $1 AND t.status IN ('discovered', 'analyzed') AND sa.topic_id IS NULL AND a.id IS NULL
		ORDER BY t.pinned DESC, t.created_at DESC
		LIMIT 5
	`, siteRow.ID); qErr == nil {
		defer urows.Close()
		for urows.Next() {
			var id, cid uuid.UUID
			var q, cs, cn string
			if urows.Scan(&id, &cid, &q, &cs, &cn) == nil {
				unscoredSamples = append(unscoredSamples, struct {
					id        uuid.UUID
					clusterID uuid.UUID
					query     string
					cluster   string
					cname     string
				}{id, cid, q, cs, cn})
			}
		}
	}

	scoredPreview := make([]map[string]any, 0)
	mockSERP := scoring.MockSERPProvider{}
	dryRunPool := append([]TopicCandidate(nil), candidates...)
	for _, u := range unscoredSamples {
		serpResp, _ := mockSERP.FetchVN(ctx, u.query)
		eval := scoring.EvaluateTopic(scoring.EvaluateInput{
			OriginalQuestion:        u.query,
			CanonicalQueryVI:        u.query,
			ClusterSlug:             u.cluster,
			SERP:                    serpResp,
			SourceEngagementScore:   8,
			OfficialSourceReachable: true,
		})
		scoredPreview = append(scoredPreview, map[string]any{
			"query":   u.query,
			"cluster": u.cluster,
			"score":   eval.TotalScore,
			"bucket":  eval.RoutingBucket,
		})
		dryRunPool = append(dryRunPool, TopicCandidate{
			ID:               u.id,
			ClusterID:        u.clusterID,
			ClusterSlug:      u.cluster,
			ClusterName:      u.cname,
			CanonicalQueryVI: u.query,
			OriginalQuestion: u.query,
			Score:            eval.TotalScore,
			Status:           "analyzed",
			GatesPassed:      eval.GatesPassed,
		})
		logf("  • [Chấm thử] %d/100 (%s) — «%s»\n", eval.TotalScore, eval.RoutingBucket, truncateStr(u.query, 68))
	}
	for i, c := range candidates {
		if i >= 8 {
			break
		}
		bucket := "rejected (<60)"
		if c.Score >= cfg.EligibleScoreMin {
			bucket = fmt.Sprintf("eligible (≥%d)", cfg.EligibleScoreMin)
		} else if c.Score >= cfg.BacklogScoreMin {
			bucket = fmt.Sprintf("backlog (%d–%d)", cfg.BacklogScoreMin, cfg.EligibleScoreMin-1)
		}
		scoredPreview = append(scoredPreview, map[string]any{
			"query":   c.CanonicalQueryVI,
			"cluster": c.ClusterSlug,
			"score":   c.Score,
			"bucket":  bucket,
		})
		logf("  • [Đã chấm] %d/100 [%s] (%s) — «%s»\n", c.Score, bucket, c.ClusterSlug, truncateStr(c.CanonicalQueryVI, 64))
	}
	// If repo/DB has no unscored or scored unused candidates yet, demonstrate scoring with a real canonical VN candidate.
	if len(candidates) == 0 && len(scoredPreview) == 0 {
		demoQuery := "Cách cấu hình bản ghi DMARC cho tên miền dùng Google Workspace"
		serpResp, _ := mockSERP.FetchVN(ctx, demoQuery)
		eval := scoring.EvaluateTopic(scoring.EvaluateInput{
			OriginalQuestion:        demoQuery,
			CanonicalQueryVI:        demoQuery,
			ClusterSlug:             "email-workspace",
			SERP:                    serpResp,
			SourceEngagementScore:   12,
			OfficialSourceReachable: true,
		})
		scoredPreview = append(scoredPreview, map[string]any{
			"query":   demoQuery,
			"cluster": "email-workspace",
			"score":   eval.TotalScore,
			"bucket":  eval.RoutingBucket,
		})
		dryRunPool = append(dryRunPool, TopicCandidate{
			ID:               uuid.New(),
			ClusterID:        uuid.New(),
			ClusterSlug:      "email-workspace",
			ClusterName:      "Email & Workspace",
			CanonicalQueryVI: demoQuery,
			OriginalQuestion: demoQuery,
			Score:            eval.TotalScore,
			Status:           "analyzed",
			GatesPassed:      eval.GatesPassed,
		})
		logf("  • [Mẫu kiểm thử] %d/100 (%s) — «%s»\n", eval.TotalScore, eval.RoutingBucket, demoQuery)
	}
	logf("\n")

	// 4. SELECT (Quota, Ramp, Backpressure, 70/30 Split, Weekly Floor, >=85% Dedupe)
	logf("── [04:00] BƯỚC 4: CHỌN CHỦ ĐỀ THEO QUOTA & CÂN BẰNG CỤM (SELECTED) ──\n")
	quota := s.EvaluateQuota(ctx, cfg, time.Now())
	ksEval := s.EvaluateAndEnforceKillSwitch(ctx, 0)
	logf("  • Ngày thứ %d · Ramp: %s (%s)\n", quota.DaysSinceLaunch, quota.RampStage, quota.RampRationale)
	logf("  • Hạn mức hôm nay: %d/%d (hard cap %d) · Chờ duyệt: %d/%d · Cờ QA 7 ngày: %.1f%%\n",
		quota.TodayUsed, quota.EffectiveDailyQuota, quota.HardDailyCap, quota.PendingReviewCount, quota.BackpressureLimit, quota.QAFlagRate7dPct)
	logf("  • Kill Switch: triggered=%v (chi phí tháng AI=$%.2f/$%.2f, SERP=$%.2f/$%.2f, báo lỗi 7d=%d/%d)\n",
		ksEval.Triggered, ksEval.Metrics.MonthAISpendUSD, cfg.KSMonthlyAICapUSD,
		ksEval.Metrics.MonthSERPSpendUSD, cfg.KSMonthlySERPCapUSD, ksEval.Metrics.ErrorReports7dCount, cfg.KSErrorReports7dMax)

	simSlots := quota.RemainingToday
	if simSlots == 0 {
		simSlots = 1 // show what would be selected once a slot opens in dry-run
	}
	selected := SelectTopicsPure(cfg, simSlots, quota.DaysSinceLaunch, dryRunPool, existingArticles, clusterTotal, clusterWeek)
	for i, it := range selected {
		logf("  ✓ Chọn #%d: [%s] «%s» (điểm %d · cụm %s) — %s\n",
			i+1, it.Kind, it.Title, it.Score, it.ClusterSlug, it.SelectionReason)
	}
	if len(selected) == 0 {
		logf("  • Không có chủ đề đạt ngưỡng ≥%d (hoặc dự phòng %d–%d) để chọn.\n", cfg.EligibleScoreMin, cfg.BacklogScoreMin, cfg.EligibleScoreMin-1)
	}
	logf("\n")

	// 5. DRAFT (Dry-Run in-memory — NO publish!)
	logf("── [04:00] BƯỚC 5: VIẾT BẢN NHÁP THỬ (DRAFTED · DRY-RUN, KHÔNG LƯU/XUẤT BẢN) ──\n")
	chosenTitle := "Cách cấu hình bản ghi DMARC cho tên miền dùng Google Workspace"
	chosenCluster := "email-workspace"
	if len(selected) > 0 {
		chosenTitle = selected[0].Title
		chosenCluster = selected[0].ClusterSlug
	}
	mockAI := ai.MockGroundedProvider{}
	resOut, _ := mockAI.GenerateResearch(ctx, chosenTitle, chosenCluster, "", nil)
	draftOut, _ := mockAI.GenerateDraft(ctx, chosenTitle, chosenCluster, "", resOut, "")
	draftWords := len(strings.Fields(draftOut.DirectAnswer + " " + draftOut.BodyMarkdown))
	logf("  ✓ Đã dựng bản nháp dry-run (trong bộ nhớ, KHÔNG xuất bản):\n")
	logf("    - Tiêu đề: %s\n", draftOut.Title)
	publishModeLabel := "published (noindex — chờ duyệt)"
	if cfg.AutoPublishIndex {
		publishModeLabel = "published (INDEX công khai — tự động khi QA 0 cờ chặn)"
	}
	logf("    - Độ dài: %d từ · Nguồn chính thức: %d · Trạng thái dự kiến nếu chạy thật: %s\n\n", draftWords, len(draftOut.References), publishModeLabel)

	// 6. QA RESULT (Deterministic + Claim Map Verification + Cross-Vendor Check Status)
	logf("── [04:00] BƯỚC 6: KIỂM ĐỊNH QA (QA RESULT · DRY-RUN) ──\n")
	detQA := pipeline.RunDeterministicQA(draftOut.DirectAnswer, draftOut.ScopeLimitations, draftOut.BodyMarkdown, draftOut.References, resOut.Sources)
	qaProvSummary := "Chưa kiểm tra provider"
	if s.cliSvc != nil {
		draftProv := s.cliSvc.GetSettings(ctx).DefaultCLIProvider
		draftModel := ""
		if views, vErr := s.cliSvc.ListProviders(ctx); vErr == nil {
			for _, v := range views {
				if v.ID == draftProv {
					draftModel = v.DefaultModel
					break
				}
			}
		}
		if resolved, rErr := s.cliSvc.ResolveCrossVendorQAProvider(ctx, draftProv, draftModel, "", ""); rErr == nil {
			qaProvSummary = fmt.Sprintf("Draft=%s/%s (hãng %s) → Cross-vendor QA=%s/%s (hãng %s)",
				draftProv, draftModel, resolved.DraftVendor, resolved.Spec.ID, resolved.Model, resolved.Vendor)
		} else {
			qaProvSummary = "Cảnh báo chéo hãng: " + rErr.Error()
		}
	}
	logf("  • Cấu hình QA chéo hãng: %s\n", qaProvSummary)
	logf("  • QA định lượng: passed=%v · điểm=%d/100 · kiểm tra trích dẫn=%v · cấu trúc=%v · không bịa test=%v\n",
		detQA.Passed, detQA.QualityScore, detQA.Checks.CitationsVerified, detQA.Checks.StructureOK, detQA.Checks.NoFakeTestingOK)

	// Also summarize live cross-vendor QA results of existing articles for full visibility.
	var existingQACount, existingFlagged int
	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int,
		       COUNT(*) FILTER (WHERE jsonb_array_length(qa_flags_json) > 0)::int
		FROM articles WHERE site_id = $1 AND rejected_mode = ''
	`, siteRow.ID).Scan(&existingQACount, &existingFlagged)
	logf("  • Tổng quan kho bài hiện tại: %d bài · %d bài đang có cờ QA chưa xử lý · %d bài chờ duyệt (noindex)\n",
		existingQACount, existingFlagged, quota.PendingReviewCount)
	logf("  • [DRY-RUN] Không ghi bài mới, không xuất bản, không gửi DataForSEO trả phí.\n")

	summary := map[string]any{
		"dry_run":            true,
		"collected_sources":  enabledSources,
		"total_topics_in_db": totalTopicsInDB,
		"normalize":          normSummary,
		"scored_preview":     scoredPreview,
		"quota":              quota,
		"kill_switch":        ksEval,
		"selected":           selected,
		"draft_preview": map[string]any{
			"title":      draftOut.Title,
			"cluster":    chosenCluster,
			"word_count": draftWords,
			"refs_count": len(draftOut.References),
			"published":  false,
		},
		"qa_result": map[string]any{
			"cross_vendor_config": qaProvSummary,
			"deterministic_qa":    detQA,
		},
	}
	return len(scoredPreview), len(selected), 0, summary, nil
}

func (s *Service) GetRun(ctx context.Context, id uuid.UUID) (AutomationRun, error) {
	var run AutomationRun
	var sumRaw []byte
	var attempts int16
	err := s.pool.QueryRow(ctx, `
		SELECT id, run_date_vn, stage, dry_run, status, attempts, items_processed, items_succeeded, items_failed,
		       cost_usd, summary_json, log_output, error_message, started_at, finished_at, created_at
		FROM automation_runs WHERE id = $1
	`, id).Scan(
		&run.ID, &run.RunDateVN, &run.Stage, &run.DryRun, &run.Status, &attempts,
		&run.ItemsProcessed, &run.ItemsSucceeded, &run.ItemsFailed, &run.CostUSD,
		&sumRaw, &run.LogOutput, &run.ErrorMessage, &run.StartedAt, &run.FinishedAt, &run.CreatedAt,
	)
	run.Attempts = int(attempts)
	_ = json.Unmarshal(sumRaw, &run.Summary)
	return run, err
}

func (s *Service) ListRuns(ctx context.Context, limit int) []AutomationRun {
	if limit <= 0 {
		limit = 25
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, run_date_vn, stage, dry_run, status, attempts, items_processed, items_succeeded, items_failed,
		       cost_usd, summary_json, log_output, error_message, started_at, finished_at, created_at
		FROM automation_runs
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return []AutomationRun{}
	}
	defer rows.Close()
	out := make([]AutomationRun, 0)
	for rows.Next() {
		var run AutomationRun
		var sumRaw []byte
		var attempts int16
		if rows.Scan(
			&run.ID, &run.RunDateVN, &run.Stage, &run.DryRun, &run.Status, &attempts,
			&run.ItemsProcessed, &run.ItemsSucceeded, &run.ItemsFailed, &run.CostUSD,
			&sumRaw, &run.LogOutput, &run.ErrorMessage, &run.StartedAt, &run.FinishedAt, &run.CreatedAt,
		) == nil {
			run.Attempts = int(attempts)
			_ = json.Unmarshal(sumRaw, &run.Summary)
			out = append(out, run)
		}
	}
	return out
}

func truncateStr(s string, maxRunes int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxRunes {
		return string(r)
	}
	return string(r[:maxRunes]) + "…"
}
