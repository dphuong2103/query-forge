"use client";

import { FormEvent, useState } from "react";
import type { SiteWithSettings } from "@/lib/api";

export interface AutomationSettingsRecord {
  timezone: string;
  launch_date: string;
  collect_time: string;
  normalize_time: string;
  score_time: string;
  draft_time: string;
  refresh_weekday: number;
  refresh_time: string;
  score_daily_limit: number;
  eligible_score_min: number;
  backlog_score_min: number;
  dedupe_similarity_threshold: number;
  high_score_ratio_pct: number;
  cluster_balance_until_day: number;
  cluster_weekly_min_articles: number;
  ramp_initial_days: number;
  ramp_initial_quota: number;
  ramp_step2_quota: number;
  ramp_max_qa_flag_rate_pct: number;
  ramp_max_pending_review: number;
  hard_daily_cap: number;
  backpressure_pending_limit: number;
  stale_update_reserved_slots: number;
  max_owner_rewrites: number;
  auto_publish_index: boolean;
  ks_qa_flag_rate_7d_pct: number;
  ks_indexed_drop_wow_pct: number;
  ks_monthly_ai_cap_usd: number;
  ks_monthly_serp_cap_usd: number;
  ks_source_fetch_fail_pct: number;
  ks_error_reports_7d_max: number;
  paused: boolean;
  pause_reason: string;
  gsc_manual_action: boolean;
  gsc_manual_action_note: string;
  gsc_indexed_curr_week: number;
  gsc_indexed_prev_week: number;
}

export interface SettingsChangelogItem {
  id: string;
  changed_by_name: string;
  action: string;
  reason: string;
  diff_json: Record<string, { from?: unknown; to?: unknown } | unknown>;
  created_at: string;
}

export interface AutomationSettingsPayload {
  settings: AutomationSettingsRecord;
  changelog: SettingsChangelogItem[];
}

const DEFAULT_AUTO: AutomationSettingsRecord = {
  timezone: "Asia/Ho_Chi_Minh",
  launch_date: new Date().toISOString().slice(0, 10),
  collect_time: "01:00",
  normalize_time: "02:00",
  score_time: "03:00",
  draft_time: "04:00",
  refresh_weekday: 0,
  refresh_time: "05:00",
  score_daily_limit: 30,
  eligible_score_min: 75,
  backlog_score_min: 60,
  dedupe_similarity_threshold: 0.85,
  high_score_ratio_pct: 70,
  cluster_balance_until_day: 60,
  cluster_weekly_min_articles: 1,
  ramp_initial_days: 14,
  ramp_initial_quota: 1,
  ramp_step2_quota: 2,
  ramp_max_qa_flag_rate_pct: 20,
  ramp_max_pending_review: 3,
  hard_daily_cap: 3,
  backpressure_pending_limit: 5,
  stale_update_reserved_slots: 1,
  max_owner_rewrites: 2,
  auto_publish_index: true,
  ks_qa_flag_rate_7d_pct: 30,
  ks_indexed_drop_wow_pct: 20,
  ks_monthly_ai_cap_usd: 50,
  ks_monthly_serp_cap_usd: 25,
  ks_source_fetch_fail_pct: 20,
  ks_error_reports_7d_max: 3,
  paused: false,
  pause_reason: "",
  gsc_manual_action: false,
  gsc_manual_action_note: "",
  gsc_indexed_curr_week: 0,
  gsc_indexed_prev_week: 0,
};

