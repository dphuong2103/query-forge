"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import type { CLIProviderView } from "@/components/CLIRunnerClient";
import WorkflowGuideStrip from "@/components/WorkflowGuideStrip";

interface CLIRunRow {
  id: string;
  handoff_job_id: string;
  provider_id: string;
  model_used: string;
  status:
    | "queued"
    | "running"
    | "importing"
    | "completed"
    | "needs_attention"
    | "failed"
    | "canceled";
  command_summary: string;
  log_output: string;
  raw_output: string;
  error_message: string;
  started_at: string;
  finished_at?: string;
}

export type HandoffStep =
  | "query_mapping"
  | "scoring_classifiers"
  | "research"
  | "draft"
  | "qa";

export interface HandoffJobRow {
  id: string;
  step: HandoffStep;
  status: "pending" | "imported" | "failed" | "cancelled";
  item_count: number;
  prompt_pack_markdown: string;
  expected_format: "json" | "markdown_frontmatter";
  allowed_source_urls: string[];
  pasted_output: string;
  validation_errors_json: string[];
  created_at: string;
  imported_at: string | null;
}

export interface HandoffTopicOption {
  id: string;
  label: string;
  cluster_name: string;
  status: string;
}

export interface HandoffArticleOption {
  id: string;
  title: string;
  cluster_name: string;
  status: string;
}

const STEP_META: Array<{
  key: HandoffStep;
  label: string;
  batchable: boolean;
  optional: boolean;
  formatLabel: string;
  nextHref: string;
  nextLabel: string;
}> = [
  {
    key: "query_mapping",
    label: "1. Dịch sang truy vấn VN",
    batchable: true,
    optional: true,
    formatLabel: "Tùy chọn · Dịch câu hỏi tiếng Anh sang tiếng Việt (gộp tối đa 20)",
    nextHref: "/admin/topics",
    nextLabel: "Mở Chủ đề & SEO để duyệt & nghiên cứu",
  },
  {
    key: "scoring_classifiers",
    label: "2. Chấm điểm SEO ưu tiên",
    batchable: true,
    optional: true,
    formatLabel: "Tùy chọn · Chấm điểm 0–100 để chọn chủ đề đáng viết trước",
    nextHref: "/admin/topics",
    nextLabel: "Mở Chủ đề & SEO xem điểm & duyệt",
  },
  {
    key: "research",
    label: "3. Đọc tài liệu & Nghiên cứu",
    batchable: false,
    optional: false,
    formatLabel: "Bắt buộc · Rút ra ý chính kèm link nguồn chính thức",
    nextHref: "/admin/research",
    nextLabel: "Mở Báo cáo nghiên cứu để viết bản nháp",
  },
  {
    key: "draft",
    label: "4. Viết bài nháp tiếng Việt",
    batchable: false,
    optional: false,
    formatLabel: "Bắt buộc · Sinh bài hướng dẫn hoàn chỉnh từ nghiên cứu",
    nextHref: "/admin/articles",
    nextLabel: "Mở Bài viết & Duyệt để biên tập & xuất bản",
  },
  {
    key: "qa",
    label: "5. Kiểm định chất lượng (QA)",
    batchable: false,
    optional: true,
    formatLabel: "Tùy chọn · Nhờ AI rà lỗi kỹ thuật và văn phong trước khi đăng",
    nextHref: "/admin/articles",
    nextLabel: "Mở Bài viết & Duyệt để hoàn tất xuất bản",
  },
];

