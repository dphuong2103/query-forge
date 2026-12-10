package automation

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestDueStagesAtAsiaHoChiMinh(t *testing.T) {
	cfg := DefaultSettings()
	loc := VietnamLocation("Asia/Ho_Chi_Minh")

	// 00:30 VN -> nothing due yet
	_, due00 := DueStagesAt(cfg, time.Date(2026, 12, 6, 0, 30, 0, 0, loc))
	if len(due00) != 0 {
		t.Fatalf("expected 0 stages at 00:30 VN, got %v", due00)
	}

	// 01:05 VN -> collect only
	_, due01 := DueStagesAt(cfg, time.Date(2026, 12, 6, 1, 5, 0, 0, loc))
	if len(due01) != 1 || due01[0] != "collect" {
		t.Fatalf("expected [collect] at 01:05 VN, got %v", due01)
	}

	// 04:15 VN Monday -> collect, normalize, score, draft (no Sunday refresh)
	_, due04Mon := DueStagesAt(cfg, time.Date(2026, 12, 7, 4, 15, 0, 0, loc))
	if len(due04Mon) != 4 || due04Mon[3] != "draft" {
		t.Fatalf("expected 4 daily stages on Monday 04:15 VN, got %v", due04Mon)
	}

	// 05:10 VN Sunday -> all 4 daily + weekly refresh
	_, due05Sun := DueStagesAt(cfg, time.Date(2026, 12, 6, 5, 10, 0, 0, loc))
	if len(due05Sun) != 5 || due05Sun[4] != "refresh" {
		t.Fatalf("expected 5 stages on Sunday 05:10 VN, got %v", due05Sun)
	}
}

func TestComputeQuotaRampBackpressureAndHardCap(t *testing.T) {
	cfg := DefaultSettings()
	cfg.AutoPublishIndex = false // test manual-review mode (backpressure + pending-review ramp guard)

	// Days 1-14 -> 1/day
	q1 := ComputeQuotaPure(cfg, 7, 0, 5.0, 0, 0)
	if q1.EffectiveDailyQuota != 1 || q1.RemainingToday != 1 || q1.RampStage != "initial_ramp" {
		t.Fatalf("day 7 expected 1/day initial_ramp, got %+v", q1)
	}

	// Day 15 with QA flag rate < 20% and pending < 3 -> 2/day
	q2 := ComputeQuotaPure(cfg, 15, 2, 12.0, 0, 0)
	if q2.EffectiveDailyQuota != 2 || q2.RemainingToday != 2 || q2.RampStage != "ramped_up" {
		t.Fatalf("day 15 clean expected 2/day ramped_up, got %+v", q2)
	}

	// Day 15 with QA flag rate >= 20% -> stays 1/day
	q3 := ComputeQuotaPure(cfg, 20, 1, 22.0, 0, 0)
	if q3.EffectiveDailyQuota != 1 || q3.RampStage != "ramp_held_back" {
		t.Fatalf("day 20 high QA flag rate expected held at 1/day, got %+v", q3)
	}

	// Day 15 with pending >= 3 -> stays 1/day
	q4 := ComputeQuotaPure(cfg, 20, 3, 5.0, 0, 0)
	if q4.EffectiveDailyQuota != 1 || q4.RampStage != "ramp_held_back" {
		t.Fatalf("day 20 pending=3 expected held at 1/day, got %+v", q4)
	}

	// Backpressure: >= 5 pending review -> 0/day stops completely
	q5 := ComputeQuotaPure(cfg, 25, 5, 0.0, 0, 0)
	if !q5.BackpressureActive || q5.EffectiveDailyQuota != 0 || q5.RemainingToday != 0 {
		t.Fatalf("pending=5 expected backpressure stop, got %+v", q5)
	}

	// Stale articles reserve 1 slot/day
	q6 := ComputeQuotaPure(cfg, 20, 1, 5.0, 0, 2)
	if q6.ReservedForUpdates != 1 || q6.AvailableForNewDrafts != 1 {
		t.Fatalf("expected 1 reserved for update + 1 new draft, got %+v", q6)
	}

	// Hard cap 3/day including updates
	q7 := ComputeQuotaPure(cfg, 20, 0, 0.0, 3, 1)
	if q7.RemainingToday != 0 {
		t.Fatalf("expected 0 remaining after hard cap 3 used, got %+v", q7)
	}
}

func TestComputeQuotaAutoPublishIndexMode(t *testing.T) {
	cfg := DefaultSettings()
	cfg.AutoPublishIndex = true

	// Hands-free Auto-Publish (INDEX) mode does NOT stop for old pending noindex articles
	q1 := ComputeQuotaPure(cfg, 20, 8, 5.0, 0, 0)
	if q1.BackpressureActive || q1.EffectiveDailyQuota != 2 || q1.RemainingToday != 2 || q1.RampStage != "ramped_up" {
		t.Fatalf("auto_publish_index should bypass pending-review backpressure & ramp guard, got %+v", q1)
	}

	// Still holds back ramp when 7d QA flag rate >= 20% and still enforces hard daily cap
	q2 := ComputeQuotaPure(cfg, 20, 8, 25.0, 0, 0)
	if q2.EffectiveDailyQuota != 1 || q2.RampStage != "ramp_held_back" {
		t.Fatalf("high QA flag rate should still hold ramp in auto_publish_index mode, got %+v", q2)
	}
	q3 := ComputeQuotaPure(cfg, 20, 0, 0.0, 3, 0)
	if q3.RemainingToday != 0 {
		t.Fatalf("hard daily cap must still apply in auto_publish_index mode, got %+v", q3)
	}
}

