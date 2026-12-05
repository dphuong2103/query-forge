"use client";

import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import type { ClusterRecord } from "@/lib/api";
import WorkflowGuideStrip from "@/components/WorkflowGuideStrip";
import InlineCLIRunner, {
  type InlineCLIRunRow,
} from "@/components/InlineCLIRunner";

interface E2EStageRecord {
  stage: string;
  label: string;
  status: string;
  summary?: string;
}

interface E2ERunRow {
  id: string;
  topic_id: string;
  article_id?: string | null;
  provider_id: string;
  status: "queued" | "running" | "completed" | "needs_attention" | "failed" | "canceled";
  current_stage: string;
  stages: E2EStageRecord[];
  log_output: string;
  error_message: string;
}

interface GateResult {
  passed: boolean;
  reason: string;
  measurement: string;
}

interface GatesSummary {
  ymyl_safe: GateResult;
  official_source_available: GateResult;
  no_fake_testing: GateResult;
  non_duplicate_intent: GateResult;
  multi_step_depth: GateResult;
}

interface FactorBreakdown {
  key: string;
  label: string;
  score: number;
  max_score: number;
  provenance: string[];
  evidence: string;
  missing_flag?: string;
}

interface SERPResult {
  rank: number;
  url: string;
  domain: string;
  title: string;
  tags?: string[];
}

export type TopicPipelineStage =
  | "running"
  | "queued"
  | "failed"
  | "ready_to_review"
  | "scheduled"
  | "published"
  | "todo"
  | "archived";

type StageFilterKey =
  | "all"
  | "todo"
  | "active"
  | "failed"
  | "ready_to_review"
  | "published"
  | "archived";

type SortMode = "default" | "workflow" | "score_desc";

export interface TopicRow {
  id: string;
  cluster_id: string;
  cluster_slug: string;
  cluster_name: string;
  cluster_published_count: number;
  original_question: string;
  canonical_query_vi: string;
  search_intent: string;
  status: string;
  reject_reason: string;
  monetization_note: string;
  source_platform: string;
  primary_source_url: string;
  license_tag: string;
  gates_passed?: boolean | null;
  gates_json?: GatesSummary | null;
  total_score?: number | null;
  confidence?: string | null;
  routing_bucket?: string | null;
  breakdown_json?: FactorBreakdown[] | null;
  missing_data?: string[] | null;
  serp_snapshot_json?: SERPResult[] | null;
  official_source_url?: string | null;
  user_example?: string;
  is_running?: boolean;
  is_queued?: boolean;
  e2e_run_id?: string;
  e2e_status?: string;
  e2e_stage?: string;
  article_id?: string;
  article_slug?: string;
  article_status?: string;
  article_title?: string;
  pipeline_stage?: TopicPipelineStage;
}

function formatStageStepLabel(stage?: string): string {
  switch (stage) {
    case "approve":
      return "Duyệt";
    case "research":
      return "Nghiên cứu";
    case "draft":
      return "Viết bài";
    case "qa":
      return "Kiểm tra QA";
    case "diagram":
      return "Tạo sơ đồ";
    default:
      return stage || "";
  }
}

const WORKFLOW_STAGE_ORDER: Record<TopicPipelineStage, number> = {
  running: 0,
  queued: 1,
  failed: 2,
  ready_to_review: 3,
  todo: 4,
  scheduled: 5,
  published: 6,
  archived: 7,
};

export interface TopicsPayload {
  topics: TopicRow[];
  running_count?: number;
  queued_count?: number;
  funnel: {
    collected_count: number;
    analyzed_count: number;
    approved_count: number;
    rejected_count: number;
  };
  daily_budget: {
    ai_spent_usd: number;
    ai_cap_usd: number;
    serp_spent_usd: number;
    serp_cap_usd: number;
    total_spent_usd: number;
    total_cap_usd: number;
  };
}

