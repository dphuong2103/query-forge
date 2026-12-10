"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import SafeMarkdown from "@/components/SafeMarkdown";

export interface DashboardClaim {
  id: string;
  claim: string;
  source_url: string;
  quote: string;
  verified: boolean;
  match_method?: string;
}

export interface DashboardQAFlag {
  id: string;
  type: string;
  severity: string;
  term?: string;
  claim?: string;
  source_url?: string;
  quote?: string;
  message: string;
  suggested_fix?: string;
  resolved: boolean;
}

export interface DashboardArticle {
  id: string;
  slug: string;
  cluster_id: string;
  cluster_slug: string;
  cluster_name: string;
  title: string;
  meta_description: string;
  direct_answer: string;
  scope_limitations: string;
  body_markdown: string;
  references_json: Array<{ title: string; url: string; accessed_at: string }>;
  status: string;
  index_status: string;
  draft_provider: string;
  draft_model: string;
  qa_provider: string;
  qa_model: string;
  claim_map_json: DashboardClaim[];
  top_claims: DashboardClaim[];
  qa_flags_json: DashboardQAFlag[];
  unresolved_blocking_flags: number;
  human_claim_checks_json: Array<{ claim_id: string; checked: boolean }>;
  needs_refresh: boolean;
  refresh_reason: string;
  open_error_reports: number;
  owner_rewrite_count: number;
  rejected_mode: string;
  latest_qa_score: number;
  latest_qa_passed: boolean;
  latest_qa_findings: string[];
  updated_at: string;
}

export interface DashboardComment {
  id: string;
  article_id: string;
  article_title: string;
  article_slug: string;
  cluster_slug: string;
  comment_type: string;
  author_name: string;
  body: string;
  status: string;
  created_at: string;
}

export interface DashboardTopic {
  id: string;
  cluster_id: string;
  cluster_slug: string;
  cluster_name: string;
  canonical_query_vi: string;
  original_question: string;
  status: string;
  total_score: number;
  confidence: string;
  routing_bucket: string;
  gates_passed: boolean;
  breakdown_json: Array<{
    key: string;
    label: string;
    score: number;
    max_score: number;
    provenance: string[];
    evidence: string;
  }>;
  pinned: boolean;
  skipped: boolean;
  blocked: boolean;
  update_target_article_id?: string | null;
  similarity_score: number;
  updated_at: string;
}

export interface DashboardCluster {
  cluster_id: string;
  cluster_slug: string;
  cluster_name: string;
  published_count: number;
  indexed_count: number;
  noindex_count: number;
  impressions: number;
  clicks: number;
  ctr_pct: number;
  decision: "SCALE" | "WATCH" | "KILL" | string;
  decision_rationale: string;
}

export interface AutomationRunRow {
  id: string;
  run_date_vn: string;
  stage: string;
  dry_run: boolean;
  status: string;
  attempts: number;
  items_processed: number;
  items_succeeded: number;
  items_failed: number;
  cost_usd: number;
  summary_json: Record<string, unknown>;
  log_output: string;
  error_message: string;
  started_at: string;
  finished_at?: string | null;
  created_at: string;
}

export interface AutomationDashboardPayload {
  settings: {
    timezone: string;
    collect_time: string;
    normalize_time: string;
    score_time: string;
    draft_time: string;
    max_owner_rewrites: number;
    auto_publish_index?: boolean;
    paused: boolean;
    pause_reason: string;
    paused_by: string;
  };
  quota: {
    date_vn: string;
    days_since_launch: number;
    ramp_stage: string;
    ramp_rationale: string;
    pending_review_count: number;
    backpressure_limit: number;
    backpressure_active: boolean;
    qa_flag_rate_7d_pct: number;
    effective_daily_quota: number;
    hard_daily_cap: number;
    today_used: number;
    remaining_today: number;
    stale_articles_count: number;
    reserved_for_updates: number;
  };
  kill_switch: {
    triggered: boolean;
    reasons: string[];
  };
  spend: {
    month_ai_usd: number;
    month_ai_cap_usd: number;
    month_serp_usd: number;
    month_serp_cap_usd: number;
    avg_cost_per_article: number;
  };
  window: "day60" | "day90";
  pending_review: DashboardArticle[];
  qa_flagged: DashboardArticle[];
  needs_update: DashboardArticle[];
  pending_comments: DashboardComment[];
  topic_queue: DashboardTopic[];
  clusters: DashboardCluster[];
  runs: AutomationRunRow[];
}

type SectionTab =
  | "pending_review"
  | "qa_flagged"
  | "needs_update"
  | "pending_comments"
  | "topic_queue"
  | "clusters"
  | "runs";