func TestEvaluateKillSwitchAllSixConditions(t *testing.T) {
	cfg := DefaultSettings()

	clean := EvaluateKillSwitchPure(cfg, KillSwitchMetrics{
		QAFlagRate7dPct:        10,
		IndexedDropWoWPct:      5,
		GSCManualAction:        false,
		MonthAISpendUSD:        12,
		MonthSERPSpendUSD:      5,
		LastSourceFetchFailPct: 5,
		ErrorReports7dCount:    1,
	})
	if clean.Triggered {
		t.Fatalf("expected clean metrics not to trigger kill switch: %+v", clean.Reasons)
	}

	triggers := []struct {
		name string
		m    KillSwitchMetrics
	}{
		{"qa_flag_rate_gt_30", KillSwitchMetrics{QAFlagRate7dPct: 31}},
		{"indexed_drop_gt_20", KillSwitchMetrics{IndexedDropWoWPct: 25}},
		{"gsc_manual_action", KillSwitchMetrics{GSCManualAction: true}},
		{"monthly_ai_cap_50", KillSwitchMetrics{MonthAISpendUSD: 50}},
		{"monthly_serp_cap", KillSwitchMetrics{MonthSERPSpendUSD: 25}},
		{"source_fetch_fail_gt_20", KillSwitchMetrics{LastSourceFetchFailPct: 25}},
		{"error_reports_7d_ge_3", KillSwitchMetrics{ErrorReports7dCount: 3}},
	}
	for _, tc := range triggers {
		t.Run(tc.name, func(t *testing.T) {
			ev := EvaluateKillSwitchPure(cfg, tc.m)
			if !ev.Triggered || len(ev.Reasons) == 0 {
				t.Fatalf("expected kill switch to trigger for %s", tc.name)
			}
		})
	}
}

func TestSelectTopics70_30BacklogAnd85Dedupe(t *testing.T) {
	cfg := DefaultSettings()
	cEmail := uuid.New()
	cWP := uuid.New()
	existingArtID := uuid.New()

	candidates := []TopicCandidate{
		{ID: uuid.New(), ClusterID: cEmail, ClusterSlug: "email-workspace", CanonicalQueryVI: "Cách cấu hình bản ghi SPF dài an toàn qua DNS/UDP", Score: 92, GatesPassed: true},
		{ID: uuid.New(), ClusterID: cEmail, ClusterSlug: "email-workspace", CanonicalQueryVI: "Cách cấu hình DKIM trên Cloudflare cho Google Workspace", Score: 88, GatesPassed: true},
		{ID: uuid.New(), ClusterID: cWP, ClusterSlug: "wordpress-hosting", CanonicalQueryVI: "Cách tối ưu Redis Object Cache trên WordPress", Score: 78, GatesPassed: true},
		{ID: uuid.New(), ClusterID: cWP, ClusterSlug: "wordpress-hosting", CanonicalQueryVI: "Chủ đề điểm thấp bị loại", Score: 52, GatesPassed: true},
	}
	existing := []ExistingArticleRef{
		{ID: existingArtID, ClusterID: cEmail, Title: "Cấu hình bản ghi SPF dài an toàn qua DNS/UDP", QueryKey: "cach cau hinh ban ghi spf dai an toan qua dns udp"},
	}

	// Cluster cWP has 0 articles this week, cEmail has 2 -> weekly floor picks cWP first!
	picks := SelectTopicsPure(cfg, 2, 10, candidates, existing, map[uuid.UUID]int{cEmail: 4, cWP: 0}, map[uuid.UUID]int{cEmail: 2, cWP: 0})
	if len(picks) != 2 {
		t.Fatalf("expected 2 picks, got %d", len(picks))
	}
	if picks[0].ClusterID != cWP {
		t.Fatalf("expected weekly cluster floor to pick cWP first, got %s", picks[0].ClusterSlug)
	}
	// Second pick is the highest-scoring cEmail candidate (92) which is >=85% similar to existing SPF article -> update_existing!
	if picks[1].Kind != "update_existing" || picks[1].ArticleID == nil || *picks[1].ArticleID != existingArtID {
		t.Fatalf("expected >=85%% similar topic to become update_existing targeting %s, got %+v", existingArtID, picks[1])
	}

	// Backlog 60-74 only used when NO >=75 remain
	backlogOnly := []TopicCandidate{
		{ID: uuid.New(), ClusterID: cWP, ClusterSlug: "wordpress-hosting", CanonicalQueryVI: "Hướng dẫn backup WordPress tự động", Score: 66, GatesPassed: true},
	}
	bp := SelectTopicsPure(cfg, 1, 10, backlogOnly, nil, map[uuid.UUID]int{}, map[uuid.UUID]int{})
	if len(bp) != 1 || bp[0].Score != 66 {
		t.Fatalf("expected fallback to 60-74 backlog when no >=75 items remain, got %+v", bp)
	}
}

func TestHashNormalizedSourceContentAndMeaningfulChange(t *testing.T) {
	h1, l1 := HashNormalizedSourceContent("RFC 7208 Updated 2026-12-01. SPF implementations MUST limit DNS lookups to 10.")
	h2, l2 := HashNormalizedSourceContent("RFC 7208 Updated 2026-12-05.   SPF implementations MUST limit DNS lookups to 10.")
	if h1 != h2 || l1 != l2 {
		t.Fatalf("expected volatile date/whitespace normalization to yield identical hash")
	}

	h3, l3 := HashNormalizedSourceContent("RFC 7208 Updated 2026-12-05. SPF implementations MUST limit DNS lookups to 10 and ptr SHOULD NOT be published because reverse DNS lookups are unreliable and slow.")
	if !IsMeaningfulSourceChange(h1, l1, h3, l3) {
		t.Fatalf("expected meaningful content addition to be detected")
	}
}