export default function TopicsClient({
  initialData,
  clusters,
}: {
  initialData: TopicsPayload;
  clusters: ClusterRecord[];
}) {
  const [data, setData] = useState<TopicsPayload>(initialData);
  const [selectedId, setSelectedId] = useState<string | null>(
    initialData.topics[0]?.id || null
  );
  const [search, setSearch] = useState("");
  const [clusterFilter, setClusterFilter] = useState("all");
  const [stageFilter, setStageFilter] = useState<StageFilterKey>("all");
  const [sortMode, setSortMode] = useState<SortMode>("workflow");
  const [editQuery, setEditQuery] = useState("");
  const [editUserExample, setEditUserExample] = useState<string | null>(null);
  const [editClusterId, setEditClusterId] = useState("");
  const [rejectReason, setRejectReason] = useState("");
  const [mergeTargetId, setMergeTargetId] = useState("");
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [researchSourceURLs, setResearchSourceURLs] = useState("");
  const [researchJobId, setResearchJobId] = useState<string | null>(null);
  const [researchRun, setResearchRun] = useState<InlineCLIRunRow | null>(null);
  const [startingResearch, setStartingResearch] = useState(false);
  const [e2eRun, setE2ERun] = useState<E2ERunRow | null>(null);
  const [startingE2E, setStartingE2E] = useState(false);
  const [resumingE2E, setResumingE2E] = useState(false);
  const [rowActionTopicId, setRowActionTopicId] = useState<string | null>(null);
  const [bulkScoring, setBulkScoring] = useState(false);
  const [cliProviders, setCliProviders] = useState<
    Array<{
      id: string;
      display_name: string;
      installed: boolean;
      authenticated: boolean;
      default_model: string;
      available_models?: string[];
    }>
  >([]);
  const [e2eProviderId, setE2EProviderId] = useState("");
  const [e2eModel, setE2EModel] = useState("");

  useEffect(() => {
    let active = true;
    fetch("/api/admin/cli/providers", { cache: "no-store" })
      .then((r) => (r.ok ? r.json() : null))
      .then(
        (
          d: {
            providers?: Array<{
              id: string;
              display_name: string;
              installed: boolean;
              authenticated: boolean;
              default_model: string;
              available_models?: string[];
            }>;
            settings?: { default_cli_provider?: string };
          } | null
        ) => {
          if (!active || !d?.providers) return;
          setCliProviders(d.providers);
          const ready = d.providers.filter(
            (p) => p.installed && p.authenticated
          );
          const defId = d.settings?.default_cli_provider || "";
          const chosen =
            ready.find((p) => p.id === defId) || ready[0] || null;
          if (chosen) {
            setE2EProviderId(chosen.id);
            setE2EModel(chosen.default_model || "");
          }
        }
      )
      .catch(() => {});
    return () => {
      active = false;
    };
  }, []);

  const getEffectiveStage = (t: TopicRow): TopicPipelineStage => {
    const liveRun = e2eRun && e2eRun.topic_id === t.id ? e2eRun : null;
    if (liveRun?.status === "running" || Boolean(t.is_running)) {
      return "running";
    }
    if (liveRun?.status === "queued" || Boolean(t.is_queued)) {
      return "queued";
    }
    if (t.status === "rejected" || t.status === "merged") {
      return "archived";
    }
    if (t.article_status === "published") {
      return "published";
    }
    if (t.article_status === "scheduled") {
      return "scheduled";
    }
    const latestE2EStatus = liveRun?.status || t.e2e_status || "";
    if (
      latestE2EStatus === "failed" ||
      latestE2EStatus === "needs_attention" ||
      latestE2EStatus === "canceled"
    ) {
      return "failed";
    }
    if (
      t.article_status === "draft" ||
      t.article_status === "reviewing" ||
      t.article_status === "approved" ||
      latestE2EStatus === "completed"
    ) {
      return "ready_to_review";
    }
    if (t.pipeline_stage) {
      return t.pipeline_stage;
    }
    return "todo";
  };

  const getEffectiveStepLabel = (t: TopicRow): string => {
    const raw =
      e2eRun && e2eRun.topic_id === t.id
        ? e2eRun.current_stage
        : t.e2e_stage;
    return formatStageStepLabel(raw);
  };

  const stageCounts = useMemo(() => {
    const counts = {
      all: data.topics.length,
      todo: 0,
      running: 0,
      queued: 0,
      active: 0,
      failed: 0,
      ready_to_review: 0,
      scheduled: 0,
      published: 0,
      published_total: 0,
      archived: 0,
    };
    for (const t of data.topics) {
      const st = getEffectiveStage(t);
      if (st === "running") {
        counts.running++;
        counts.active++;
      } else if (st === "queued") {
        counts.queued++;
        counts.active++;
      } else if (st === "failed") {
        counts.failed++;
      } else if (st === "ready_to_review") {
        counts.ready_to_review++;
      } else if (st === "scheduled") {
        counts.scheduled++;
        counts.published_total++;
      } else if (st === "published") {
        counts.published++;
        counts.published_total++;
      } else if (st === "archived") {
        counts.archived++;
      } else {
        counts.todo++;
      }
    }
    return counts;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [data.topics, e2eRun]);

  // Auto-refresh topic list every 4s while any topic is actively running or queued
  useEffect(() => {
    if (stageCounts.active === 0) return;
    const timer = setInterval(() => {
      void refresh();
    }, 4000);
    return () => clearInterval(timer);
  }, [stageCounts.active]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    const list = data.topics.filter((t) => {
      if (clusterFilter !== "all" && t.cluster_id !== clusterFilter) return false;
      const st = getEffectiveStage(t);
      if (stageFilter === "todo" && st !== "todo") return false;
      if (stageFilter === "active" && st !== "running" && st !== "queued") return false;
      if (stageFilter === "failed" && st !== "failed") return false;
      if (stageFilter === "ready_to_review" && st !== "ready_to_review") return false;
      if (
        stageFilter === "published" &&
        st !== "published" &&
        st !== "scheduled"
      ) {
        return false;
      }
      if (stageFilter === "archived" && st !== "archived") return false;

      if (
        q &&
        !`${t.canonical_query_vi} ${t.original_question} ${t.article_title || ""} ${t.cluster_name}`
          .toLowerCase()
          .includes(q)
      ) {
        return false;
      }
      return true;
    });

    if (sortMode === "score_desc") {
      return [...list].sort(
        (a, b) => (b.total_score ?? -1) - (a.total_score ?? -1)
      );
    }
    if (sortMode === "workflow") {
      return [...list].sort((a, b) => {
        const oa = WORKFLOW_STAGE_ORDER[getEffectiveStage(a)];
        const ob = WORKFLOW_STAGE_ORDER[getEffectiveStage(b)];
        if (oa !== ob) return oa - ob;
        return (b.total_score ?? -1) - (a.total_score ?? -1);
      });
    }
    return list;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [data.topics, clusterFilter, stageFilter, search, sortMode, e2eRun]);

  const selected = useMemo(
    () => data.topics.find((t) => t.id === selectedId) || filtered[0] || null,
    [data.topics, selectedId, filtered]
  );

  // Load latest E2E run for the selected topic
  useEffect(() => {
    if (!selected?.id) {
      setE2ERun(null);
      return;
    }
    let active = true;
    fetch(`/api/admin/topics/${selected.id}/e2e-runs`, { cache: "no-store" })
      .then((r) => (r.ok ? r.json() : null))
      .then((d: { e2e_runs?: E2ERunRow[] } | null) => {
        if (active) setE2ERun(d?.e2e_runs?.[0] || null);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [selected?.id]);

  // Poll active E2E run every 2s until finished
  useEffect(() => {
    if (
      !e2eRun ||
      (e2eRun.status !== "running" && e2eRun.status !== "queued")
    ) {
      return;
    }
    const timer = setInterval(async () => {
      const res = await fetch(`/api/admin/e2e-runs/${e2eRun.id}`, {
        cache: "no-store",
      });
      if (!res.ok) return;
      const d = (await res.json()) as { e2e_run?: E2ERunRow };
      if (!d.e2e_run) return;
      setE2ERun(d.e2e_run);
      if (d.e2e_run.status === "completed") {
        setNotice(
          "✓ Vòng lặp E2E hoàn tất! Bài viết đã sẵn sàng tại mục Bài viết & Duyệt."
        );
        void refresh();
      } else if (
        d.e2e_run.status === "failed" ||
        d.e2e_run.status === "needs_attention" ||
        d.e2e_run.status === "canceled"
      ) {
        if (d.e2e_run.error_message) {
          setError(d.e2e_run.error_message);
        }
        void refresh();
      }
    }, 2000);
    return () => clearInterval(timer);
  }, [e2eRun]);

  async function startE2EForTopic(topic: TopicRow) {
    setError(null);
    setNotice(null);
    setStartingE2E(true);
    setRowActionTopicId(topic.id);
    if (selected?.id !== topic.id) {
      selectTopic(topic);
    }
    try {
      const urls =
        selected?.id === topic.id
          ? researchSourceURLs
              .split(/\r?\n/)
              .map((s) => s.trim())
              .filter(Boolean)
          : [];
      const res = await fetch(`/api/admin/topics/${topic.id}/run-e2e`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          source_urls: urls,
          provider_id: e2eProviderId || undefined,
          model: e2eModel.trim() || undefined,
        }),
      });
      const d = (await res.json().catch(() => ({}))) as {
        error?: string;
        e2e_run?: E2ERunRow;
      };
      if (!res.ok || !d.e2e_run) {
        setError(d.error || "Không thể khởi chạy vòng lặp E2E");
        return;
      }
      setE2ERun(d.e2e_run);
      void refresh();
      setNotice(
        d.e2e_run.status === "queued"
          ? `⏳ Đã xếp «${topic.canonical_query_vi}» vào hàng đợi chạy AI.`
          : `⚡ Đã khởi chạy trọn gói AI cho «${topic.canonical_query_vi}».`
      );
    } finally {
      setStartingE2E(false);
      setRowActionTopicId(null);
    }
  }

  async function handleStartE2E() {
    if (!selected) return;
    await startE2EForTopic(selected);
  }

  async function resumeE2EByRunId(runId: string, topic?: TopicRow) {
    setError(null);
    setNotice(null);
    setResumingE2E(true);
    if (topic) {
      setRowActionTopicId(topic.id);
      if (selected?.id !== topic.id) {
        selectTopic(topic);
      }
    }
    try {
      const urls = researchSourceURLs
        .split(/\r?\n/)
        .map((s) => s.trim())
        .filter(Boolean);
      const res = await fetch(`/api/admin/e2e-runs/${runId}/resume`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          source_urls: urls,
          provider_id: e2eProviderId || undefined,
          model: e2eModel.trim() || undefined,
        }),
      });
      const d = (await res.json().catch(() => ({}))) as {
        error?: string;
        e2e_run?: E2ERunRow;
      };
      if (!res.ok || !d.e2e_run) {
        setError(d.error || "Không thể chạy lại từ bước lỗi");
        return;
      }
      setE2ERun(d.e2e_run);
      void refresh();
      setNotice(
        "↻ Đã tiếp tục chạy lại từ bước lỗi (giữ nguyên các bước đã hoàn tất trước đó)."
      );
    } finally {
      setResumingE2E(false);
      setRowActionTopicId(null);
    }
  }

  async function handleResumeE2E() {
    if (!e2eRun) return;
    await resumeE2EByRunId(e2eRun.id);
  }

  async function handleCancelE2E() {
    if (!e2eRun) return;
    const res = await fetch(`/api/admin/e2e-runs/${e2eRun.id}/cancel`, {
      method: "POST",
    });
    const d = (await res.json().catch(() => ({}))) as { e2e_run?: E2ERunRow };
    if (d.e2e_run) setE2ERun(d.e2e_run);
    void refresh();
  }

  const unscoredCount = useMemo(
    () =>
      data.topics.filter(
        (t) =>
          t.status !== "rejected" &&
          t.status !== "merged" &&
          (!t.total_score || t.total_score === 0)
      ).length,
    [data.topics]
  );

  async function handleBulkScore(onlyUnscored: boolean) {
    setError(null);
    setNotice(null);
    setBulkScoring(true);
    try {
      const res = await fetch("/api/admin/topics/analyze-bulk", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ only_unscored: onlyUnscored }),
      });
      const d = (await res.json().catch(() => ({}))) as {
        error?: string;
        analyzed?: number;
        failed?: number;
        total?: number;
        budget_stopped?: boolean;
      };
      if (!res.ok) {
        setError(d.error || "Không thể chấm điểm SEO hàng loạt");
        return;
      }
      await refresh();
      setNotice(
        `Đã chấm điểm SEO xong ${d.analyzed || 0}/${d.total || 0} chủ đề${
          d.failed ? ` (${d.failed} lỗi)` : ""
        }${d.budget_stopped ? " — tạm dừng do chạm hạn mức SERP ngày" : ""}.`
      );
    } finally {
      setBulkScoring(false);
    }
  }

  async function refresh() {
    const res = await fetch("/api/admin/topics", { cache: "no-store" });
    if (res.ok) {
      const next = (await res.json()) as TopicsPayload;
      setData(next);
    }
  }

  function selectTopic(t: TopicRow) {
    setSelectedId(t.id);
    setEditQuery(t.canonical_query_vi);
    setEditUserExample(t.user_example || "");
    setResearchJobId(null);
    setResearchRun(null);
    setEditClusterId(t.cluster_id);
    setRejectReason("");
    setMergeTargetId("");
    setNotice(null);
    setError(null);
  }

  async function handleSaveEdit() {
    if (!selected) return;
    setError(null);
    setNotice(null);
    const res = await fetch(`/api/admin/topics/${selected.id}`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        canonical_query_vi: editQuery || selected.canonical_query_vi,
        user_example:
          editUserExample !== null
            ? editUserExample
            : selected.user_example || "",
        cluster_id: editClusterId || selected.cluster_id,
      }),
    });
    if (!res.ok) {
      const d = (await res.json().catch(() => ({}))) as { error?: string };
      setError(d.error || "Không thể lưu chỉnh sửa");
      return;
    }
    await fetch(`/api/admin/topics/${selected.id}/analyze`, { method: "POST" });
    await refresh();
    setNotice("Đã lưu truy vấn VN & chấm điểm lại.");
  }

  async function handleApprove(id: string) {
    setError(null);
    setNotice(null);
    const res = await fetch(`/api/admin/topics/${id}/approve`, { method: "POST" });
    const d = (await res.json().catch(() => ({}))) as { error?: string };
    if (!res.ok) {
      setError(d.error || "Không thể duyệt chủ đề");
      return;
    }
    await refresh();
    setNotice("Đã duyệt chủ đề.");
  }

  async function handleReject(id: string) {
    setError(null);
    setNotice(null);
    if (!rejectReason.trim()) {
      setError("Vui lòng nhập lý do từ chối trước khi xác nhận.");
      return;
    }
    const res = await fetch(`/api/admin/topics/${id}/reject`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ reason: rejectReason.trim() }),
    });
    const d = (await res.json().catch(() => ({}))) as { error?: string };
    if (!res.ok) {
      setError(d.error || "Không thể từ chối");
      return;
    }
    setRejectReason("");
    await refresh();
    setNotice("Đã từ chối chủ đề kèm lý do.");
  }

  async function handleMerge(id: string) {
    setError(null);
    setNotice(null);
    if (!mergeTargetId) {
      setError("Chọn chủ đề đích để gộp cụm.");
      return;
    }
    const res = await fetch(`/api/admin/topics/${id}/merge`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ target_topic_id: mergeTargetId }),
    });
    const d = (await res.json().catch(() => ({}))) as { error?: string };
    if (!res.ok) {
      setError(d.error || "Không thể gộp chủ đề");
      return;
    }
    setMergeTargetId("");
    await refresh();
    setNotice("Đã gộp chủ đề và giữ nguyên nguồn tham chiếu.");
  }

  const ymylBlocked =
    selected?.gates_json && selected.gates_json.ymyl_safe
      ? !selected.gates_json.ymyl_safe.passed
      : false;

  const renderStageBadge = (row: TopicRow) => {
    const st = getEffectiveStage(row);
    const step = getEffectiveStepLabel(row);
    switch (st) {
      case "running":
        return (
          <span className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full bg-amber-container text-on-amber-container font-semibold text-[11px]">
            <span className="inline-block w-1.5 h-1.5 rounded-full bg-amber-600 animate-pulse" />
            Đang chạy{step ? ` · ${step}` : ""}
          </span>
        );
      case "queued":
        return (
          <span className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full bg-primary-container text-on-primary-container font-semibold text-[11px]">
            ⏳ Trong hàng đợi
          </span>
        );
      case "failed":
        return (
          <span className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full bg-danger-container text-on-danger-container font-semibold text-[11px]">
            ✖ AI lỗi{step ? ` · ${step}` : ""}
          </span>
        );
      case "ready_to_review":
        return (
          <span className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full bg-primary-container text-on-primary-container font-semibold text-[11px]">
            {row.article_status === "approved"
              ? "✓ Đã duyệt · Chờ đăng"
              : "✍ Đã xong AI · Chờ duyệt"}
          </span>
        );
      case "scheduled":
        return (
          <span className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full bg-amber-container text-on-amber-container font-semibold text-[11px]">
            🗓 Đã hẹn đăng
          </span>
        );
      case "published":
        return (
          <span className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full bg-success-container text-on-success-container font-semibold text-[11px]">
            ✓ Đã đăng live
          </span>
        );
      case "archived":
        return (
          <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-light-admin-surface text-light-admin-on-surface-variant text-[11px]">
            {row.status === "merged" ? "Đã gộp cụm" : "Đã loại"}
          </span>
        );
      default:
        return (
          <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-light-admin-surface border border-light-admin-border text-light-admin-on-surface-variant text-[11px]">
            Chưa chạy AI
          </span>
        );
    }
  };

  const stageTabs: Array<{
    key: StageFilterKey;
    label: string;
    count: number;
    sub?: string;
    tone: "default" | "amber" | "danger" | "primary" | "success" | "muted";
    pulse?: boolean;
  }> = [
    {
      key: "all",
      label: "Tất cả",
      count: stageCounts.all,
      tone: "default",
    },
    {
      key: "todo",
      label: "Chưa chạy AI",
      count: stageCounts.todo,
      tone: "default",
    },
    {
      key: "active",
      label: "Đang chạy & Chờ",
      count: stageCounts.active,
      sub:
        stageCounts.running > 0 && stageCounts.queued > 0
          ? `${stageCounts.running} chạy · ${stageCounts.queued} chờ`
          : undefined,
      tone: "amber",
      pulse: stageCounts.running > 0,
    },
    {
      key: "failed",
      label: "AI lỗi / Cần xử lý",
      count: stageCounts.failed,
      tone: "danger",
    },
    {
      key: "ready_to_review",
      label: "Xong AI · Chờ duyệt",
      count: stageCounts.ready_to_review,
      tone: "primary",
    },
    {
      key: "published",
      label: "Đã đăng",
      count: stageCounts.published_total,
      sub:
        stageCounts.scheduled > 0
          ? `${stageCounts.published} live · ${stageCounts.scheduled} hẹn`
          : undefined,
      tone: "success",
    },
    {
      key: "archived",
      label: "Đã loại / Gộp",
      count: stageCounts.archived,
      tone: "muted",
    },
  ];

  return (
    <>
      <header className="bg-light-surface-card border-b border-light-admin-border px-gutter-lg h-16 flex items-center justify-between gap-gutter-md">
        <h1 className="font-headline text-xl font-semibold">
          Chủ đề &amp; Cơ hội SEO
        </h1>
        <div className="flex flex-wrap items-center gap-2">
          <div className="px-3 py-1 rounded-full bg-light-admin-surface border border-light-admin-border font-code text-xs tabular-nums">
            ${data.daily_budget.total_spent_usd.toFixed(3)} / $
            {data.daily_budget.total_cap_usd.toFixed(2)} hôm nay
          </div>
          <button
            type="button"
            disabled={bulkScoring}
            onClick={() => handleBulkScore(unscoredCount > 0)}
            className="px-3 py-1.5 rounded border border-primary text-primary text-xs font-semibold hover:bg-primary-container disabled:opacity-40"
          >
            {bulkScoring
              ? "Đang chấm điểm..."
              : unscoredCount > 0
                ? `Chấm điểm SEO chưa chấm (${unscoredCount})`
                : "Chấm lại SEO tất cả"}
          </button>
          {unscoredCount > 0 && (
            <button
              type="button"
              disabled={bulkScoring}
              onClick={() => handleBulkScore(false)}
              className="px-2.5 py-1.5 rounded border border-light-admin-border text-xs font-medium hover:border-primary disabled:opacity-40"
            >
              Chấm tất cả
            </button>
          )}
          <Link
            href="/admin/sources"
            className="px-3 py-1.5 rounded bg-primary text-on-primary text-xs font-semibold"
          >
            + Thêm câu hỏi thủ công
          </Link>
        </div>
      </header>

      <main className="flex-1 p-gutter-lg flex flex-col gap-gutter-lg">
        <WorkflowGuideStrip current="topics" />

        <div className="rounded-lg border border-light-admin-border bg-light-surface-card px-4 py-2.5 text-xs text-light-admin-on-surface-variant flex flex-wrap items-center justify-between gap-2 leading-relaxed">
          <span>
            <strong className="text-light-admin-on-surface">
              Quy trình nhanh 2 bước:
            </strong>{" "}
            Chọn 1 chủ đề → nhấn{" "}
            <strong className="text-light-admin-on-surface">
              ⚡ Chạy trọn gói AI (E2E)
            </strong>{" "}
            → AI tự duyệt, tìm tài liệu gốc, viết bài tiếng Việt &amp; QA → bạn
            chỉ cần vào{" "}
            <strong className="text-light-admin-on-surface">
              Bài viết &amp; Duyệt
            </strong>{" "}
            để góp ý AI sửa thêm (nếu muốn) rồi bấm Duyệt &amp; Xuất bản.
          </span>
          <Link
            href="/admin/cli#loop-config"
            className="text-primary hover:underline font-semibold shrink-0"
          >
            Cấu hình Loop &amp; Prompt ⚙
          </Link>
        </div>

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

        {/* Unified Lifecycle Filter Strip */}
        <section className="grid grid-cols-2 sm:grid-cols-4 lg:grid-cols-7 gap-2">
          {stageTabs.map((tab) => {
            const active = stageFilter === tab.key;
            const toneStyle =
              tab.tone === "amber"
                ? active || tab.count > 0
                  ? "border-amber-500/80 bg-amber-container/35 text-on-amber-container"
                  : "border-light-admin-border bg-light-surface-card text-light-admin-on-surface"
                : tab.tone === "danger"
                  ? active || tab.count > 0
                    ? "border-danger/70 bg-danger-container/40 text-on-danger-container"
                    : "border-light-admin-border bg-light-surface-card text-light-admin-on-surface"
                  : tab.tone === "primary"
                    ? active
                      ? "border-primary bg-primary-container text-on-primary-container"
                      : tab.count > 0
                        ? "border-primary/50 bg-light-surface-card text-primary"
                        : "border-light-admin-border bg-light-surface-card text-light-admin-on-surface"
                    : tab.tone === "success"
                      ? active
                        ? "border-success bg-success-container text-on-success-container"
                        : "border-light-admin-border bg-light-surface-card text-success"
                      : active
                        ? "border-primary bg-primary-container/60 text-on-primary-container"
                        : "border-light-admin-border bg-light-surface-card text-light-admin-on-surface";

            return (
              <button
                key={tab.key}
                type="button"
                onClick={() => setStageFilter(tab.key)}
                className={`text-left rounded-lg px-3 py-2 border transition-all flex flex-col justify-between gap-1 ${toneStyle} ${
                  active ? "ring-2 ring-primary/30 shadow-sm" : "hover:border-primary"
                }`}
              >
                <span className="text-[11px] font-medium flex items-center gap-1.5 leading-tight">
                  {tab.pulse && (
                    <span className="inline-block w-2 h-2 rounded-full bg-amber-500 animate-pulse shrink-0" />
                  )}
                  <span className="truncate">{tab.label}</span>
                </span>
                <div className="flex items-baseline justify-between gap-1">
                  <span className="font-code text-lg font-bold tabular-nums leading-none">
                    {tab.count}
                  </span>
                  {tab.sub && (
                    <span className="text-[10px] opacity-80 truncate">
                      {tab.sub}
                    </span>
                  )}
                </div>
              </button>
            );
          })}
        </section>

        {/* Split View 65% / 35% */}
        <section className="grid grid-cols-12 gap-gutter-lg items-start">
          <div className="col-span-12 lg:col-span-8 bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
            <div className="px-4 py-2.5 border-b border-light-admin-border bg-light-admin-surface flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2 flex-1 min-w-[200px]">
                <input
                  type="search"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder="Tìm theo câu hỏi, tên bài viết, cụm..."
                  className="w-full max-w-xs rounded border border-light-admin-border bg-light-surface-card px-2.5 py-1.5 text-xs"
                />
                <span className="text-[11px] text-light-admin-on-surface-variant whitespace-nowrap hidden sm:inline">
                  Hiện {filtered.length}/{data.topics.length}
                </span>
              </div>
              <div className="flex flex-wrap items-center gap-2 text-xs">
                <select
                  value={clusterFilter}
                  onChange={(e) => setClusterFilter(e.target.value)}
                  className="rounded border border-light-admin-border bg-light-surface-card px-2 py-1.5"
                >
                  <option value="all">Cụm: Tất cả</option>
                  {clusters.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name} ({c.published_article_count})
                    </option>
                  ))}
                </select>
                <select
                  value={sortMode}
                  onChange={(e) => setSortMode(e.target.value as SortMode)}
                  className="rounded border border-light-admin-border bg-light-surface-card px-2 py-1.5"
                  aria-label="Sắp xếp danh sách"
                >
                  <option value="workflow">Sắp xếp: Ưu tiên cần xử lý</option>
                  <option value="score_desc">Sắp xếp: Điểm SEO cao → thấp</option>
                  <option value="default">Sắp xếp: Mới cập nhật</option>
                </select>
              </div>
            </div>

            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead className="bg-light-admin-surface border-b border-light-admin-border text-light-admin-on-surface-variant">
                  <tr>
                    <th className="px-3.5 py-2.5">Chủ đề &amp; Cụm</th>
                    <th className="px-2 py-2.5 text-center w-16">SEO</th>
                    <th className="px-2.5 py-2.5 w-48">Tiến độ</th>
                    <th className="px-3.5 py-2.5 text-right w-40">Hành động nhanh</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-light-admin-border">
                  {filtered.length === 0 ? (
                    <tr>
                      <td
                        colSpan={4}
                        className="px-4 py-10 text-center text-light-admin-on-surface-variant"
                      >
                        {data.topics.length === 0
                          ? "Chưa có chủ đề nào. Nhấn «+ Thêm câu hỏi thủ công» ở góc phải để bắt đầu."
                          : "Không có chủ đề nào khớp bộ lọc hiện tại."}
                      </td>
                    </tr>
                  ) : (
                    filtered.map((row) => {
                      const isSel = selected?.id === row.id;
                      const isYMYL = Boolean(
                        row.gates_json?.ymyl_safe &&
                          !row.gates_json.ymyl_safe.passed
                      );
                      const stage = getEffectiveStage(row);
                      const isBusyRow = rowActionTopicId === row.id;
                      const scoreVal = row.total_score ?? null;
                      const scoreColor =
                        scoreVal === null
                          ? "text-light-admin-on-surface-variant"
                          : scoreVal >= 70
                            ? "text-success font-bold"
                            : scoreVal >= 45
                              ? "text-primary font-semibold"
                              : "text-light-admin-on-surface-variant";

                      return (
                        <tr
                          key={row.id}
                          onClick={() => selectTopic(row)}
                          className={`cursor-pointer transition-colors ${
                            isSel
                              ? "bg-primary-container/60"
                              : "hover:bg-light-admin-surface"
                          }`}
                        >
                          <td className="px-3.5 py-3">
                            <div className="font-medium text-light-admin-on-surface line-clamp-2 leading-snug">
                              {row.canonical_query_vi}
                            </div>
                            <div className="flex flex-wrap items-center gap-1.5 mt-1.5">
                              <span className="px-1.5 py-0.5 rounded bg-light-surface-card border border-light-admin-border text-[10px] text-light-admin-on-surface-variant">
                                {row.cluster_name}
                              </span>
                              <span className="font-code text-[10px] text-light-admin-on-surface-variant">
                                {row.source_platform}
                              </span>
                              {row.user_example?.trim() && (
                                <span
                                  className="px-1.5 py-0.5 rounded bg-primary-container/70 text-on-primary-container text-[10px] font-medium"
                                  title="Có ví dụ thực tế người dùng"
                                >
                                  Có ví dụ
                                </span>
                              )}
                              {isYMYL && (
                                <span className="px-1.5 py-0.5 rounded bg-danger-container text-on-danger-container font-semibold text-[10px]">
                                  YMYL
                                </span>
                              )}
                            </div>
                          </td>

                          <td className="px-2 py-3 text-center font-code tabular-nums">
                            <span className={scoreColor}>
                              {scoreVal !== null ? scoreVal : "—"}
                            </span>
                          </td>

                          <td className="px-2.5 py-3 whitespace-nowrap">
                            <div className="flex flex-col items-start gap-1">
                              {renderStageBadge(row)}
                              {stage === "failed" && row.article_id && (
                                <span className="text-[10px] text-light-admin-on-surface-variant pl-1">
                                  Đã có bản nháp bài viết
                                </span>
                              )}
                              {stage === "todo" && row.status === "approved" && (
                                <span className="text-[10px] text-success pl-1">
                                  Đã duyệt chủ đề
                                </span>
                              )}
                            </div>
                          </td>

                          <td
                            className="px-3.5 py-3 text-right whitespace-nowrap"
                            onClick={(e) => e.stopPropagation()}
                          >
                            {stage === "published" ? (
                              <div className="inline-flex items-center gap-1.5">
                                {row.article_slug && row.cluster_slug && (
                                  <a
                                    href={`/${row.cluster_slug}/${row.article_slug}`}
                                    target="_blank"
                                    rel="noreferrer"
                                    className="px-2.5 py-1 rounded bg-success text-on-success font-semibold hover:opacity-90"
                                  >
                                    Xem bài ↗
                                  </a>
                                )}
                                {row.article_id && (
                                  <Link
                                    href={`/admin/articles?article=${row.article_id}`}
                                    className="px-2 py-1 rounded border border-light-admin-border bg-light-surface-card hover:border-primary font-medium"
                                  >
                                    Sửa
                                  </Link>
                                )}
                              </div>
                            ) : stage === "ready_to_review" || stage === "scheduled" ? (
                              <Link
                                href={
                                  row.article_id
                                    ? `/admin/articles?article=${row.article_id}`
                                    : "/admin/articles"
                                }
                                className="inline-flex items-center px-2.5 py-1 rounded bg-primary text-on-primary font-semibold hover:opacity-90"
                              >
                                {stage === "scheduled" ? "Xem lịch →" : "Duyệt bài →"}
                              </Link>
                            ) : stage === "failed" ? (
                              <div className="inline-flex items-center gap-1.5">
                                <button
                                  type="button"
                                  disabled={isBusyRow || resumingE2E || startingE2E}
                                  onClick={() =>
                                    row.e2e_run_id
                                      ? resumeE2EByRunId(row.e2e_run_id, row)
                                      : startE2EForTopic(row)
                                  }
                                  className="px-2.5 py-1 rounded border border-danger bg-danger-container text-on-danger-container font-semibold hover:bg-danger hover:text-white transition-colors disabled:opacity-40"
                                >
                                  {isBusyRow ? "Đang gửi..." : "↻ Chạy lại"}
                                </button>
                                {row.article_id && (
                                  <Link
                                    href={`/admin/articles?article=${row.article_id}`}
                                    className="px-2 py-1 rounded border border-light-admin-border bg-light-surface-card hover:border-primary"
                                  >
                                    Nháp
                                  </Link>
                                )}
                              </div>
                            ) : stage === "running" || stage === "queued" ? (
                              <button
                                type="button"
                                onClick={() => selectTopic(row)}
                                className="px-2.5 py-1 rounded border border-amber-500/60 text-on-amber-container bg-amber-container/40 font-medium hover:bg-amber-container"
                              >
                                Xem tiến trình
                              </button>
                            ) : stage === "todo" ? (
                              <button
                                type="button"
                                disabled={Boolean(isYMYL) || isBusyRow || startingE2E}
                                onClick={() => startE2EForTopic(row)}
                                className="px-2.5 py-1 rounded bg-primary text-on-primary font-semibold hover:opacity-90 disabled:opacity-40"
                              >
                                {isBusyRow ? "Đang gửi..." : "⚡ Chạy AI"}
                              </button>
                            ) : (
                              <span className="text-[11px] text-light-admin-on-surface-variant">
                                —
                              </span>
                            )}
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>
          </div>

          {/* Right Inspector (35% -> 4 cols): Action-first layout */}
          <aside className="col-span-12 lg:col-span-4 bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-gutter-md">
            {!selected ? (
              <p className="text-xs text-light-admin-on-surface-variant">
                Chọn một chủ đề ở bảng bên trái để chạy AI, xem tiến trình, sửa ngữ cảnh hoặc kiểm tra điểm SEO.
              </p>
            ) : (
              <>
                {/* 1. Selected Topic Header & Quick Status */}
                <div className="flex flex-col gap-2 border-b border-light-admin-border pb-3">
                  <div className="flex items-center justify-between gap-2 flex-wrap">
                    {renderStageBadge(selected)}
                    <span className="px-2 py-0.5 rounded-full bg-light-admin-surface border border-light-admin-border font-code text-[11px] tabular-nums">
                      SEO: <strong>{selected.total_score ?? "—"}</strong>/100
                      {selected.confidence ? ` · ${selected.confidence}` : ""}
                    </span>
                  </div>
                  <h2 className="font-headline text-sm font-semibold text-light-admin-on-surface leading-snug">
                    {selected.canonical_query_vi}
                  </h2>
                  <div className="flex flex-wrap items-center gap-1.5 text-[11px] text-light-admin-on-surface-variant">
                    <span className="px-1.5 py-0.5 rounded bg-light-admin-surface border border-light-admin-border">
                      {selected.cluster_name} ({selected.cluster_published_count} bài)
                    </span>
                    <span>·</span>
                    <span>{selected.search_intent}</span>
                    <span>·</span>
                    <span className="font-code">{selected.source_platform}</span>
                  </div>
                </div>

                {/* 2. Linked Article Banner (Published / Ready to Review / Draft) */}
                {selected.article_id && (
                  <div
                    className={`rounded-lg border p-3 flex flex-col gap-2 text-xs ${
                      selected.article_status === "published"
                        ? "border-success/50 bg-success-container/35"
                        : "border-primary/40 bg-primary-container/35"
                    }`}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-semibold text-light-admin-on-surface">
                        {selected.article_status === "published"
                          ? "✓ Bài viết đã xuất bản"
                          : selected.article_status === "scheduled"
                            ? "🗓 Bài viết đã hẹn lịch đăng"
                            : "✍ Bài viết đã tạo từ AI"}
                      </span>
                      <span className="font-code text-[10px] uppercase px-1.5 py-0.5 rounded bg-light-surface-card border border-light-admin-border">
                        {selected.article_status}
                      </span>
                    </div>
                    {selected.article_title && (
                      <div className="text-[11px] text-light-admin-on-surface-variant line-clamp-2">
                        {selected.article_title}
                      </div>
                    )}
                    <div className="flex flex-wrap gap-2 pt-0.5">
                      {selected.article_status === "published" &&
                        selected.article_slug &&
                        selected.cluster_slug && (
                          <a
                            href={`/${selected.cluster_slug}/${selected.article_slug}`}
                            target="_blank"
                            rel="noreferrer"
                            className="flex-1 text-center py-1.5 px-2.5 rounded bg-success text-on-success font-semibold hover:opacity-90"
                          >
                            Xem bài đang đăng ↗
                          </a>
                        )}
                      <Link
                        href={`/admin/articles?article=${selected.article_id}`}
                        className={`flex-1 text-center py-1.5 px-2.5 rounded font-semibold ${
                          selected.article_status === "published"
                            ? "border border-light-admin-border bg-light-surface-card text-light-admin-on-surface hover:border-primary"
                            : "bg-primary text-on-primary hover:opacity-90"
                        }`}
                      >
                        {selected.article_status === "published"
                          ? "Sửa bài viết →"
                          : "Duyệt & Xuất bản →"}
                      </Link>
                    </div>
                  </div>
                )}

                {/* 3. Primary 1-Click E2E Loop Action (at top for fast access) */}
                <div className="rounded-lg border-2 border-primary bg-primary-container/30 p-3 flex flex-col gap-2.5">
                  <div className="flex items-center justify-between gap-2 text-xs">
                    <span className="font-semibold text-light-admin-on-surface">
                      ⚡ Chạy trọn gói AI (E2E)
                    </span>
                    <Link
                      href="/admin/cli#loop-config"
                      className="text-[11px] text-primary hover:underline font-medium"
                    >
                      Cấu hình Loop ⚙
                    </Link>
                  </div>

                  {(() => {
                    const readyProvs = cliProviders.filter(
                      (p) => p.installed && p.authenticated
                    );
                    if (readyProvs.length === 0) return null;
                    const chosenProv =
                      readyProvs.find((p) => p.id === e2eProviderId) ||
                      readyProvs[0];
                    const availModels = chosenProv?.available_models || [];
                    return (
                      <div className="grid grid-cols-1 sm:grid-cols-2 gap-1.5 text-[11px]">
                        <select
                          value={e2eProviderId}
                          onChange={(e) => {
                            const nextId = e.target.value;
                            setE2EProviderId(nextId);
                            const nextP = readyProvs.find(
                              (p) => p.id === nextId
                            );
                            setE2EModel(nextP?.default_model || "");
                          }}
                          className="rounded border border-light-admin-border bg-light-surface-card px-2 py-1 font-medium"
                          aria-label="Chọn AI CLI hoặc API đã cấu hình"
                        >
                          {readyProvs.map((p) => (
                            <option key={p.id} value={p.id}>
                              {p.display_name} ✓
                            </option>
                          ))}
                        </select>
                        <select
                          value={
                            e2eModel === "" || availModels.includes(e2eModel)
                              ? e2eModel
                              : "__custom__"
                          }
                          onChange={(e) => {
                            if (e.target.value !== "__custom__") {
                              setE2EModel(e.target.value);
                            }
                          }}
                          className="rounded border border-light-admin-border bg-light-surface-card px-2 py-1 font-code"
                          aria-label="Chọn model cụ thể"
                        >
                          <option value="">Model: Mặc định</option>
                          {availModels.map((m) => (
                            <option key={m} value={m}>
                              {m}
                            </option>
                          ))}
                          {e2eModel !== "" &&
                            !availModels.includes(e2eModel) && (
                              <option value="__custom__">{e2eModel}</option>
                            )}
                        </select>
                      </div>
                    );
                  })()}

                  <button
                    type="button"
                    disabled={
                      ymylBlocked ||
                      startingE2E ||
                      e2eRun?.status === "running" ||
                      e2eRun?.status === "queued"
                    }
                    onClick={handleStartE2E}
                    className="w-full py-2.5 rounded bg-primary text-on-primary text-xs font-semibold disabled:opacity-40"
                  >
                    {ymylBlocked
                      ? "Bị chặn tự động (YMYL)"
                      : startingE2E
                        ? "Đang xếp hàng..."
                        : e2eRun?.status === "queued"
                          ? "⏳ Đang xếp hàng chờ lượt chạy..."
                          : e2eRun?.status === "running"
                            ? "Đang chạy trọn gói E2E..."
                            : selected.article_id
                              ? "⚡ Chạy lại trọn gói AI (tạo bản mới)"
                              : "⚡ Chạy trọn gói AI (Nghiên cứu → Viết bài → QA)"}
                  </button>

                  {e2eRun && (
                    <div className="flex flex-col gap-2 border-t border-light-admin-border pt-2 text-xs">
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-code text-[11px] font-semibold">
                          {e2eRun.provider_id} ·{" "}
                          {e2eRun.status === "queued"
                            ? "⏳ trong hàng đợi"
                            : e2eRun.status}
                        </span>
                        {(e2eRun.status === "running" ||
                          e2eRun.status === "queued") && (
                          <button
                            type="button"
                            onClick={handleCancelE2E}
                            className="text-[11px] text-danger hover:underline font-medium"
                          >
                            {e2eRun.status === "queued"
                              ? "Hủy hàng đợi"
                              : "Hủy chạy"}
                          </button>
                        )}
                      </div>
                      <ul className="flex flex-col gap-1">
                        {(e2eRun.stages || []).map((st) => (
                          <li
                            key={st.stage}
                            className="flex items-center justify-between gap-2 text-[11px]"
                          >
                            <span>{st.label}</span>
                            <span
                              className={`px-1.5 py-0.5 rounded font-code text-[10px] font-semibold ${
                                st.status === "completed"
                                  ? "bg-success-container text-on-success-container"
                                  : st.status === "running"
                                    ? "bg-primary-container text-on-primary-container"
                                    : st.status === "needs_attention"
                                      ? "bg-amber-container text-on-amber-container"
                                      : st.status === "failed"
                                        ? "bg-danger-container text-on-danger-container"
                                        : "bg-light-admin-surface text-light-admin-on-surface-variant"
                              }`}
                            >
                              {st.summary || st.status}
                            </span>
                          </li>
                        ))}
                      </ul>

                      {e2eRun.status === "failed" && e2eRun.error_message && (
                        <div className="rounded border border-danger/40 bg-danger-container px-2.5 py-2 text-[11px] text-on-danger-container">
                          <strong>✖ Lỗi:</strong> {e2eRun.error_message}
                        </div>
                      )}

                      {e2eRun.status === "needs_attention" && (
                        <div className="rounded border border-amber-500/40 bg-amber-container px-2.5 py-2 text-[11px] text-on-amber-container">
                          <strong>⚠️ AI báo thiếu dữ liệu:</strong>{" "}
                          {e2eRun.error_message}
                        </div>
                      )}

                      {(e2eRun.status === "failed" ||
                        e2eRun.status === "canceled" ||
                        e2eRun.status === "needs_attention") && (
                        <button
                          type="button"
                          disabled={resumingE2E || startingE2E}
                          onClick={handleResumeE2E}
                          className="w-full py-2 rounded border border-primary bg-light-surface-card text-primary hover:bg-primary hover:text-on-primary text-xs font-semibold transition-colors disabled:opacity-50"
                        >
                          {resumingE2E
                            ? "Đang chạy lại từ bước lỗi..."
                            : `↻ Chạy lại từ bước lỗi (${
                                (e2eRun.stages || []).find(
                                  (st) =>
                                    st.status !== "completed" &&
                                    st.status !== "skipped"
                                )?.label || e2eRun.current_stage
                              })`}
                        </button>
                      )}

                      <details open={e2eRun.status === "running"}>
                        <summary className="cursor-pointer text-[11px] text-light-admin-on-surface-variant">
                          Xem nhật ký chạy AI
                        </summary>
                        <pre className="mt-1 max-h-36 overflow-auto rounded bg-[#141414] text-[#F3F1EC] p-2 font-code text-[10px] whitespace-pre-wrap">
                          {e2eRun.log_output}
                        </pre>
                      </details>
                    </div>
                  )}
                </div>

                {/* 4. Edit Canonical VN Query, User Example & Cluster */}
                <div className="flex flex-col gap-2 border-b border-light-admin-border pb-3">
                  <div className="text-xs font-semibold">
                    Chỉnh sửa truy vấn VN, ví dụ thực tế &amp; cụm
                  </div>
                  <input
                    type="text"
                    value={editQuery || selected.canonical_query_vi}
                    onChange={(e) => setEditQuery(e.target.value)}
                    className="rounded border border-light-admin-border px-2 py-1.5 text-xs"
                  />
                  <textarea
                    rows={2}
                    value={
                      editUserExample !== null
                        ? editUserExample
                        : selected.user_example || ""
                    }
                    onChange={(e) => setEditUserExample(e.target.value)}
                    placeholder="Ví dụ thực tế / ngữ cảnh người dùng (AI dùng khi Nghiên cứu & Viết bài)..."
                    className="rounded border border-light-admin-border px-2 py-1.5 text-xs"
                  />
                  <div className="flex gap-2">
                    <select
                      value={editClusterId || selected.cluster_id}
                      onChange={(e) => setEditClusterId(e.target.value)}
                      className="flex-1 rounded border border-light-admin-border px-2 py-1.5 text-xs bg-light-surface-card"
                    >
                      {clusters.map((c) => (
                        <option key={c.id} value={c.id}>
                          {c.name} ({c.published_article_count})
                        </option>
                      ))}
                    </select>
                    <button
                      type="button"
                      onClick={handleSaveEdit}
                      className="px-2.5 py-1.5 rounded border border-primary text-primary text-xs font-medium"
                    >
                      Lưu &amp; chấm lại
                    </button>
                  </div>
                </div>

                {/* 5. Collapsible SEO Analysis Details (5 Gates, 6 Bars, Top 10 SERP) */}
                <details className="border-b border-light-admin-border pb-3">
                  <summary className="cursor-pointer text-xs font-semibold text-light-admin-on-surface flex items-center justify-between gap-2">
                    <span>
                      Chi tiết chấm điểm SEO ({selected.total_score ?? 0}/100)
                    </span>
                    <span className="text-[11px] font-normal text-light-admin-on-surface-variant">
                      5 cổng lọc · SERP VN
                    </span>
                  </summary>
                  <div className="mt-3 flex flex-col gap-3">
                    {selected.gates_json?.ymyl_safe && (
                      <div className="flex flex-col gap-1.5 border-b border-light-admin-border pb-3">
                        <div className="text-xs font-semibold">
                          5 Cổng lọc Pass/Fail
                        </div>
                        {(
                          [
                            ["YMYL Auto-Block", selected.gates_json.ymyl_safe],
                            [
                              "Nguồn chính thức",
                              selected.gates_json.official_source_available,
                            ],
                            [
                              "Không cần test vật lý",
                              selected.gates_json.no_fake_testing,
                            ],
                            [
                              "Không trùng SERP (<40%)",
                              selected.gates_json.non_duplicate_intent,
                            ],
                            [
                              "Chiều sâu nhiều bước",
                              selected.gates_json.multi_step_depth,
                            ],
                          ] as Array<[string, GateResult | undefined]>
                        )
                          .filter((entry): entry is [string, GateResult] =>
                            Boolean(entry[1])
                          )
                          .map(([label, g]) => (
                            <div
                              key={label}
                              className="flex items-start justify-between gap-2 text-xs"
                            >
                              <span
                                className="text-light-admin-on-surface-variant"
                                title={g.reason}
                              >
                                {label}
                              </span>
                              <span
                                className={`px-1.5 py-0.5 rounded font-code text-[11px] shrink-0 ${
                                  g.passed
                                    ? "bg-success-container text-on-success-container"
                                    : "bg-danger-container text-on-danger-container"
                                }`}
                              >
                                {g.passed ? "PASS" : "FAIL"}
                              </span>
                            </div>
                          ))}
                      </div>
                    )}

                    {selected.breakdown_json &&
                      selected.breakdown_json.length > 0 && (
                        <div className="flex flex-col gap-2.5 border-b border-light-admin-border pb-3">
                          {selected.breakdown_json.map((f) => {
                            const pct = Math.round(
                              (f.score / Math.max(1, f.max_score)) * 100
                            );
                            return (
                              <div key={f.key} className="flex flex-col gap-1">
                                <div className="flex justify-between text-xs">
                                  <span className="font-medium">{f.label}</span>
                                  <span className="font-code tabular-nums">
                                    {f.score}/{f.max_score}
                                  </span>
                                </div>
                                <div className="w-full h-1.5 rounded-full bg-light-admin-surface overflow-hidden">
                                  <div
                                    className={`h-full ${
                                      f.missing_flag ? "bg-amber" : "bg-primary"
                                    }`}
                                    style={{ width: `${pct}%` }}
                                  />
                                </div>
                                <div className="flex flex-wrap gap-1.5 font-code text-[11px]">
                                  {f.provenance.map((p) => (
                                    <span
                                      key={p}
                                      className={
                                        p.includes("Đo lường")
                                          ? "text-primary"
                                          : "text-on-amber-container"
                                      }
                                    >
                                      {p}
                                    </span>
                                  ))}
                                  {f.missing_flag && (
                                    <span className="px-1 rounded bg-amber-container text-on-amber-container">
                                      [Thiếu dữ liệu: {f.missing_flag}]
                                    </span>
                                  )}
                                </div>
                              </div>
                            );
                          })}
                        </div>
                      )}

                    {selected.serp_snapshot_json &&
                      selected.serp_snapshot_json.length > 0 && (
                        <div className="flex flex-col gap-1.5">
                          <div className="text-xs font-semibold">
                            Top {selected.serp_snapshot_json.length} kết quả SERP VN
                          </div>
                          <ul className="flex flex-col gap-1 text-xs">
                            {selected.serp_snapshot_json.map((item) => (
                              <li
                                key={item.rank}
                                className="flex items-center justify-between gap-2"
                              >
                                <span className="truncate">
                                  {item.rank}. {item.domain}
                                </span>
                                <span className="font-code text-[10px] text-light-admin-on-surface-variant shrink-0">
                                  {(item.tags || []).slice(0, 2).join(" · ") ||
                                    "VN"}
                                </span>
                              </li>
                            ))}
                          </ul>
                        </div>
                      )}
                  </div>
                </details>

                {/* 6. Collapsible Advanced Management (Merge / Reject / Manual Steps) */}
                <details>
                  <summary className="cursor-pointer text-[11px] text-light-admin-on-surface-variant hover:text-light-admin-on-surface">
                    Quản trị nâng cao (Gộp cụm · Từ chối · Chạy thủ công từng bước)
                  </summary>
                  <div className="mt-2.5 flex flex-col gap-2.5">
                    <div className="flex gap-2">
                      <select
                        value={mergeTargetId}
                        onChange={(e) => setMergeTargetId(e.target.value)}
                        className="flex-1 rounded border border-light-admin-border px-2 py-1 text-xs bg-light-surface-card"
                      >
                        <option value="">Gộp vào chủ đề khác...</option>
                        {data.topics
                          .filter(
                            (t) => t.id !== selected.id && t.status !== "merged"
                          )
                          .map((t) => (
                            <option key={t.id} value={t.id}>
                              {t.canonical_query_vi.slice(0, 48)}
                            </option>
                          ))}
                      </select>
                      <button
                        type="button"
                        onClick={() => handleMerge(selected.id)}
                        className="px-2.5 py-1 rounded border border-light-admin-border text-xs"
                      >
                        Gộp cụm
                      </button>
                    </div>

                    <div className="flex gap-2">
                      <input
                        type="text"
                        value={rejectReason}
                        onChange={(e) => setRejectReason(e.target.value)}
                        placeholder="Lý do từ chối (bắt buộc)..."
                        className="flex-1 rounded border border-light-admin-border px-2 py-1 text-xs"
                      />
                      <button
                        type="button"
                        onClick={() => handleReject(selected.id)}
                        className="px-2.5 py-1 rounded border border-danger text-danger text-xs font-medium"
                      >
                        Từ chối
                      </button>
                    </div>

                    <div className="border-t border-light-admin-border pt-2 flex flex-col gap-2">
                      <button
                        type="button"
                        disabled={ymylBlocked || selected.status === "approved"}
                        onClick={() => handleApprove(selected.id)}
                        className="w-full py-2 rounded border border-primary text-primary text-xs font-semibold disabled:opacity-40"
                      >
                        {ymylBlocked
                          ? "Bị chặn tự động (YMYL)"
                          : selected.status === "approved"
                            ? "Đã duyệt chủ đề"
                            : "Duyệt chủ đề thủ công"}
                      </button>

                      {selected.status === "approved" && (
                        <div className="flex flex-col gap-2">
                          <button
                            type="button"
                            disabled={startingResearch}
                            onClick={async () => {
                              setError(null);
                              setNotice(null);
                              setStartingResearch(true);
                              try {
                                const urls = researchSourceURLs
                                  .split(/\r?\n/)
                                  .map((s) => s.trim())
                                  .filter(Boolean);
                                const r = await fetch(
                                  `/api/admin/topics/${selected.id}/research`,
                                  {
                                    method: "POST",
                                    headers: {
                                      "Content-Type": "application/json",
                                    },
                                    body: JSON.stringify({ source_urls: urls }),
                                  }
                                );
                                const d = (await r
                                  .json()
                                  .catch(() => ({}))) as {
                                  error?: string;
                                  mode?: string;
                                  handoff_job?: { id: string };
                                  cli_run?: InlineCLIRunRow;
                                };
                                if (!r.ok) {
                                  setError(
                                    d.error || "Không thể chạy Nghiên cứu"
                                  );
                                  return;
                                }
                                if (d.mode === "handoff" && d.handoff_job) {
                                  setResearchJobId(d.handoff_job.id);
                                  setResearchRun(d.cli_run || null);
                                  setNotice(
                                    d.cli_run
                                      ? `Đã tự động chạy ${d.cli_run.command_summary} để tìm tài liệu chính thức — xem tiến trình bên dưới.`
                                      : "Đã tạo gói Nghiên cứu (kèm Research Skill tự tìm tài liệu chính thức). Nhấn «Chạy ngay bằng AI CLI» bên dưới."
                                  );
                                  return;
                                }
                                setNotice(
                                  "Đã hoàn thành AI Research. Xem báo cáo tại mục Báo cáo nghiên cứu."
                                );
                              } finally {
                                setStartingResearch(false);
                              }
                            }}
                            className="w-full py-2 rounded border border-primary bg-primary-container text-on-primary-container text-xs font-semibold disabled:opacity-50"
                          >
                            {startingResearch
                              ? "Đang chuẩn bị gói Nghiên cứu..."
                              : "Bước tiếp: AI tự tìm tài liệu & Nghiên cứu"}
                          </button>

                          <details className="text-xs">
                            <summary className="cursor-pointer text-[11px] text-light-admin-on-surface-variant hover:text-light-admin-on-surface">
                              Gợi ý link tài liệu cụ thể (không bắt buộc)
                            </summary>
                            <textarea
                              rows={2}
                              value={researchSourceURLs}
                              onChange={(e) =>
                                setResearchSourceURLs(e.target.value)
                              }
                              placeholder={
                                "Mỗi dòng 1 URL nếu bạn muốn chỉ định thêm tài liệu riêng..."
                              }
                              className="mt-1.5 w-full rounded border border-light-admin-border px-2.5 py-1.5 font-code text-[11px]"
                            />
                          </details>

                          {researchJobId && (
                            <InlineCLIRunner
                              handoffJobId={researchJobId}
                              initialRun={researchRun}
                              title="Chạy AI tự tìm kiếm web & lập báo cáo nghiên cứu"
                              nextStepHref="/admin/research"
                              nextStepLabel="Mở Báo cáo nghiên cứu"
                            />
                          )}
                        </div>
                      )}
                    </div>
                  </div>
                </details>
              </>
            )}
          </aside>
        </section>
      </main>
    </>
  );
}