export default function HandoffClient({
  initialJobs,
  initialPendingByStep,
  initialStepModes,
  topics,
  articles,
  cliProviders = [],
}: {
  initialJobs: HandoffJobRow[];
  initialPendingByStep: Record<string, number>;
  initialStepModes: Record<string, "handoff" | "api">;
  topics: HandoffTopicOption[];
  articles: HandoffArticleOption[];
  cliProviders?: CLIProviderView[];
}) {
  const [jobs, setJobs] = useState<HandoffJobRow[]>(initialJobs);
  const [pendingByStep, setPendingByStep] =
    useState<Record<string, number>>(initialPendingByStep);
  const [stepFilter, setStepFilter] = useState<string>("");
  const [selectedId, setSelectedId] = useState<string | null>(
    initialJobs[0]?.id || null
  );
  const [copied, setCopied] = useState(false);
  const [pastedOutput, setPastedOutput] = useState(
    initialJobs[0]?.pasted_output || ""
  );
  const [validationErrors, setValidationErrors] = useState<string[]>(
    initialJobs[0]?.validation_errors_json || []
  );
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [importing, setImporting] = useState(false);

  // New Prompt Pack creator state
  const [createStep, setCreateStep] = useState<HandoffStep>("query_mapping");
  const [selectedTopicIDs, setSelectedTopicIDs] = useState<string[]>([]);
  const [singleEntityID, setSingleEntityID] = useState<string>("");
  const [creating, setCreating] = useState(false);

  // 1-click CLI execution state
  const runnableProviders = cliProviders.filter((p) => p.enabled && p.installed);
  const defaultProvider =
    runnableProviders.find((p) => p.authenticated) || runnableProviders[0];
  const [selectedProviderId, setSelectedProviderId] = useState<string>(
    defaultProvider?.id || cliProviders[0]?.id || "codex"
  );
  const [cliModelOverride, setCliModelOverride] = useState<string>("");
  const [activeRun, setActiveRun] = useState<CLIRunRow | null>(null);
  const [startingCLI, setStartingCLI] = useState(false);

  const visibleJobs = stepFilter
    ? jobs.filter((j) => j.step === stepFilter)
    : jobs;
  const selected =
    jobs.find((j) => j.id === selectedId) || visibleJobs[0] || null;

  const refreshJobs = useCallback(async (keepSelectedId?: string) => {
    const res = await fetch("/api/admin/handoff/jobs", { cache: "no-store" });
    if (res.ok) {
      const d = (await res.json()) as {
        jobs?: HandoffJobRow[];
        pending_by_step?: Record<string, number>;
      };
      const nextJobs = d.jobs || [];
      setJobs(nextJobs);
      setPendingByStep(d.pending_by_step || {});
      if (keepSelectedId) {
        const found = nextJobs.find((j) => j.id === keepSelectedId);
        if (found) {
          setSelectedId(found.id);
          setPastedOutput(found.pasted_output || "");
          setValidationErrors(found.validation_errors_json || []);
        }
      }
    }
  }, []);

  // Load latest CLI run whenever selected job changes
  useEffect(() => {
    if (!selected?.id) {
      setActiveRun(null);
      return;
    }
    let cancelled = false;
    fetch(`/api/admin/handoff/jobs/${selected.id}/cli-runs`, {
      cache: "no-store",
    })
      .then((r) => (r.ok ? r.json() : null))
      .then((d: { runs?: CLIRunRow[] } | null) => {
        if (!cancelled) {
          setActiveRun(d?.runs?.[0] || null);
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [selected?.id]);

  // Poll active CLI run every 2s until it finishes, then auto-refresh Handoff job!
  useEffect(() => {
    if (
      !activeRun ||
      (activeRun.status !== "queued" &&
        activeRun.status !== "running" &&
        activeRun.status !== "importing")
    ) {
      return;
    }
    const timer = setInterval(async () => {
      const res = await fetch(`/api/admin/cli/runs/${activeRun.id}`, {
        cache: "no-store",
      });
      if (!res.ok) return;
      const d = (await res.json()) as { run?: CLIRunRow };
      if (!d.run) return;
      setActiveRun(d.run);
      if (d.run.status === "completed") {
        setNotice(
          `CLI (${d.run.provider_id}) đã chạy xong và tự động nhập kết quả vào hệ thống!`
        );
        await refreshJobs(d.run.handoff_job_id);
      } else if (d.run.status === "needs_attention") {
        setError(
          `⚠️ AI báo thiếu dữ liệu: ${d.run.error_message || "Cần admin bổ sung thông tin."}`
        );
        await refreshJobs(d.run.handoff_job_id);
      } else if (d.run.status === "failed") {
        setError(d.run.error_message || "Tiến trình CLI gặp lỗi");
      }
    }, 2000);
    return () => clearInterval(timer);
  }, [activeRun, refreshJobs]);

  async function handleRunWithCLI() {
    if (!selected) return;
    setError(null);
    setNotice(null);
    setStartingCLI(true);
    try {
      const res = await fetch(`/api/admin/handoff/jobs/${selected.id}/run-cli`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          provider_id: selectedProviderId,
          model: cliModelOverride.trim(),
        }),
      });
      const d = (await res.json().catch(() => ({}))) as {
        error?: string;
        run?: CLIRunRow;
      };
      if (!res.ok || !d.run) {
        setError(d.error || "Không thể khởi chạy CLI");
        return;
      }
      setActiveRun(d.run);
      setNotice(
        `Đã khởi chạy ${d.run.command_summary}. Hệ thống sẽ tự động kiểm tra và nhập kết quả ngay khi AI hoàn tất.`
      );
    } finally {
      setStartingCLI(false);
    }
  }

  async function handleCancelCLIRun() {
    if (!activeRun) return;
    const res = await fetch(`/api/admin/cli/runs/${activeRun.id}/cancel`, {
      method: "POST",
    });
    const d = (await res.json().catch(() => ({}))) as { run?: CLIRunRow };
    if (d.run) setActiveRun(d.run);
  }

  function selectJob(j: HandoffJobRow) {
    setSelectedId(j.id);
    setPastedOutput(j.pasted_output || "");
    setValidationErrors(j.validation_errors_json || []);
    setCopied(false);
    setNotice(null);
    setError(null);
  }

  async function copyPromptPack() {
    if (!selected) return;
    try {
      await navigator.clipboard.writeText(selected.prompt_pack_markdown);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      setError("Không thể truy cập clipboard — hãy dùng nút Tải xuống .md");
    }
  }

  async function handleCreatePack() {
    setError(null);
    setNotice(null);
    const isBatchStep =
      createStep === "query_mapping" || createStep === "scoring_classifiers";
    const entityIds = isBatchStep
      ? selectedTopicIDs
      : singleEntityID
        ? [singleEntityID]
        : [];
    if (entityIds.length === 0) {
      setError("Vui lòng chọn ít nhất 1 chủ đề hoặc bài viết.");
      return;
    }
    setCreating(true);
    try {
      const res = await fetch("/api/admin/handoff/jobs", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ step: createStep, entity_ids: entityIds }),
      });
      const d = (await res.json().catch(() => ({}))) as {
        error?: string;
        job?: HandoffJobRow;
      };
      if (!res.ok || !d.job) {
        setError(d.error || "Không thể tạo Prompt Pack");
        return;
      }
      setSelectedTopicIDs([]);
      await refreshJobs(d.job.id);
      setStepFilter("");
      setNotice(
        `Đã tạo Prompt Pack (${d.job.step}, ${d.job.item_count} mục, Job ID: ${d.job.id.slice(0, 8)}).`
      );
    } finally {
      setCreating(false);
    }
  }

  async function handleImport() {
    if (!selected) return;
    setError(null);
    setNotice(null);
    setValidationErrors([]);
    setImporting(true);
    try {
      const res = await fetch(`/api/admin/handoff/jobs/${selected.id}/import`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ pasted_output: pastedOutput }),
      });
      const d = (await res.json().catch(() => ({}))) as {
        error?: string;
        validation_errors?: string[];
        summary?: Record<string, unknown>;
      };
      if (!res.ok) {
        setError(d.error || "Kiểm tra dữ liệu thất bại");
        setValidationErrors(d.validation_errors || []);
        await refreshJobs(selected.id);
        return;
      }
      await refreshJobs(selected.id);
      setNotice(
        `Đã xác thực và nhập kết quả thành công (${selected.step}). Dữ liệu đã được chuyển vào bước tiếp theo trong pipeline.`
      );
    } finally {
      setImporting(false);
    }
  }

  async function handleCancel() {
    if (!selected) return;
    await fetch(`/api/admin/handoff/jobs/${selected.id}/cancel`, {
      method: "POST",
    });
    await refreshJobs(selected.id);
    setNotice("Đã hủy handoff job.");
  }

  const isBatchCreate =
    createStep === "query_mapping" || createStep === "scoring_classifiers";
  const approvedTopics = topics.filter((t) => t.status === "approved");
  const eligibleTopicsForCreate =
    createStep === "research" || createStep === "draft"
      ? approvedTopics
      : topics.filter((t) => t.status !== "rejected" && t.status !== "merged");

  return (
    <>
      <header className="bg-light-surface-card border-b border-light-admin-border px-gutter-lg h-16 flex items-center justify-between gap-4">
        <div>
          <h1 className="font-headline text-xl font-semibold">
            Hàng đợi Handoff LLM (Zero API Key)
          </h1>
        </div>
        <div className="flex items-center gap-3 text-xs">
          <Link
            href="/admin/cli"
            className="px-2.5 py-1 rounded border border-light-admin-border hover:border-primary font-medium"
          >
            AI CLI &amp; Đăng nhập →
          </Link>
          <Link
            href="/admin/costs"
            className="text-primary hover:underline font-medium"
          >
            Chế độ Handoff / API →
          </Link>
        </div>
      </header>

      <main className="flex-1 p-gutter-lg flex flex-col gap-gutter-lg">
        <WorkflowGuideStrip />

        {/* Mode explanation */}
        <div className="rounded-lg border border-primary-border bg-primary-container px-4 py-2.5 text-xs text-on-primary-container leading-relaxed">
          <strong>Mẹo dễ hiểu:</strong> Bạn <strong>không cần</strong> làm cả 5 bước ở đây! Bước 1 (dịch tên) và Bước 2 (chấm điểm) chỉ là{" "}
          <strong>tùy chọn</strong> khi lọc hàng loạt câu hỏi tiếng Anh. Để viết 1 bài nhanh nhất, chỉ cần đi thẳng từ{" "}
          <Link href="/admin/topics" className="underline font-semibold">
            1. Chủ đề &amp; SEO
          </Link>{" "}
          →{" "}
          <Link href="/admin/research" className="underline font-semibold">
            2. Báo cáo nghiên cứu
          </Link>{" "}
          →{" "}
          <Link href="/admin/articles" className="underline font-semibold">
            3. Bài viết &amp; Duyệt
          </Link>{" "}
          và nhấn chạy AI CLI ngay trên từng màn hình.
        </div>

        {/* Grouped by step summary cards */}
        <section className="grid grid-cols-2 md:grid-cols-5 gap-3">
          {STEP_META.map((s) => {
            const count = pendingByStep[s.key] || 0;
            const mode = initialStepModes[s.key] || "handoff";
            const active = stepFilter === s.key;
            return (
              <button
                key={s.key}
                type="button"
                onClick={() => setStepFilter(active ? "" : s.key)}
                className={`text-left rounded-lg border p-3 transition-colors flex flex-col gap-1 ${
                  active
                    ? "border-primary bg-primary-container"
                    : "border-light-admin-border bg-light-surface-card hover:border-primary"
                }`}
              >
                <div className="flex items-center justify-between gap-1 text-[11px]">
                  <span className="font-code uppercase px-1.5 py-0.5 rounded bg-light-admin-surface border border-light-admin-border">
                    {mode}
                  </span>
                  <span className="font-code font-bold text-primary">
                    {count} chờ
                  </span>
                </div>
                <span className="text-xs font-semibold">{s.label}</span>
                <span className="text-[11px] text-light-admin-on-surface-variant">
                  {s.formatLabel}
                </span>
              </button>
            );
          })}
        </section>

        {notice && (
          <div className="rounded border border-primary-border bg-primary-container px-4 py-2 text-xs text-on-primary-container">
            {notice}
          </div>
        )}
        {error && (
          <div className="rounded border border-danger bg-danger-container px-4 py-2 text-xs text-on-danger-container flex flex-col gap-1">
            <strong>{error}</strong>
            {validationErrors.length > 0 && (
              <ul className="list-disc pl-5">
                {validationErrors.map((e, idx) => (
                  <li key={idx}>{e}</li>
                ))}
              </ul>
            )}
          </div>
        )}

        {/* Batch / Single Prompt Pack Creator */}
        <section className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="font-headline text-sm font-semibold">
              Tạo Prompt Pack mới (hỗ trợ gộp tối đa 20 mục cho bước ánh xạ &amp; chấm điểm)
            </h2>
            <div className="flex items-center gap-2 text-xs">
              <select
                value={createStep}
                onChange={(e) => {
                  setCreateStep(e.target.value as HandoffStep);
                  setSelectedTopicIDs([]);
                  setSingleEntityID("");
                }}
                className="rounded border border-light-admin-border px-2.5 py-1.5"
              >
                {STEP_META.map((s) => (
                  <option key={s.key} value={s.key}>
                    {s.label}
                  </option>
                ))}
              </select>
              {isBatchCreate && eligibleTopicsForCreate.length > 0 && (
                <button
                  type="button"
                  onClick={() =>
                    setSelectedTopicIDs(
                      eligibleTopicsForCreate.slice(0, 20).map((t) => t.id)
                    )
                  }
                  className="px-2.5 py-1.5 rounded border border-light-admin-border hover:border-primary"
                >
                  Chọn nhanh{" "}
                  {Math.min(20, eligibleTopicsForCreate.length)} mục
                </button>
              )}
              <button
                type="button"
                disabled={creating}
                onClick={handleCreatePack}
                className="px-3 py-1.5 rounded bg-primary text-on-primary font-semibold disabled:opacity-50"
              >
                {creating ? "Đang tạo..." : "Tạo Prompt Pack"}
              </button>
            </div>
          </div>

          {isBatchCreate ? (
            <div className="max-h-36 overflow-y-auto border border-light-admin-border rounded divide-y divide-light-admin-border text-xs">
              {eligibleTopicsForCreate.length === 0 ? (
                <p className="p-3 text-light-admin-on-surface-variant">
                  Chưa có chủ đề nào phù hợp. Thêm chủ đề tại mục Nguồn dữ liệu.
                </p>
              ) : (
                eligibleTopicsForCreate.map((t) => {
                  const checked = selectedTopicIDs.includes(t.id);
                  return (
                    <label
                      key={t.id}
                      className="flex items-center justify-between gap-2 px-3 py-1.5 cursor-pointer hover:bg-light-admin-surface"
                    >
                      <span className="flex items-center gap-2 truncate">
                        <input
                          type="checkbox"
                          checked={checked}
                          onChange={(e) => {
                            if (e.target.checked) {
                              if (selectedTopicIDs.length < 20) {
                                setSelectedTopicIDs((prev) => [...prev, t.id]);
                              }
                            } else {
                              setSelectedTopicIDs((prev) =>
                                prev.filter((id) => id !== t.id)
                              );
                            }
                          }}
                        />
                        <span className="truncate">{t.label}</span>
                      </span>
                      <span className="font-code text-[11px] text-light-admin-on-surface-variant shrink-0">
                        {t.cluster_name} · {t.status}
                      </span>
                    </label>
                  );
                })
              )}
            </div>
          ) : createStep === "qa" ? (
            <select
              value={singleEntityID}
              onChange={(e) => setSingleEntityID(e.target.value)}
              className="rounded border border-light-admin-border px-3 py-2 text-xs"
            >
              <option value="">-- Chọn bài viết cần QA --</option>
              {articles.map((a) => (
                <option key={a.id} value={a.id}>
                  [{a.cluster_name}] {a.title} ({a.status})
                </option>
              ))}
            </select>
          ) : (
            <select
              value={singleEntityID}
              onChange={(e) => setSingleEntityID(e.target.value)}
              className="rounded border border-light-admin-border px-3 py-2 text-xs"
            >
              <option value="">
                -- Chọn chủ đề đã duyệt (approved) --
              </option>
              {eligibleTopicsForCreate.map((t) => (
                <option key={t.id} value={t.id}>
                  [{t.cluster_name}] {t.label}
                </option>
              ))}
            </select>
          )}
        </section>

        {/* Queue + Workspace */}
        <section className="grid grid-cols-12 gap-gutter-lg items-start">
          {/* Left: Queue grouped/filtered by step */}
          <div className="col-span-12 lg:col-span-4 bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
            <div className="px-3 py-2 bg-light-admin-surface border-b border-light-admin-border flex items-center justify-between text-xs">
              <span className="font-semibold">
                Hàng đợi ({visibleJobs.length})
                {stepFilter ? ` · ${stepFilter}` : ""}
              </span>
              {stepFilter && (
                <button
                  type="button"
                  onClick={() => setStepFilter("")}
                  className="text-primary hover:underline"
                >
                  Xem tất cả
                </button>
              )}
            </div>
            {visibleJobs.length === 0 ? (
              <p className="p-4 text-xs text-light-admin-on-surface-variant">
                Chưa có handoff job nào. Hãy tạo Prompt Pack ở khung trên.
              </p>
            ) : (
              <ul className="divide-y divide-light-admin-border">
                {visibleJobs.map((j) => (
                  <li
                    key={j.id}
                    onClick={() => selectJob(j)}
                    className={`p-3 cursor-pointer text-xs flex flex-col gap-1 ${
                      selected?.id === j.id
                        ? "bg-primary-container"
                        : "hover:bg-light-admin-surface"
                    }`}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-code font-semibold">{j.step}</span>
                      <span
                        className={`px-2 py-0.5 rounded-full font-code text-[10px] font-semibold ${
                          j.status === "pending"
                            ? "bg-amber-container text-on-amber-container"
                            : j.status === "imported"
                              ? "bg-success-container text-on-success-container"
                              : "bg-light-admin-surface text-light-admin-on-surface-variant"
                        }`}
                      >
                        {j.status}
                      </span>
                    </div>
                    <div className="flex items-center justify-between text-[11px] text-light-admin-on-surface-variant font-code">
                      <span>
                        ID: {j.id.slice(0, 8)} · {j.item_count} mục
                      </span>
                      <span>
                        {new Date(j.created_at).toLocaleTimeString("vi-VN")}
                      </span>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </div>

          {/* Right: Prompt Pack + Paste & Validate */}
          <div className="col-span-12 lg:col-span-8 bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-4">
            {!selected ? (
              <p className="text-xs text-light-admin-on-surface-variant">
                Chọn một handoff job bên trái để sao chép Prompt Pack hoặc dán
                kết quả.
              </p>
            ) : (
              <>
                <div className="flex flex-wrap items-center justify-between gap-2 border-b border-light-admin-border pb-3">
                  <div className="flex flex-col gap-0.5">
                    <div className="flex items-center gap-2 text-xs">
                      <span className="font-code font-bold uppercase text-primary">
                        {selected.step}
                      </span>
                      <span className="font-code text-light-admin-on-surface-variant">
                        Job ID: {selected.id}
                      </span>
                    </div>
                    <span className="text-[11px] text-light-admin-on-surface-variant">
                      Định dạng yêu cầu:{" "}
                      <code className="font-code">
                        {selected.expected_format}
                      </code>{" "}
                      · Số mục: {selected.item_count}
                      {selected.allowed_source_urls?.length > 0 &&
                        ` · ${selected.allowed_source_urls.length} URL nguồn được phép trích dẫn`}
                    </span>
                  </div>

                  <div className="flex flex-wrap items-center gap-2 text-xs">
                    <button
                      type="button"
                      onClick={copyPromptPack}
                      className="px-3 py-1.5 rounded bg-primary text-on-primary font-semibold"
                    >
                      {copied ? "Đã chép Prompt Pack" : "Sao chép Prompt Pack"}
                    </button>
                    <a
                      href={`/api/admin/handoff/jobs/${selected.id}/download`}
                      className="px-3 py-1.5 rounded border border-primary text-primary font-medium"
                    >
                      Tải xuống .md
                    </a>
                    {selected.status === "pending" && (
                      <button
                        type="button"
                        onClick={handleCancel}
                        className="px-2.5 py-1.5 rounded border border-light-admin-border text-light-admin-on-surface-variant hover:border-danger hover:text-danger"
                      >
                        Hủy
                      </button>
                    )}
                  </div>
                </div>

                {selected.status === "imported" && (() => {
                  const meta = STEP_META.find((m) => m.key === selected.step);
                  if (!meta) return null;
                  return (
                    <div className="rounded-lg border border-success bg-success-container px-4 py-3 text-xs text-on-success-container flex flex-wrap items-center justify-between gap-3">
                      <div>
                        <div className="font-semibold">
                          ✓ Bước «{meta.label}» đã hoàn tất và lưu vào hệ thống!
                        </div>
                        <div className="text-[11px] opacity-90 mt-0.5">
                          Nhấn nút bên phải để chuyển thẳng sang màn hình tiếp theo.
                        </div>
                      </div>
                      <Link
                        href={meta.nextHref}
                        className="px-3.5 py-2 rounded bg-success text-on-success font-semibold shrink-0"
                      >
                        {meta.nextLabel} →
                      </Link>
                    </div>
                  );
                })()}

                {/* 1-Click AI CLI Runner (auto-triggers import on completion) */}
                <div className="rounded-lg border border-light-admin-border bg-light-admin-surface p-3 flex flex-col gap-2.5 text-xs">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <span className="font-semibold">
                        Chạy 1-click bằng AI CLI (tự động nhập kết quả khi xong)
                      </span>
                      <span className="ml-2 text-[11px] text-light-admin-on-surface-variant">
                        {runnableProviders.filter((p) => p.authenticated).length}{" "}
                        CLI đã đăng nhập
                      </span>
                    </div>
                    <Link
                      href="/admin/cli"
                      className="text-primary hover:underline font-medium"
                    >
                      Quản lý &amp; Đăng nhập CLI →
                    </Link>
                  </div>

                  {selected.status === "pending" && (
                    <div className="flex flex-wrap items-center gap-2">
                      <select
                        value={selectedProviderId}
                        onChange={(e) => setSelectedProviderId(e.target.value)}
                        className="rounded border border-light-admin-border bg-light-surface-card px-2.5 py-1.5 text-xs"
                      >
                        {cliProviders.map((p) => (
                          <option
                            key={p.id}
                            value={p.id}
                            disabled={!p.installed || !p.enabled}
                          >
                            {p.display_name}
                            {!p.installed
                              ? " (Chưa cài)"
                              : p.authenticated
                                ? " ✓ Đã đăng nhập"
                                : " (Chưa đăng nhập)"}
                          </option>
                        ))}
                      </select>
                      <input
                        type="text"
                        value={cliModelOverride}
                        onChange={(e) => setCliModelOverride(e.target.value)}
                        placeholder="Model tùy chọn (để trống = mặc định)"
                        className="rounded border border-light-admin-border bg-light-surface-card px-2.5 py-1.5 font-code text-xs w-56"
                      />
                      <button
                        type="button"
                        disabled={
                          startingCLI ||
                          runnableProviders.length === 0 ||
                          activeRun?.status === "queued" ||
                          activeRun?.status === "running" ||
                          activeRun?.status === "importing"
                        }
                        onClick={handleRunWithCLI}
                        className="px-3.5 py-1.5 rounded bg-primary text-on-primary font-semibold disabled:opacity-40"
                      >
                        {startingCLI
                          ? "Đang gửi..."
                          : activeRun?.status === "running" ||
                              activeRun?.status === "queued" ||
                              activeRun?.status === "importing"
                            ? "CLI đang chạy..."
                            : "Chạy bằng CLI"}
                      </button>
                      {(activeRun?.status === "queued" ||
                        activeRun?.status === "running") && (
                        <button
                          type="button"
                          onClick={handleCancelCLIRun}
                          className="px-2.5 py-1.5 rounded border border-danger text-danger font-medium"
                        >
                          Hủy chạy
                        </button>
                      )}
                    </div>
                  )}

                  {activeRun && (
                    <div className="flex flex-col gap-1.5 border-t border-light-admin-border pt-2">
                      <div className="flex flex-wrap items-center justify-between gap-2 text-[11px]">
                        <span className="font-code font-semibold">
                          {activeRun.command_summary} · trạng thái:{" "}
                          <span
                            className={
                              activeRun.status === "completed"
                                ? "text-success"
                                : activeRun.status === "failed" ||
                                    activeRun.status === "canceled"
                                  ? "text-danger"
                                  : "text-primary"
                            }
                          >
                            {activeRun.status}
                          </span>
                        </span>
                        {activeRun.status === "failed" &&
                          activeRun.raw_output && (
                            <button
                              type="button"
                              onClick={() =>
                                setPastedOutput(activeRun.raw_output)
                              }
                              className="text-primary hover:underline font-medium"
                            >
                              Đưa output vào ô dán bên dưới ↓
                            </button>
                          )}
                      </div>
                      <pre className="max-h-40 overflow-auto rounded bg-[#141414] text-[#F3F1EC] p-2.5 font-code text-[11px] whitespace-pre-wrap">
                        {activeRun.log_output || "Đang chờ phản hồi từ CLI..."}
                      </pre>
                    </div>
                  )}
                </div>

                {/* Prompt Pack Preview */}
                <details open className="text-xs">
                  <summary className="cursor-pointer font-semibold mb-2">
                    Nội dung Prompt Pack (tự chứa đầy đủ hướng dẫn, schema &amp;
                    nguồn đã tải)
                  </summary>
                  <pre className="max-h-72 overflow-auto rounded border border-light-admin-border bg-light-admin-surface p-3 font-code text-[11px] whitespace-pre-wrap">
                    {selected.prompt_pack_markdown}
                  </pre>
                </details>

                {/* Paste Result & Validate */}
                <div className="flex flex-col gap-2 border-t border-light-admin-border pt-3">
                  <div className="flex items-center justify-between text-xs">
                    <span className="font-semibold">
                      Dán kết quả từ Claude / ChatGPT / Gemini / Claude Code /
                      Codex
                    </span>
                    <span className="font-code text-[11px] text-light-admin-on-surface-variant">
                      {selected.expected_format === "markdown_frontmatter"
                        ? "Yêu cầu: YAML front-matter + Markdown + bảng ## Claims-to-Sources"
                        : "Yêu cầu: JSON khớp đúng job_id & schema"}
                    </span>
                  </div>
                  <textarea
                    rows={11}
                    value={pastedOutput}
                    onChange={(e) => setPastedOutput(e.target.value)}
                    placeholder={
                      selected.expected_format === "markdown_frontmatter"
                        ? "---\njob_id: ...\n...\n---\n\n## 1. ...\n\n## Claims-to-Sources\n| Claim | Source URL |\n|---|---|"
                        : `{\n  "job_id": "${selected.id}",\n  ...\n}`
                    }
                    className="rounded border border-light-admin-border p-3 font-code text-xs"
                  />
                  <div className="flex items-center justify-between gap-3">
                    <span className="text-[11px] text-light-admin-on-surface-variant">
                      Hệ thống tự động kiểm tra schema, khớp <code>job_id</code>{" "}
                      và chặn mọi URL không nằm trong nguồn nghiên cứu của job.
                    </span>
                    <button
                      type="button"
                      disabled={importing || selected.status === "cancelled"}
                      onClick={handleImport}
                      className="px-4 py-2 rounded bg-success text-on-success text-xs font-semibold disabled:opacity-50 shrink-0"
                    >
                      {importing
                        ? "Đang kiểm tra..."
                        : "Xác thực & Nhập kết quả"}
                    </button>
                  </div>
                </div>
              </>
            )}
          </div>
        </section>
      </main>
    </>
  );
}