export default function SettingsClient({
  initialSite,
  initialAutomation,
}: {
  initialSite: SiteWithSettings | null;
  initialAutomation: AutomationSettingsPayload | null;
}) {
  const [cfg, setCfg] = useState<AutomationSettingsRecord>(
    initialAutomation?.settings || DEFAULT_AUTO
  );
  const [changelog, setChangelog] = useState<SettingsChangelogItem[]>(
    initialAutomation?.changelog || []
  );
  const [changeReason, setChangeReason] = useState("");
  const [savingAuto, setSavingAuto] = useState(false);

  // Legacy site settings
  const [hubMin, setHubMin] = useState(
    initialSite?.hub_min_published_articles ?? 5
  );
  const [dailyAI, setDailyAI] = useState(
    initialSite?.daily_ai_budget_usd ?? 5.0
  );
  const [dailySERP, setDailySERP] = useState(
    initialSite?.daily_serp_budget_usd ?? 2.0
  );
  const [perJobAI, setPerJobAI] = useState(
    initialSite?.per_job_ai_budget_usd ?? 1.0
  );
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  function setNum<K extends keyof AutomationSettingsRecord>(
    key: K,
    val: number
  ) {
    setCfg((prev) => ({ ...prev, [key]: val }));
  }

  async function handleSaveAutomation(e: FormEvent) {
    e.preventDefault();
    setNotice(null);
    setError(null);
    setSavingAuto(true);
    try {
      const res = await fetch("/api/admin/automation/settings", {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          settings: cfg,
          reason:
            changeReason.trim() || "Cập nhật thông số pipeline tự động",
        }),
      });
      const d = (await res.json().catch(() => ({}))) as {
        settings?: AutomationSettingsRecord;
        changelog?: SettingsChangelogItem[];
        error?: string;
      };
      if (!res.ok || !d.settings) {
        setError(d.error || "Lưu cấu hình pipeline thất bại");
        return;
      }
      setCfg(d.settings);
      if (d.changelog) setChangelog(d.changelog);
      setChangeReason("");

      // Sync daily cap & budgets to site settings as well
      if (initialSite) {
        await fetch(`/api/admin/sites/${initialSite.id}/settings`, {
          method: "PATCH",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            auto_publish: initialSite.auto_publish,
            daily_publish_cap: Number(cfg.hard_daily_cap),
            target_daily_cadence_min: Number(cfg.ramp_initial_quota),
            target_daily_cadence_max: Number(cfg.ramp_step2_quota),
            hub_min_published_articles: Number(hubMin),
            daily_ai_budget_usd: Number(dailyAI),
            daily_serp_budget_usd: Number(dailySERP),
            per_job_ai_budget_usd: Number(perJobAI),
          }),
        });
      }
      setNotice("✓ Đã lưu toàn bộ thông số lịch chạy, hạn mức, ngưỡng chọn chủ đề & Kill Switch (đã ghi Change Log).");
    } finally {
      setSavingAuto(false);
    }
  }

  return (
    <>
      <header className="bg-light-surface-card border-b border-light-admin-border px-gutter-lg h-16 flex items-center justify-between">
        <h1 className="font-headline text-xl font-semibold">
          Cấu hình Pipeline tự động &amp; An toàn
        </h1>
        <span className="font-code text-xs text-light-admin-on-surface-variant">
          Múi giờ: {cfg.timezone}
        </span>
      </header>

      <main className="flex-1 p-gutter-lg max-w-5xl flex flex-col gap-6">
        {notice && (
          <div className="rounded border border-primary-border bg-primary-container px-4 py-2 text-xs text-on-primary-container">
            {notice}
          </div>
        )}
        {error && (
          <div className="rounded border border-danger bg-danger-container px-4 py-2 text-xs text-on-danger-container">
            {error}
          </div>
        )}

        <form onSubmit={handleSaveAutomation} className="flex flex-col gap-5 text-xs">
          {/* 1. Schedule (Asia/Ho_Chi_Minh) */}
          <section className="bg-light-surface-card border border-light-admin-border rounded-lg p-5 flex flex-col gap-3">
            <h2 className="font-headline text-sm font-semibold">
              1. Lịch chạy hằng ngày &amp; hàng tuần ({cfg.timezone})
            </h2>
            <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-3">
              <label className="flex flex-col gap-1">
                <span className="font-medium">01:00 Thu thập</span>
                <input
                  type="time"
                  value={cfg.collect_time}
                  onChange={(e) =>
                    setCfg((p) => ({ ...p, collect_time: e.target.value }))
                  }
                  className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">02:00 Chuẩn hóa</span>
                <input
                  type="time"
                  value={cfg.normalize_time}
                  onChange={(e) =>
                    setCfg((p) => ({ ...p, normalize_time: e.target.value }))
                  }
                  className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">03:00 SERP &amp; Chấm điểm</span>
                <input
                  type="time"
                  value={cfg.score_time}
                  onChange={(e) =>
                    setCfg((p) => ({ ...p, score_time: e.target.value }))
                  }
                  className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">
                  04:00 Viết + QA + {cfg.auto_publish_index ? "Auto-Publish INDEX" : "noindex"}
                </span>
                <input
                  type="time"
                  value={cfg.draft_time}
                  onChange={(e) =>
                    setCfg((p) => ({ ...p, draft_time: e.target.value }))
                  }
                  className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Ngày Refresh tuần</span>
                <select
                  value={cfg.refresh_weekday}
                  onChange={(e) =>
                    setNum("refresh_weekday", Number(e.target.value))
                  }
                  className="rounded border border-light-admin-border bg-light-surface-card px-2 py-1.5"
                >
                  <option value={0}>Chủ nhật</option>
                  <option value={1}>Thứ 2</option>
                  <option value={2}>Thứ 3</option>
                  <option value={3}>Thứ 4</option>
                  <option value={4}>Thứ 5</option>
                  <option value={5}>Thứ 6</option>
                  <option value={6}>Thứ 7</option>
                </select>
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Giờ Refresh</span>
                <input
                  type="time"
                  value={cfg.refresh_time}
                  onChange={(e) =>
                    setCfg((p) => ({ ...p, refresh_time: e.target.value }))
                  }
                  className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
                />
              </label>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-1">
              <label className="flex flex-col gap-1">
                <span className="font-medium">Ngày bắt đầu vận hành (tính Ramp 14/60/90 ngày)</span>
                <input
                  type="date"
                  value={cfg.launch_date}
                  onChange={(e) =>
                    setCfg((p) => ({ ...p, launch_date: e.target.value }))
                  }
                  className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Múi giờ (Timezone)</span>
                <input
                  type="text"
                  value={cfg.timezone}
                  onChange={(e) =>
                    setCfg((p) => ({ ...p, timezone: e.target.value }))
                  }
                  className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
                />
              </label>
            </div>
          </section>

          {/* 2. Publishing Quota, Ramp & Backpressure */}
          <section className="bg-light-surface-card border border-light-admin-border rounded-lg p-5 flex flex-col gap-3">
            <h2 className="font-headline text-sm font-semibold">
              2. Hạn mức xuất bản, Ramp &amp; Backpressure
            </h2>
            <label className="flex items-start gap-2.5 rounded-lg border border-primary/30 bg-primary-container/25 px-3.5 py-2.5 cursor-pointer">
              <input
                type="checkbox"
                checked={Boolean(cfg.auto_publish_index)}
                onChange={(e) =>
                  setCfg((p) => ({ ...p, auto_publish_index: e.target.checked }))
                }
                className="mt-0.5 h-4 w-4 accent-primary"
              />
              <span className="flex flex-col gap-0.5 text-xs">
                <strong className="text-light-admin-on-surface">
                  Tự động xuất bản &amp; lập chỉ mục công khai (INDEX) không cần duyệt tay
                </strong>
                <span className="text-[11px] text-light-admin-on-surface-variant">
                  Khi bật: bài viết vượt qua QA chéo hãng với 0 cờ chặn sẽ tự động xuất bản ở trạng thái <code>index</code> (vào sitemap ngay lập tức) và không bị backpressure chờ duyệt làm dừng lịch hằng ngày. Bài còn cờ QA vẫn tự động viết lại tối đa 2 lần hoặc giữ lại ở mục «Bị QA gắn cờ».
                </span>
              </span>
            </label>
            <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-3">
              <label className="flex flex-col gap-1">
                <span className="font-medium">Số ngày Ramp đầu</span>
                <input type="number" min={0} value={cfg.ramp_initial_days} onChange={(e) => setNum("ramp_initial_days", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Quota Ngày 1–14 (bài/ngày)</span>
                <input type="number" min={1} max={10} value={cfg.ramp_initial_quota} onChange={(e) => setNum("ramp_initial_quota", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Quota từ Ngày 15+ (bài/ngày)</span>
                <input type="number" min={1} max={10} value={cfg.ramp_step2_quota} onChange={(e) => setNum("ramp_step2_quota", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Trần cứng / ngày (Hard cap)</span>
                <input type="number" min={1} max={20} value={cfg.hard_daily_cap} onChange={(e) => setNum("hard_daily_cap", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">ĐK nâng cấp: QA flag 7d &lt; (%)</span>
                <input type="number" step="0.5" value={cfg.ramp_max_qa_flag_rate_pct} onChange={(e) => setNum("ramp_max_qa_flag_rate_pct", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">ĐK nâng cấp: Chờ duyệt &lt; (bài)</span>
                <input type="number" min={1} value={cfg.ramp_max_pending_review} onChange={(e) => setNum("ramp_max_pending_review", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Backpressure dừng khi ≥ (bài)</span>
                <input type="number" min={1} value={cfg.backpressure_pending_limit} onChange={(e) => setNum("backpressure_pending_limit", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Slot/ngày dành cho cập nhật</span>
                <input type="number" min={0} max={3} value={cfg.stale_update_reserved_slots} onChange={(e) => setNum("stale_update_reserved_slots", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Tối đa lượt yêu cầu viết lại</span>
                <input type="number" min={1} max={5} value={cfg.max_owner_rewrites} onChange={(e) => setNum("max_owner_rewrites", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Ngưỡng mở chuyên mục (bài)</span>
                <input type="number" min={1} value={hubMin} onChange={(e) => setHubMin(Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
            </div>
          </section>

          {/* 3. Topic Selection & Dedupe */}
          <section className="bg-light-surface-card border border-light-admin-border rounded-lg p-5 flex flex-col gap-3">
            <h2 className="font-headline text-sm font-semibold">
              3. Chọn chủ đề, Cân bằng cụm &amp; Chống trùng
            </h2>
            <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-3">
              <label className="flex flex-col gap-1">
                <span className="font-medium">Giới hạn SERP / ngày (ứng viên)</span>
                <input type="number" min={1} max={200} value={cfg.score_daily_limit} onChange={(e) => setNum("score_daily_limit", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Điểm tối thiểu tự viết (≥)</span>
                <input type="number" min={1} max={100} value={cfg.eligible_score_min} onChange={(e) => setNum("eligible_score_min", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Điểm hàng chờ dự phòng (≥)</span>
                <input type="number" min={0} max={99} value={cfg.backlog_score_min} onChange={(e) => setNum("backlog_score_min", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Ngưỡng trùng → cập nhật (0.5–1)</span>
                <input type="number" step="0.01" min={0.5} max={1} value={cfg.dedupe_similarity_threshold} onChange={(e) => setNum("dedupe_similarity_threshold", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Tỷ lệ chọn điểm cao (%)</span>
                <input type="number" min={0} max={100} value={cfg.high_score_ratio_pct} onChange={(e) => setNum("high_score_ratio_pct", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Cân bằng cụm 70/30 đến Ngày</span>
                <input type="number" min={1} value={cfg.cluster_balance_until_day} onChange={(e) => setNum("cluster_balance_until_day", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Tối thiểu mỗi cụm / tuần (bài)</span>
                <input type="number" min={0} value={cfg.cluster_weekly_min_articles} onChange={(e) => setNum("cluster_weekly_min_articles", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
            </div>
          </section>

          {/* 4. Kill Switch & Spend Caps */}
          <section className="bg-light-surface-card border border-danger/40 rounded-lg p-5 flex flex-col gap-3">
            <h2 className="font-headline text-sm font-semibold text-danger">
              4. Kill Switch tự động &amp; Giới hạn ngân sách
            </h2>
            <div className="grid grid-cols-2 sm:grid-cols-3 gap-3">
              <label className="flex flex-col gap-1">
                <span className="font-medium">QA flag rate 7d &gt; (%)</span>
                <input type="number" step="1" value={cfg.ks_qa_flag_rate_7d_pct} onChange={(e) => setNum("ks_qa_flag_rate_7d_pct", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Trang index giảm WoW &gt; (%)</span>
                <input type="number" step="1" value={cfg.ks_indexed_drop_wow_pct} onChange={(e) => setNum("ks_indexed_drop_wow_pct", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Trần AI API tháng (USD)</span>
                <input type="number" step="1" value={cfg.ks_monthly_ai_cap_usd} onChange={(e) => setNum("ks_monthly_ai_cap_usd", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Trần DataForSEO tháng (USD)</span>
                <input type="number" step="1" value={cfg.ks_monthly_serp_cap_usd} onChange={(e) => setNum("ks_monthly_serp_cap_usd", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Lỗi tải nguồn / run &gt; (%)</span>
                <input type="number" step="1" value={cfg.ks_source_fetch_fail_pct} onChange={(e) => setNum("ks_source_fetch_fail_pct", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Báo nội dung sai 7d ≥ (lượt)</span>
                <input type="number" min={1} value={cfg.ks_error_reports_7d_max} onChange={(e) => setNum("ks_error_reports_7d_max", Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Ngân sách AI ngày (USD)</span>
                <input type="number" step="0.5" value={dailyAI} onChange={(e) => setDailyAI(Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Ngân sách SERP ngày (USD)</span>
                <input type="number" step="0.5" value={dailySERP} onChange={(e) => setDailySERP(Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Trần AI / 1 job (USD)</span>
                <input type="number" step="0.1" value={perJobAI} onChange={(e) => setPerJobAI(Number(e.target.value))} className="rounded border border-light-admin-border px-2.5 py-1.5 font-code" />
              </label>
            </div>
            <label className="flex items-center gap-2 pt-2 cursor-pointer">
              <input
                type="checkbox"
                checked={cfg.gsc_manual_action}
                onChange={(e) =>
                  setCfg((p) => ({ ...p, gsc_manual_action: e.target.checked }))
                }
                className="rounded border-danger text-danger"
              />
              <span className="font-medium text-danger">
                Google Search Console có Manual Action (bật sẽ kích hoạt Kill Switch)
              </span>
            </label>
          </section>

          {/* Save Bar with Change Log Reason */}
          <div className="bg-light-surface-card border border-light-admin-border rounded-lg p-4 flex flex-wrap items-center gap-3">
            <input
              type="text"
              value={changeReason}
              onChange={(e) => setChangeReason(e.target.value)}
              placeholder="Ghi chú lý do thay đổi cấu hình (lưu vào Change Log)..."
              className="flex-1 min-w-[260px] rounded border border-light-admin-border px-3 py-2 text-xs"
            />
            <button
              type="submit"
              disabled={savingAuto}
              className="px-4 py-2 rounded bg-primary text-on-primary text-xs font-semibold disabled:opacity-40"
            >
              {savingAuto ? "Đang lưu..." : "Lưu cấu hình & ghi Change Log"}
            </button>
          </div>
        </form>

        {/* Change Log History */}
        <section className="bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
          <div className="px-4 py-3 border-b border-light-admin-border bg-light-admin-surface text-xs font-semibold">
            Lịch sử thay đổi cấu hình &amp; Tạm dừng / Khôi phục (Change Log)
          </div>
          {changelog.length === 0 ? (
            <p className="p-4 text-xs text-light-admin-on-surface-variant">
              Chưa có thay đổi cấu hình nào được ghi nhận.
            </p>
          ) : (
            <ul className="divide-y divide-light-admin-border text-xs">
              {changelog.map((item) => (
                <li key={item.id} className="px-4 py-3 flex flex-col gap-1">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <span className="px-2 py-0.5 rounded bg-light-admin-surface border border-light-admin-border font-code text-[10px] font-semibold">
                        {item.action}
                      </span>
                      <span className="font-semibold">{item.changed_by_name}</span>
                      <span className="text-light-admin-on-surface-variant">
                        — {item.reason || "Không ghi chú"}
                      </span>
                    </div>
                    <span className="font-code text-[11px] text-light-admin-on-surface-variant">
                      {new Date(item.created_at).toLocaleString("vi-VN")}
                    </span>
                  </div>
                  {item.diff_json && Object.keys(item.diff_json).length > 0 && (
                    <pre className="font-code text-[10px] text-light-admin-on-surface-variant bg-light-admin-surface rounded p-2 overflow-x-auto">
                      {JSON.stringify(item.diff_json)}
                    </pre>
                  )}
                </li>
              ))}
            </ul>
          )}
        </section>
      </main>
    </>
  );
}