export default function AdminOverviewClient({
  backendHealthy,
  initialDashboard,
}: {
  backendHealthy: boolean;
  initialDashboard: AutomationDashboardPayload | null;
}) {
  const [dash, setDash] = useState<AutomationDashboardPayload | null>(
    initialDashboard
  );
  const [activeTab, setActiveTab] = useState<SectionTab>("pending_review");
  const [windowMode, setWindowMode] = useState<"day60" | "day90">(
    initialDashboard?.window || "day60"
  );
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  // Kill switch resume / pause state
  const [resumeReason, setResumeReason] = useState("");
  const [togglingPause, setTogglingPause] = useState(false);

  // Review screen state (opens when clicking an article in "Chờ duyệt")
  const [reviewArticleId, setReviewArticleId] = useState<string | null>(null);
  const [previewMode, setPreviewMode] = useState<"desktop" | "mobile">(
    "desktop"
  );
  const [claimChecks, setClaimChecks] = useState<Record<string, boolean>>({});
  const [rewriteNote, setRewriteNote] = useState("");
  const [rejectMode, setRejectMode] = useState<"gone_410" | "keep_noindex">(
    "keep_noindex"
  );
  const [actionBusy, setActionBusy] = useState(false);

  // Run trigger & live log viewer
  const [selectedRunId, setSelectedRunId] = useState<string | null>(
    initialDashboard?.runs?.[0]?.id || null
  );
  const [triggeringRun, setTriggeringRun] = useState(false);

  async function refreshDashboard(win = windowMode) {
    const res = await fetch(
      `/api/admin/automation/dashboard?window=${win}`,
      { cache: "no-store" }
    );
    if (res.ok) {
      const next = (await res.json()) as AutomationDashboardPayload;
      setDash(next);
      if (!selectedRunId && next.runs.length > 0) {
        setSelectedRunId(next.runs[0].id);
      }
    }
  }

  // Poll running automation run every 2s until complete
  const selectedRun =
    dash?.runs.find((r) => r.id === selectedRunId) || dash?.runs[0] || null;

  useEffect(() => {
    if (!selectedRun || selectedRun.status !== "running") return;
    const timer = setInterval(() => {
      void refreshDashboard();
    }, 2000);
    return () => clearInterval(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedRun?.id, selectedRun?.status]);

  const reviewArticle =
    dash?.pending_review.find((a) => a.id === reviewArticleId) ||
    dash?.qa_flagged.find((a) => a.id === reviewArticleId) ||
    null;

  function openReviewScreen(art: DashboardArticle) {
    setReviewArticleId(art.id);
    setPreviewMode("desktop");
    setRewriteNote("");
    const init: Record<string, boolean> = {};
    for (const hc of art.human_claim_checks_json || []) {
      init[hc.claim_id] = Boolean(hc.checked);
    }
    setClaimChecks(init);
    setNotice(null);
    setError(null);
  }

  async function triggerRun(stage: string, dryRun: boolean) {
    setError(null);
    setNotice(null);
    setTriggeringRun(true);
    try {
      const res = await fetch("/api/admin/automation/run", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ stage, dry_run: dryRun, sync: dryRun }),
      });
      const d = (await res.json().catch(() => ({}))) as {
        run?: AutomationRunRow;
        error?: string;
      };
      if (!res.ok || !d.run) {
        setError(d.error || "Không thể khởi chạy pipeline");
        return;
      }
      setSelectedRunId(d.run.id);
      setActiveTab("runs");
      await refreshDashboard();
      setNotice(
        dryRun
          ? "✓ Đã hoàn tất Dry-Run toàn quy trình (không xuất bản bài công khai)."
          : `▶ Đã kích hoạt bước ${stage}.`
      );
    } finally {
      setTriggeringRun(false);
    }
  }

  async function handleResumePipeline() {
    if (!resumeReason.trim()) {
      setError("Vui lòng nhập lý do khôi phục pipeline.");
      return;
    }
    setTogglingPause(true);
    setError(null);
    try {
      const res = await fetch("/api/admin/automation/resume", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ reason: resumeReason.trim() }),
      });
      const d = (await res.json().catch(() => ({}))) as { error?: string };
      if (!res.ok) {
        setError(d.error || "Không thể khôi phục pipeline");
        return;
      }
      setResumeReason("");
      await refreshDashboard();
      setNotice("✓ Đã khôi phục pipeline tự động và ghi nhật ký lý do.");
    } finally {
      setTogglingPause(false);
    }
  }

  async function handlePausePipeline() {
    setTogglingPause(true);
    setError(null);
    try {
      const res = await fetch("/api/admin/automation/pause", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ reason: "Tạm dừng thủ công từ Dashboard" }),
      });
      if (res.ok) {
        await refreshDashboard();
        setNotice("Đã tạm dừng pipeline tự động.");
      }
    } finally {
      setTogglingPause(false);
    }
  }

  async function handleApproveAndIndex(art: DashboardArticle) {
    setActionBusy(true);
    setError(null);
    setNotice(null);
    try {
      const top3 = (art.top_claims || []).slice(0, 3);
      const claimChecksPayload = top3.map((c) => ({
        claim_id: c.id,
        claim: c.claim,
        source_url: c.source_url,
        quote: c.quote,
        checked: Boolean(claimChecks[c.id]),
      }));
      const res = await fetch(`/api/admin/articles/${art.id}/approve`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          claim_checks: claimChecksPayload,
          reviewer_minutes: 5,
        }),
      });
      const d = (await res.json().catch(() => ({}))) as { error?: string };
      if (!res.ok) {
        setError(d.error || "Không thể duyệt bài");
        return;
      }
      setReviewArticleId(null);
      await refreshDashboard();
      setNotice(`✓ Đã duyệt & chuyển bài «${art.title}» sang Google INDEX!`);
    } finally {
      setActionBusy(false);
    }
  }

  async function handleRequestRewrite(art: DashboardArticle) {
    if (!rewriteNote.trim()) {
      setError("Vui lòng nhập ghi chú yêu cầu viết lại.");
      return;
    }
    setActionBusy(true);
    setError(null);
    try {
      const res = await fetch(`/api/admin/articles/${art.id}/request-rewrite`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ note: rewriteNote.trim() }),
      });
      const d = (await res.json().catch(() => ({}))) as { error?: string };
      if (!res.ok) {
        setError(d.error || "Không thể gửi yêu cầu viết lại");
        return;
      }
      setRewriteNote("");
      await refreshDashboard();
      setNotice("✓ Đã gửi yêu cầu AI viết lại theo ghi chú của bạn.");
    } finally {
      setActionBusy(false);
    }
  }

  async function handleRejectArticle(art: DashboardArticle) {
    setActionBusy(true);
    setError(null);
    try {
      const res = await fetch(`/api/admin/articles/${art.id}/reject`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          mode: rejectMode,
          reason: "Từ chối từ màn hình duyệt bài hằng ngày",
        }),
      });
      const d = (await res.json().catch(() => ({}))) as { error?: string };
      if (!res.ok) {
        setError(d.error || "Không thể từ chối bài");
        return;
      }
      setReviewArticleId(null);
      await refreshDashboard();
      setNotice(
        rejectMode === "gone_410"
          ? "Đã gỡ bài và trả HTTP 410 Gone."
          : "Đã đánh dấu từ chối và giữ bài ở chế độ noindex."
      );
    } finally {
      setActionBusy(false);
    }
  }

  async function handleTopicTriage(
    topicId: string,
    action: "pin" | "unpin" | "skip" | "unskip" | "block" | "unblock"
  ) {
    const res = await fetch(`/api/admin/topics/${topicId}/triage`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ action }),
    });
    if (res.ok) {
      await refreshDashboard();
    }
  }

  async function handleModerateComment(
    commentId: string,
    status: "approved" | "rejected"
  ) {
    const res = await fetch(`/api/admin/comments/${commentId}`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ status }),
    });
    if (res.ok) {
      await refreshDashboard();
      setNotice(
        status === "approved"
          ? "Đã duyệt hiển thị bình luận."
          : "Đã từ chối bình luận."
      );
    }
  }

  const tabs: Array<{
    key: SectionTab;
    label: string;
    count: number;
    alert?: boolean;
  }> = [
    {
      key: "pending_review",
      label: "Chờ duyệt (noindex)",
      count: dash?.pending_review.length || 0,
      alert: Boolean(dash?.quota.backpressure_active),
    },
    {
      key: "qa_flagged",
      label: "Bị QA gắn cờ",
      count: dash?.qa_flagged.length || 0,
      alert: (dash?.qa_flagged.length || 0) > 0,
    },
    {
      key: "needs_update",
      label: "Cần cập nhật",
      count: dash?.needs_update.length || 0,
    },
    {
      key: "pending_comments",
      label: "Bình luận chờ duyệt",
      count: dash?.pending_comments.length || 0,
    },
    {
      key: "topic_queue",
      label: "Hàng chờ chủ đề",
      count: dash?.topic_queue.length || 0,
    },
    {
      key: "clusters",
      label: "Theo cụm",
      count: dash?.clusters.length || 0,
    },
    {
      key: "runs",
      label: "Nhật ký chạy",
      count: dash?.runs.length || 0,
    },
  ];

  const top3ReviewClaims = (reviewArticle?.top_claims || []).slice(0, 3);
  const allReviewClaimsChecked =
    top3ReviewClaims.length > 0 &&
    top3ReviewClaims.every((c) => Boolean(claimChecks[c.id]));
  const canApproveInModal =
    Boolean(reviewArticle) &&
    (reviewArticle?.unresolved_blocking_flags || 0) === 0 &&
    allReviewClaimsChecked;

  return (
    <>
      <header className="bg-light-surface-card border-b border-light-admin-border px-gutter-lg h-16 flex items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <h1 className="font-headline text-xl font-semibold">
            Bảng điều khiển vận hành hằng ngày
          </h1>
          <span className="hidden md:inline font-code text-xs text-light-admin-on-surface-variant">
            {dash?.settings.timezone || "Asia/Ho_Chi_Minh"} ·{" "}
            {dash?.settings.collect_time || "01:00"} →{" "}
            {dash?.settings.normalize_time || "02:00"} →{" "}
            {dash?.settings.score_time || "03:00"} →{" "}
            {dash?.settings.draft_time || "04:00"}
          </span>
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            disabled={triggeringRun}
            onClick={() => triggerRun("full_dry_run", true)}
            className="px-3 py-1.5 rounded bg-primary text-on-primary text-xs font-semibold hover:opacity-90 disabled:opacity-40"
          >
            {triggeringRun ? "Đang chạy Dry-Run..." : "▶ Chạy Dry-Run"}
          </button>
          <Link
            href="/admin/settings"
            className="px-3 py-1.5 rounded border border-light-admin-border text-xs font-medium hover:border-primary"
          >
            Cấu hình ⚙
          </Link>
          <span
            className={`px-2.5 py-1 rounded-full text-xs font-medium border ${
              backendHealthy
                ? "bg-success-container text-on-success-container border-success"
                : "bg-danger-container text-on-danger-container border-danger"
            }`}
          >
            {backendHealthy ? "API OK" : "API Lỗi"}
          </span>
        </div>
      </header>

      <main className="flex-1 p-gutter-lg flex flex-col gap-5">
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

        {/* Kill Switch Red Banner + Manual Resume with Logged Reason */}
        {dash?.settings.paused && (
          <section className="rounded-lg border-2 border-danger bg-danger-container/40 p-4 flex flex-col gap-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="text-sm font-bold text-on-danger-container">
                ⛔ PIPELINE ĐANG TẠM DỪNG (KILL SWITCH)
              </div>
              <span className="font-code text-xs text-on-danger-container">
                Nguồn: {dash.settings.paused_by || "kill_switch"}
              </span>
            </div>
            <p className="text-xs text-on-danger-container">
              <strong>Lý do:</strong> {dash.settings.pause_reason}
            </p>
            <div className="flex flex-wrap items-center gap-2">
              <input
                type="text"
                value={resumeReason}
                onChange={(e) => setResumeReason(e.target.value)}
                placeholder="Nhập lý do khôi phục (bắt buộc lưu nhật ký kiểm toán)..."
                className="flex-1 min-w-[260px] rounded border border-danger/50 bg-light-surface-card px-3 py-1.5 text-xs"
              />
              <button
                type="button"
                disabled={togglingPause}
                onClick={handleResumePipeline}
                className="px-3.5 py-1.5 rounded bg-danger text-white text-xs font-semibold hover:opacity-90 disabled:opacity-40"
              >
                Khôi phục Pipeline thủ công
              </button>
            </div>
          </section>
        )}

        {/* Top Status KPI Strip */}
        {dash && (
          <section className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-3">
            <div className="bg-light-surface-card border border-light-admin-border rounded-lg p-4 flex flex-col justify-between gap-2">
              <div className="flex items-center justify-between">
                <span className="text-xs text-light-admin-on-surface-variant">
                  Trạng thái Pipeline
                </span>
                {!dash.settings.paused && (
                  <button
                    type="button"
                    disabled={togglingPause}
                    onClick={handlePausePipeline}
                    className="text-[11px] text-danger hover:underline"
                  >
                    Tạm dừng
                  </button>
                )}
              </div>
              <div className="flex items-center gap-2">
                <span
                  className={`inline-block w-2.5 h-2.5 rounded-full ${
                    dash.settings.paused
                      ? "bg-danger"
                      : "bg-success animate-pulse"
                  }`}
                />
                <span className="font-headline text-lg font-bold">
                  {dash.settings.paused ? "Đã tạm dừng" : "Đang chạy tự động"}
                </span>
              </div>
              <span className="text-[11px] text-light-admin-on-surface-variant flex flex-wrap items-center gap-1.5">
                <span>
                  Ngày thứ {dash.quota.days_since_launch} · QA flag 7d:{" "}
                  <strong className="font-code">
                    {dash.quota.qa_flag_rate_7d_pct.toFixed(1)}%
                  </strong>
                </span>
                <span
                  className={`px-1.5 py-0.5 rounded font-code text-[10px] font-semibold ${
                    dash.settings.auto_publish_index
                      ? "bg-success-container text-on-success-container"
                      : "bg-amber-container text-on-amber-container"
                  }`}
                >
                  {dash.settings.auto_publish_index ? "AUTO-INDEX" : "NOINDEX CHỜ DUYỆT"}
                </span>
              </span>
            </div>

            <div className="bg-light-surface-card border border-light-admin-border rounded-lg p-4 flex flex-col justify-between gap-2">
              <span className="text-xs text-light-admin-on-surface-variant">
                Hạn mức hôm nay ({dash.quota.date_vn})
              </span>
              <div className="font-code text-2xl font-bold tabular-nums">
                {dash.quota.today_used}{" "}
                <span className="text-sm font-normal text-light-admin-on-surface-variant">
                  / {dash.quota.effective_daily_quota} bài (trần{" "}
                  {dash.quota.hard_daily_cap})
                </span>
              </div>
              <span className="text-[11px] text-light-admin-on-surface-variant">
                {dash.quota.ramp_rationale}
              </span>
            </div>

            <div
              className={`rounded-lg p-4 border flex flex-col justify-between gap-2 ${
                dash.quota.backpressure_active
                  ? "border-danger bg-danger-container/25"
                  : dash.quota.pending_review_count >= 3
                    ? "border-amber-500/70 bg-amber-container/25"
                    : "border-light-admin-border bg-light-surface-card"
              }`}
            >
              <span className="text-xs text-light-admin-on-surface-variant">
                Chờ duyệt (noindex) / Ngưỡng backpressure
              </span>
              <div className="font-code text-2xl font-bold tabular-nums">
                {dash.quota.pending_review_count}{" "}
                <span className="text-sm font-normal text-light-admin-on-surface-variant">
                  / {dash.quota.backpressure_limit}
                </span>
              </div>
              <span className="text-[11px] text-light-admin-on-surface-variant">
                {dash.quota.backpressure_active
                  ? "⛔ Backpressure đang chặn viết mới cho đến khi duyệt bớt"
                  : `Còn chỗ cho ${Math.max(0, dash.quota.backpressure_limit - dash.quota.pending_review_count)} bài · ${dash.quota.reserved_for_updates} slot ưu tiên cập nhật`}
              </span>
            </div>

            <div className="bg-light-surface-card border border-light-admin-border rounded-lg p-4 flex flex-col justify-between gap-2">
              <span className="text-xs text-light-admin-on-surface-variant">
                Chi phí tháng này (MTD) vs Trần
              </span>
              <div className="flex flex-col gap-0.5 font-code text-xs tabular-nums">
                <div className="flex justify-between">
                  <span>AI API:</span>
                  <strong>
                    ${dash.spend.month_ai_usd.toFixed(2)} / $
                    {dash.spend.month_ai_cap_usd.toFixed(0)}
                  </strong>
                </div>
                <div className="flex justify-between">
                  <span>DataForSEO:</span>
                  <strong>
                    ${dash.spend.month_serp_usd.toFixed(2)} / $
                    {dash.spend.month_serp_cap_usd.toFixed(0)}
                  </strong>
                </div>
              </div>
              <span className="text-[11px] text-light-admin-on-surface-variant">
                TB chi phí/bài:{" "}
                <code className="font-code">
                  ${dash.spend.avg_cost_per_article.toFixed(4)}
                </code>
              </span>
            </div>
          </section>
        )}

        {/* Section Tabs */}
        <nav className="flex flex-wrap gap-2 border-b border-light-admin-border pb-3">
          {tabs.map((t) => {
            const active = activeTab === t.key;
            return (
              <button
                key={t.key}
                type="button"
                onClick={() => setActiveTab(t.key)}
                className={`px-3 py-1.5 rounded-lg border text-xs font-medium flex items-center gap-1.5 transition-colors ${
                  active
                    ? "bg-primary text-on-primary border-primary"
                    : t.alert
                      ? "border-danger/60 bg-danger-container/25 text-on-danger-container hover:border-danger"
                      : "border-light-admin-border bg-light-surface-card hover:border-primary"
                }`}
              >
                <span>{t.label}</span>
                <span
                  className={`px-1.5 py-0.5 rounded-full font-code text-[10px] ${
                    active
                      ? "bg-white/20 text-white"
                      : "bg-light-admin-surface text-light-admin-on-surface"
                  }`}
                >
                  {t.count}
                </span>
              </button>
            );
          })}
        </nav>

        {/* SECTION 1: CHỜ DUYỆT (noindex) */}
        {activeTab === "pending_review" && (
          <section className="bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
            <div className="px-4 py-3 border-b border-light-admin-border bg-light-admin-surface flex items-center justify-between text-xs">
              <span className="font-semibold">
                Bài viết đang ở chế độ noindex chờ duyệt ({dash?.pending_review.length || 0})
              </span>
              <span className="text-light-admin-on-surface-variant">
                Bấm «Mở màn hình duyệt» để xem bản hiển thị, báo cáo QA và tick 3 luận điểm nguồn
              </span>
            </div>
            {(dash?.pending_review.length || 0) === 0 ? (
              <p className="p-6 text-xs text-center text-light-admin-on-surface-variant">
                Không có bài nào đang chờ duyệt.
              </p>
            ) : (
              <div className="divide-y divide-light-admin-border">
                {dash?.pending_review.map((art) => (
                  <div
                    key={art.id}
                    className="p-4 flex flex-wrap items-center justify-between gap-3 hover:bg-light-admin-surface/60"
                  >
                    <div className="flex flex-col gap-1 max-w-2xl">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="px-2 py-0.5 rounded bg-amber-container text-on-amber-container font-code text-[10px] font-bold">
                          NOINDEX
                        </span>
                        <span className="px-2 py-0.5 rounded border border-light-admin-border text-[10px]">
                          {art.cluster_name}
                        </span>
                        {art.unresolved_blocking_flags > 0 ? (
                          <span className="px-2 py-0.5 rounded bg-danger-container text-on-danger-container font-code text-[10px] font-semibold">
                            ✖ {art.unresolved_blocking_flags} cờ QA chặn index
                          </span>
                        ) : (
                          <span className="px-2 py-0.5 rounded bg-success-container text-on-success-container font-code text-[10px] font-semibold">
                            ✓ 0 cờ QA · Sẵn sàng duyệt
                          </span>
                        )}
                      </div>
                      <h3 className="font-headline text-sm font-semibold">
                        {art.title}
                      </h3>
                      <div className="text-[11px] text-light-admin-on-surface-variant flex flex-wrap gap-2">
                        <span>
                          QA: <code className="font-code">{art.qa_model || "chưa chạy"}</code> ({art.latest_qa_score}/100)
                        </span>
                        <span>·</span>
                        <span>
                          Quote khớp: {art.claim_map_json.filter((c) => c.verified).length}/{art.claim_map_json.length}
                        </span>
                        <span>·</span>
                        <span>
                          Viết lại: {art.owner_rewrite_count}/{dash.settings.max_owner_rewrites}
                        </span>
                      </div>
                    </div>
                    <div className="flex items-center gap-2">
                      <a
                        href={`/${art.cluster_slug}/${art.slug}`}
                        target="_blank"
                        rel="noreferrer"
                        className="px-2.5 py-1.5 rounded border border-light-admin-border text-xs hover:border-primary"
                      >
                        Xem live ↗
                      </a>
                      <button
                        type="button"
                        onClick={() => openReviewScreen(art)}
                        className="px-3 py-1.5 rounded bg-primary text-on-primary text-xs font-semibold hover:opacity-90"
                      >
                        Mở màn hình duyệt →
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>
        )}

        {/* SECTION 2: BỊ QA GẮN CỜ */}
        {activeTab === "qa_flagged" && (
          <section className="bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
            <div className="px-4 py-3 border-b border-light-admin-border bg-light-admin-surface text-xs font-semibold">
              Bài bị QA giữ lại do cờ trích dẫn hoặc bỏ sót khuyến nghị nguồn ({dash?.qa_flagged.length || 0})
            </div>
            {(dash?.qa_flagged.length || 0) === 0 ? (
              <p className="p-6 text-xs text-center text-light-admin-on-surface-variant">
                Không có bài nào bị gắn cờ QA.
              </p>
            ) : (
              <div className="divide-y divide-light-admin-border">
                {dash?.qa_flagged.map((art) => {
                  const flags = (art.qa_flags_json || []).filter((f) => !f.resolved);
                  return (
                    <div key={art.id} className="p-4 flex flex-col gap-3">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div>
                          <h3 className="font-headline text-sm font-semibold">
                            {art.title}
                          </h3>
                          <span className="text-[11px] text-light-admin-on-surface-variant">
                            {art.cluster_name} · QA chéo hãng:{" "}
                            <code className="font-code">{art.qa_model || "—"}</code> ·{" "}
                            {flags.length} cờ chưa xử lý
                          </span>
                        </div>
                        <div className="flex gap-2">
                          <button
                            type="button"
                            onClick={() => openReviewScreen(art)}
                            className="px-2.5 py-1.5 rounded border border-light-admin-border text-xs hover:border-primary"
                          >
                            Xem chi tiết
                          </button>
                          <Link
                            href={`/admin/articles?article=${art.id}`}
                            className="px-3 py-1.5 rounded bg-primary text-on-primary text-xs font-semibold"
                          >
                            Sửa &amp; chạy lại QA →
                          </Link>
                        </div>
                      </div>
                      <ul className="flex flex-col gap-2">
                        {flags.map((f) => (
                          <li
                            key={f.id}
                            className="rounded border border-danger/40 bg-danger-container/20 p-2.5 text-xs flex flex-col gap-1"
                          >
                            <div className="font-semibold text-danger">
                              [{f.type}
                              {f.term ? ` · ${f.term}` : ""}] {f.message}
                            </div>
                            {f.quote && (
                              <blockquote className="border-l-2 border-danger pl-2 italic text-[11px] text-light-admin-on-surface-variant">
                                &ldquo;{f.quote}&rdquo;
                              </blockquote>
                            )}
                            {f.source_url && (
                              <a
                                href={f.source_url}
                                target="_blank"
                                rel="noreferrer"
                                className="font-code text-[10px] text-primary hover:underline break-all"
                              >
                                {f.source_url} ↗
                              </a>
                            )}
                          </li>
                        ))}
                      </ul>
                    </div>
                  );
                })}
              </div>
            )}
          </section>
        )}

        {/* SECTION 3: CẦN CẬP NHẬT */}
        {activeTab === "needs_update" && (
          <section className="bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
            <div className="px-4 py-3 border-b border-light-admin-border bg-light-admin-surface flex items-center justify-between text-xs">
              <span className="font-semibold">
                Bài cần cập nhật (nguồn thay đổi nội dung hoặc có báo lỗi) ({dash?.needs_update.length || 0})
              </span>
              <button
                type="button"
                disabled={triggeringRun}
                onClick={() => triggerRun("refresh", false)}
                className="px-2.5 py-1 rounded border border-primary text-primary font-medium hover:bg-primary-container"
              >
                Kiểm tra thay đổi nguồn ngay
              </button>
            </div>
            {(dash?.needs_update.length || 0) === 0 ? (
              <p className="p-6 text-xs text-center text-light-admin-on-surface-variant">
                Tất cả nguồn tham khảo ổn định, chưa có bài cần cập nhật.
              </p>
            ) : (
              <div className="divide-y divide-light-admin-border">
                {dash?.needs_update.map((art) => (
                  <div
                    key={art.id}
                    className="p-4 flex flex-wrap items-center justify-between gap-3 text-xs"
                  >
                    <div className="flex flex-col gap-1">
                      <span className="font-semibold text-sm">{art.title}</span>
                      <span className="text-light-admin-on-surface-variant">
                        {art.refresh_reason ||
                          `${art.open_error_reports} báo lỗi từ độc giả chưa xử lý`}
                      </span>
                    </div>
                    <Link
                      href={`/admin/articles?article=${art.id}`}
                      className="px-3 py-1.5 rounded bg-primary text-on-primary font-semibold"
                    >
                      Mở cập nhật bài →
                    </Link>
                  </div>
                ))}
              </div>
            )}
          </section>
        )}

        {/* SECTION 4: BÌNH LUẬN CHỜ DUYỆT */}
        {activeTab === "pending_comments" && (
          <section className="bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
            <div className="px-4 py-3 border-b border-light-admin-border bg-light-admin-surface flex items-center justify-between text-xs">
              <span className="font-semibold">
                Bình luận chờ duyệt ({dash?.pending_comments.length || 0})
              </span>
              <Link href="/admin/comments" className="text-primary hover:underline">
                Mở trang duyệt bình luận đầy đủ →
              </Link>
            </div>
            {(dash?.pending_comments.length || 0) === 0 ? (
              <p className="p-6 text-xs text-center text-light-admin-on-surface-variant">
                Không có bình luận chờ duyệt.
              </p>
            ) : (
              <div className="divide-y divide-light-admin-border">
                {dash?.pending_comments.map((cm) => (
                  <div
                    key={cm.id}
                    className="p-4 flex flex-wrap items-start justify-between gap-3 text-xs"
                  >
                    <div className="flex flex-col gap-1 max-w-2xl">
                      <div className="flex items-center gap-2">
                        <span
                          className={`px-2 py-0.5 rounded-full font-semibold text-[10px] ${
                            cm.comment_type === "error_report"
                              ? "bg-danger-container text-on-danger-container"
                              : "bg-primary-container text-on-primary-container"
                          }`}
                        >
                          {cm.comment_type === "error_report"
                            ? "Báo nội dung sai (tự về noindex)"
                            : "Hỏi thêm"}
                        </span>
                        <span className="font-semibold">{cm.author_name}</span>
                        <span className="text-light-admin-on-surface-variant">
                          trên «{cm.article_title}»
                        </span>
                      </div>
                      <p className="text-light-admin-on-surface">{cm.body}</p>
                    </div>
                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        onClick={() => handleModerateComment(cm.id, "approved")}
                        className="px-2.5 py-1 rounded bg-success text-on-success font-semibold"
                      >
                        Duyệt
                      </button>
                      <button
                        type="button"
                        onClick={() => handleModerateComment(cm.id, "rejected")}
                        className="px-2.5 py-1 rounded border border-danger text-danger font-medium"
                      >
                        Từ chối
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>
        )}

        {/* SECTION 5: HÀNG CHỜ CHỦ ĐỀ */}
        {activeTab === "topic_queue" && (
          <section className="bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
            <div className="px-4 py-3 border-b border-light-admin-border bg-light-admin-surface flex items-center justify-between text-xs">
              <span className="font-semibold">
                Hàng chờ chủ đề đã chấm điểm ({dash?.topic_queue.length || 0}) — ≥75 tự viết · 60–74 dự phòng · &lt;60 loại
              </span>
              <Link href="/admin/topics" className="text-primary hover:underline">
                Mở trang quản lý chủ đề →
              </Link>
            </div>
            {(dash?.topic_queue.length || 0) === 0 ? (
              <p className="p-6 text-xs text-center text-light-admin-on-surface-variant">
                Chưa có chủ đề trong hàng chờ. Chạy bước «Thu thập» hoặc thêm câu hỏi thủ công tại /admin/sources.
              </p>
            ) : (
              <div className="divide-y divide-light-admin-border">
                {dash?.topic_queue.map((t) => (
                  <div key={t.id} className="p-4 flex flex-col gap-2 text-xs">
                    <div className="flex flex-wrap items-start justify-between gap-3">
                      <div className="flex flex-col gap-1 max-w-2xl">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span
                            className={`px-2 py-0.5 rounded font-code font-bold text-[11px] ${
                              t.total_score >= 75
                                ? "bg-success-container text-on-success-container"
                                : t.total_score >= 60
                                  ? "bg-amber-container text-on-amber-container"
                                  : "bg-danger-container text-on-danger-container"
                            }`}
                          >
                            {t.total_score}/100
                          </span>
                          <span className="px-1.5 py-0.5 rounded border border-light-admin-border text-[10px]">
                            {t.cluster_name}
                          </span>
                          {t.pinned && (
                            <span className="px-1.5 py-0.5 rounded bg-primary text-on-primary text-[10px] font-semibold">
                              📌 Đã ghim
                            </span>
                          )}
                          {t.skipped && (
                            <span className="px-1.5 py-0.5 rounded bg-light-admin-surface text-light-admin-on-surface-variant text-[10px]">
                              Đã bỏ qua
                            </span>
                          )}
                          {t.blocked && (
                            <span className="px-1.5 py-0.5 rounded bg-danger-container text-on-danger-container text-[10px] font-semibold">
                              Đã chặn
                            </span>
                          )}
                          {t.update_target_article_id && (
                            <span className="px-1.5 py-0.5 rounded bg-primary-container text-on-primary-container text-[10px]">
                              ↻ Cập nhật bài cũ ({Math.round(t.similarity_score * 100)}%)
                            </span>
                          )}
                        </div>
                        <div className="font-semibold text-sm">
                          {t.canonical_query_vi}
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5 shrink-0">
                        <button
                          type="button"
                          onClick={() =>
                            handleTopicTriage(t.id, t.pinned ? "unpin" : "pin")
                          }
                          className={`px-2 py-1 rounded border text-[11px] ${
                            t.pinned
                              ? "border-primary bg-primary text-on-primary"
                              : "border-light-admin-border hover:border-primary"
                          }`}
                        >
                          {t.pinned ? "Bỏ ghim" : "📌 Ghim"}
                        </button>
                        <button
                          type="button"
                          onClick={() =>
                            handleTopicTriage(
                              t.id,
                              t.skipped ? "unskip" : "skip"
                            )
                          }
                          className="px-2 py-1 rounded border border-light-admin-border hover:border-primary text-[11px]"
                        >
                          {t.skipped ? "Khôi phục" : "Bỏ qua"}
                        </button>
                        <button
                          type="button"
                          onClick={() =>
                            handleTopicTriage(
                              t.id,
                              t.blocked ? "unblock" : "block"
                            )
                          }
                          className="px-2 py-1 rounded border border-danger text-danger text-[11px]"
                        >
                          {t.blocked ? "Bỏ chặn" : "Chặn"}
                        </button>
                      </div>
                    </div>

                    {/* Score breakdown + provenance tags */}
                    {t.breakdown_json && t.breakdown_json.length > 0 && (
                      <div className="flex flex-wrap gap-2 pt-1">
                        {t.breakdown_json.map((f) => (
                          <div
                            key={f.key}
                            title={f.evidence}
                            className="px-2 py-1 rounded bg-light-admin-surface border border-light-admin-border text-[10px] flex items-center gap-1.5"
                          >
                            <span>{f.label}:</span>
                            <strong className="font-code">
                              {f.score}/{f.max_score}
                            </strong>
                            {(f.provenance || []).slice(0, 1).map((p) => (
                              <span
                                key={p}
                                className={
                                  p.includes("Đo lường")
                                    ? "text-primary font-code"
                                    : "text-on-amber-container font-code"
                                }
                              >
                                {p}
                              </span>
                            ))}
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </section>
        )}

        {/* SECTION 6: THEO CỤM (GSC + SCALE/WATCH/KILL) */}
        {activeTab === "clusters" && (
          <section className="bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
            <div className="px-4 py-3 border-b border-light-admin-border bg-light-admin-surface flex flex-wrap items-center justify-between gap-2 text-xs">
              <span className="font-semibold">
                Hiệu quả theo cụm (GSC &amp; Quyết định SCALE / WATCH / KILL)
              </span>
              <div className="inline-flex rounded border border-light-admin-border bg-light-surface-card p-0.5">
                <button
                  type="button"
                  onClick={() => {
                    setWindowMode("day60");
                    void refreshDashboard("day60");
                  }}
                  className={`px-2.5 py-1 rounded text-xs font-medium ${
                    windowMode === "day60"
                      ? "bg-primary text-on-primary"
                      : "text-light-admin-on-surface-variant"
                  }`}
                >
                  Ngày 60 (SCALE / WATCH)
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setWindowMode("day90");
                    void refreshDashboard("day90");
                  }}
                  className={`px-2.5 py-1 rounded text-xs font-medium ${
                    windowMode === "day90"
                      ? "bg-primary text-on-primary"
                      : "text-light-admin-on-surface-variant"
                  }`}
                >
                  Ngày 90 (SCALE / WATCH / KILL)
                </button>
              </div>
            </div>
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead className="bg-light-admin-surface border-b border-light-admin-border text-light-admin-on-surface-variant">
                  <tr>
                    <th className="px-4 py-2.5">Cụm chủ đề</th>
                    <th className="px-3 py-2.5 text-center">Đã đăng / Index</th>
                    <th className="px-3 py-2.5 text-right">Impressions (GSC)</th>
                    <th className="px-3 py-2.5 text-right">Clicks</th>
                    <th className="px-3 py-2.5 text-right">CTR</th>
                    <th className="px-4 py-2.5">Trạng thái</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-light-admin-border">
                  {(dash?.clusters || []).map((c) => (
                    <tr key={c.cluster_id}>
                      <td className="px-4 py-3">
                        <div className="font-semibold">{c.cluster_name}</div>
                        <div className="font-code text-[11px] text-light-admin-on-surface-variant">
                          /{c.cluster_slug}/
                        </div>
                      </td>
                      <td className="px-3 py-3 text-center font-code tabular-nums">
                        {c.published_count} bài ({c.indexed_count} index ·{" "}
                        {c.noindex_count} noindex)
                      </td>
                      <td className="px-3 py-3 text-right font-code tabular-nums">
                        {c.impressions.toLocaleString("vi-VN")}
                      </td>
                      <td className="px-3 py-3 text-right font-code tabular-nums">
                        {c.clicks.toLocaleString("vi-VN")}
                      </td>
                      <td className="px-3 py-3 text-right font-code tabular-nums">
                        {c.ctr_pct.toFixed(2)}%
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex flex-col gap-0.5">
                          <span
                            className={`w-fit px-2 py-0.5 rounded-full font-code text-[10px] font-bold ${
                              c.decision === "SCALE"
                                ? "bg-success-container text-on-success-container"
                                : c.decision === "KILL"
                                  ? "bg-danger-container text-on-danger-container"
                                  : "bg-amber-container text-on-amber-container"
                            }`}
                          >
                            {c.decision}
                          </span>
                          <span className="text-[11px] text-light-admin-on-surface-variant">
                            {c.decision_rationale}
                          </span>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
        )}

        {/* SECTION 7: NHẬT KÝ CHẠY */}
        {activeTab === "runs" && (
          <section className="grid grid-cols-12 gap-4 items-start">
            <div className="col-span-12 lg:col-span-5 bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
              <div className="px-4 py-3 border-b border-light-admin-border bg-light-admin-surface flex flex-wrap items-center justify-between gap-2 text-xs">
                <span className="font-semibold">
                  Nhật ký chạy tự động ({dash?.runs.length || 0})
                </span>
                <div className="flex flex-wrap gap-1.5">
                  <button
                    type="button"
                    disabled={triggeringRun}
                    onClick={() => triggerRun("full_dry_run", true)}
                    className="px-2 py-1 rounded bg-primary text-on-primary text-[11px] font-semibold"
                  >
                    Dry-Run
                  </button>
                  <button
                    type="button"
                    disabled={triggeringRun}
                    onClick={() => triggerRun("collect", false)}
                    className="px-2 py-1 rounded border border-light-admin-border text-[11px] hover:border-primary"
                  >
                    01:00 Collect
                  </button>
                  <button
                    type="button"
                    disabled={triggeringRun}
                    onClick={() => triggerRun("score", false)}
                    className="px-2 py-1 rounded border border-light-admin-border text-[11px] hover:border-primary"
                  >
                    03:00 Score
                  </button>
                  <button
                    type="button"
                    disabled={triggeringRun}
                    onClick={() => triggerRun("draft", false)}
                    className="px-2 py-1 rounded border border-primary/50 bg-primary-container/30 text-[11px] font-medium hover:border-primary"
                  >
                    04:00 Draft
                  </button>
                  <button
                    type="button"
                    disabled={triggeringRun}
                    onClick={() => triggerRun("refresh", false)}
                    className="px-2 py-1 rounded border border-light-admin-border text-[11px] hover:border-primary"
                  >
                    Refresh
                  </button>
                </div>
              </div>
              {(dash?.runs.length || 0) === 0 ? (
                <p className="p-6 text-xs text-center text-light-admin-on-surface-variant">
                  Chưa có lượt chạy nào. Bấm «Dry-Run» để chạy thử toàn bộ pipeline.
                </p>
              ) : (
                <ul className="divide-y divide-light-admin-border text-xs">
                  {dash?.runs.map((r) => (
                    <li
                      key={r.id}
                      onClick={() => setSelectedRunId(r.id)}
                      className={`p-3 cursor-pointer flex flex-col gap-1 ${
                        selectedRun?.id === r.id
                          ? "bg-primary-container/60"
                          : "hover:bg-light-admin-surface"
                      }`}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-code font-semibold">
                          {r.run_date_vn} · {r.stage}
                          {r.dry_run ? " (DRY-RUN)" : ""}
                        </span>
                        <span
                          className={`px-1.5 py-0.5 rounded font-code text-[10px] font-semibold ${
                            r.status === "completed"
                              ? "bg-success-container text-on-success-container"
                              : r.status === "failed"
                                ? "bg-danger-container text-on-danger-container"
                                : "bg-amber-container text-on-amber-container"
                          }`}
                        >
                          {r.status}
                        </span>
                      </div>
                      <div className="text-[11px] text-light-admin-on-surface-variant flex items-center justify-between">
                        <span>
                          Xử lý: {r.items_processed} · OK: {r.items_succeeded} · Lỗi:{" "}
                          {r.items_failed}
                        </span>
                        <span className="font-code">${r.cost_usd.toFixed(4)}</span>
                      </div>
                    </li>
                  ))}
                </ul>
              )}
            </div>

            <div className="col-span-12 lg:col-span-7 bg-light-surface-card border border-light-admin-border rounded-lg p-4 flex flex-col gap-2">
              <div className="flex items-center justify-between text-xs border-b border-light-admin-border pb-2">
                <span className="font-semibold">
                  Chi tiết nhật ký chạy{" "}
                  {selectedRun
                    ? `(${selectedRun.stage} · ${selectedRun.run_date_vn})`
                    : ""}
                </span>
                {selectedRun && (
                  <span className="font-code text-[11px] text-light-admin-on-surface-variant">
                    Lần thử: {selectedRun.attempts} · Chi phí: $
                    {selectedRun.cost_usd.toFixed(4)}
                  </span>
                )}
              </div>
              {selectedRun?.error_message && (
                <div className="rounded border border-danger bg-danger-container px-3 py-2 text-xs text-on-danger-container">
                  <strong>Lỗi:</strong> {selectedRun.error_message}
                </div>
              )}
              <pre className="max-h-[540px] overflow-auto rounded bg-[#141414] text-[#F3F1EC] p-3 font-code text-[11px] leading-relaxed whitespace-pre-wrap">
                {selectedRun?.log_output ||
                  "Chọn một lượt chạy ở bên trái hoặc bấm «Dry-Run» để xem chi tiết."}
              </pre>
            </div>
          </section>
        )}
      </main>

      {/* INLINE REVIEW SCREEN MODAL (Desktop/Mobile preview + QA report + 3 claims + Approve / Rewrite / Reject) */}
      {reviewArticle && (
        <div className="fixed inset-0 z-50 bg-black/55 flex items-center justify-center p-4 overflow-y-auto">
          <div className="bg-light-surface-card border border-light-admin-border rounded-xl w-full max-w-6xl max-h-[92vh] flex flex-col overflow-hidden shadow-2xl">
            <div className="px-5 py-3 border-b border-light-admin-border bg-light-admin-surface flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <span className="px-2 py-0.5 rounded bg-amber-container text-on-amber-container font-code text-[11px] font-bold">
                  {reviewArticle.index_status.toUpperCase()}
                </span>
                <h2 className="font-headline text-base font-semibold">
                  Màn hình duyệt bài: {reviewArticle.title}
                </h2>
              </div>
              <div className="flex items-center gap-2">
                <div className="inline-flex rounded border border-light-admin-border bg-light-surface-card p-0.5 text-xs">
                  <button
                    type="button"
                    onClick={() => setPreviewMode("desktop")}
                    className={`px-2.5 py-1 rounded font-medium ${
                      previewMode === "desktop"
                        ? "bg-primary text-on-primary"
                        : "text-light-admin-on-surface-variant"
                    }`}
                  >
                    Desktop
                  </button>
                  <button
                    type="button"
                    onClick={() => setPreviewMode("mobile")}
                    className={`px-2.5 py-1 rounded font-medium ${
                      previewMode === "mobile"
                        ? "bg-primary text-on-primary"
                        : "text-light-admin-on-surface-variant"
                    }`}
                  >
                    Mobile (390px)
                  </button>
                </div>
                <button
                  type="button"
                  onClick={() => setReviewArticleId(null)}
                  className="px-2.5 py-1 rounded border border-light-admin-border text-xs font-medium"
                >
                  Đóng ✕
                </button>
              </div>
            </div>

            <div className="grid grid-cols-12 flex-1 min-h-0 overflow-hidden">
              {/* Left: Rendered Preview (Desktop / Mobile toggle) */}
              <div className="col-span-12 lg:col-span-7 overflow-y-auto p-5 bg-light-admin-surface/40 border-r border-light-admin-border flex justify-center">
                <div
                  className={`bg-white border border-light-admin-border rounded-lg p-6 flex flex-col gap-4 transition-all ${
                    previewMode === "mobile" ? "w-[390px] max-w-full" : "w-full"
                  }`}
                >
                  <div className="text-[11px] uppercase tracking-wider text-primary font-semibold">
                    {reviewArticle.cluster_name}
                  </div>
                  <h1 className="font-serif text-2xl font-semibold text-light-on-surface leading-tight">
                    {reviewArticle.title}
                  </h1>
                  <div className="text-xs text-light-admin-on-surface-variant border-b border-light-admin-border pb-3">
                    Ban biên tập Hỏi Đúng Chỗ · Biên soạn với hỗ trợ AI · Đối chiếu với tài liệu chính thức ·{" "}
                    {reviewArticle.references_json.length} nguồn
                  </div>
                  <div className="border-l-2 border-primary pl-4 py-1 text-sm">
                    <strong className="block text-xs uppercase text-primary mb-1">
                      Trả lời nhanh
                    </strong>
                    {reviewArticle.direct_answer}
                  </div>
                  <SafeMarkdown markdown={reviewArticle.body_markdown} />
                  <div className="border-t border-light-admin-border pt-3 text-xs text-light-admin-on-surface-variant">
                    <strong className="block uppercase text-[11px] mb-1">
                      Phạm vi &amp; Giới hạn
                    </strong>
                    {reviewArticle.scope_limitations}
                  </div>
                </div>
              </div>

              {/* Right: QA Report + 3 Key Claims + Approve / Rewrite / Reject */}
              <div className="col-span-12 lg:col-span-5 overflow-y-auto p-5 flex flex-col gap-4 text-xs">
                {/* QA Report */}
                <div className="rounded-lg border border-light-admin-border bg-light-admin-surface p-3 flex flex-col gap-1.5">
                  <div className="flex items-center justify-between font-semibold">
                    <span>Báo cáo QA chéo hãng</span>
                    <span
                      className={`font-code ${
                        reviewArticle.unresolved_blocking_flags === 0
                          ? "text-success"
                          : "text-danger"
                      }`}
                    >
                      {reviewArticle.latest_qa_score}/100 ·{" "}
                      {reviewArticle.unresolved_blocking_flags} cờ chặn
                    </span>
                  </div>
                  <div className="text-[11px] text-light-admin-on-surface-variant">
                    Draft: <code>{reviewArticle.draft_model || reviewArticle.draft_provider || "—"}</code>{" "}
                    → QA: <code>{reviewArticle.qa_model || reviewArticle.qa_provider || "—"}</code>
                  </div>
                  {reviewArticle.unresolved_blocking_flags > 0 && (
                    <ul className="mt-1 flex flex-col gap-1 text-[11px] text-danger list-disc pl-4">
                      {reviewArticle.qa_flags_json
                        .filter((f) => !f.resolved)
                        .map((f) => (
                          <li key={f.id}>
                            <strong>{f.term || f.type}:</strong> {f.message}
                          </li>
                        ))}
                    </ul>
                  )}
                </div>

                {/* 3 Key Claims */}
                <div className="flex flex-col gap-2">
                  <div className="flex items-center justify-between font-semibold">
                    <span>3 luận điểm chính cần xác nhận từ nguồn</span>
                    <span className="font-code">
                      {top3ReviewClaims.filter((c) => claimChecks[c.id]).length}/
                      {top3ReviewClaims.length || 3}
                    </span>
                  </div>
                  {top3ReviewClaims.map((cl, idx) => (
                    <div
                      key={cl.id}
                      className={`rounded-lg border p-2.5 flex flex-col gap-1.5 ${
                        claimChecks[cl.id]
                          ? "border-success bg-success-container/20"
                          : "border-light-admin-border bg-light-admin-surface/60"
                      }`}
                    >
                      <div className="flex items-start justify-between gap-2">
                        <span className="font-semibold">
                          {idx + 1}. {cl.claim}
                        </span>
                        <span
                          className={`px-1.5 py-0.5 rounded font-code text-[10px] shrink-0 ${
                            cl.verified
                              ? "bg-success-container text-on-success-container"
                              : "bg-danger-container text-on-danger-container"
                          }`}
                        >
                          {cl.verified ? "✓ Khớp tự động" : "✖ Chưa khớp"}
                        </span>
                      </div>
                      {cl.quote && (
                        <blockquote className="border-l-2 border-primary pl-2 italic text-[11px] text-light-admin-on-surface-variant">
                          &ldquo;{cl.quote}&rdquo;
                        </blockquote>
                      )}
                      <a
                        href={cl.source_url}
                        target="_blank"
                        rel="noreferrer"
                        className="font-code text-[10px] text-primary hover:underline break-all"
                      >
                        Mở nguồn đối chiếu ↗ ({cl.source_url})
                      </a>
                      <label className="flex items-center gap-2 pt-1 cursor-pointer font-medium">
                        <input
                          type="checkbox"
                          checked={Boolean(claimChecks[cl.id])}
                          onChange={(e) =>
                            setClaimChecks((prev) => ({
                              ...prev,
                              [cl.id]: e.target.checked,
                            }))
                          }
                          className="rounded border-light-admin-border text-primary"
                        />
                        <span>Đã thấy trích dẫn này trên trang nguồn (quote found in source)</span>
                      </label>
                    </div>
                  ))}
                </div>

                {/* Primary Action 1: Duyệt & index */}
                <button
                  type="button"
                  disabled={!canApproveInModal || actionBusy}
                  onClick={() => handleApproveAndIndex(reviewArticle)}
                  className="w-full py-2.5 rounded bg-success text-on-success font-semibold disabled:opacity-40"
                >
                  {reviewArticle.unresolved_blocking_flags > 0
                    ? `Không thể duyệt (còn ${reviewArticle.unresolved_blocking_flags} cờ QA)`
                    : !allReviewClaimsChecked
                      ? `Tick đủ ${top3ReviewClaims.length || 3} ô xác nhận quote để mở khóa`
                      : "✓ Duyệt & index ngay"}
                </button>

                {/* Primary Action 2: Yêu cầu viết lại (max 2) */}
                <div className="border-t border-light-admin-border pt-3 flex flex-col gap-2">
                  <div className="flex items-center justify-between font-semibold">
                    <span>Yêu cầu viết lại</span>
                    <span className="font-code text-[11px] text-light-admin-on-surface-variant">
                      Đã dùng {reviewArticle.owner_rewrite_count}/
                      {dash?.settings.max_owner_rewrites || 2} lượt
                    </span>
                  </div>
                  <textarea
                    rows={2}
                    value={rewriteNote}
                    onChange={(e) => setRewriteNote(e.target.value)}
                    placeholder="Ghi chú cụ thể cho AI sửa lại (VD: bỏ cơ chế ptr theo RFC 7208, bổ sung cảnh báo WP_ALLOW_REPAIR)..."
                    className="rounded border border-light-admin-border p-2 text-xs"
                  />
                  <button
                    type="button"
                    disabled={
                      actionBusy ||
                      !rewriteNote.trim() ||
                      reviewArticle.owner_rewrite_count >=
                        (dash?.settings.max_owner_rewrites || 2)
                    }
                    onClick={() => handleRequestRewrite(reviewArticle)}
                    className="w-full py-2 rounded border border-primary text-primary font-semibold hover:bg-primary-container disabled:opacity-40"
                  >
                    ↻ Yêu cầu viết lại (AI sửa theo ghi chú)
                  </button>
                </div>

                {/* Primary Action 3: Từ chối (410 Gone or keep noindex) */}
                <div className="border-t border-light-admin-border pt-3 flex flex-col gap-2">
                  <span className="font-semibold text-danger">Từ chối bài viết</span>
                  <div className="flex gap-2">
                    <select
                      value={rejectMode}
                      onChange={(e) =>
                        setRejectMode(
                          e.target.value as "gone_410" | "keep_noindex"
                        )
                      }
                      className="flex-1 rounded border border-light-admin-border bg-light-surface-card px-2 py-1.5 text-xs"
                    >
                      <option value="keep_noindex">Giữ chế độ noindex</option>
                      <option value="gone_410">Gỡ bài &amp; trả HTTP 410 Gone</option>
                    </select>
                    <button
                      type="button"
                      disabled={actionBusy}
                      onClick={() => handleRejectArticle(reviewArticle)}
                      className="px-3 py-1.5 rounded border border-danger text-danger font-semibold hover:bg-danger hover:text-white transition-colors"
                    >
                      ✖ Từ chối
                    </button>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      )}
    </>
  );
}
