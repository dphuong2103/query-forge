"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import SafeMarkdown from "@/components/SafeMarkdown";
import ArticleMediaPanel from "@/components/ArticleMediaPanel";
import WorkflowGuideStrip from "@/components/WorkflowGuideStrip";
import InlineCLIRunner, {
  type InlineCLIRunRow,
} from "@/components/InlineCLIRunner";

export interface InternalLinkSuggestion {
  title: string;
  href: string;
  anchor?: string;
}

export interface ClaimEntryRecord {
  id: string;
  claim: string;
  source_url: string;
  quote: string;
  category?: string;
  importance?: number;
  verified: boolean;
  match_method?: string;
  fetch_status?: number;
  error?: string;
  resolution?: string;
}

export interface QAFlagRecord {
  id: string;
  type: string;
  severity: string;
  term?: string;
  claim?: string;
  source_url?: string;
  quote?: string;
  quote_verified?: boolean;
  message: string;
  suggested_fix?: string;
  resolved: boolean;
  resolution_note?: string;
}

export interface HumanClaimCheckRecord {
  claim_id: string;
  claim: string;
  source_url: string;
  quote: string;
  checked: boolean;
}

export interface ArticleRow {
  id: string;
  cluster_slug: string;
  cluster_name: string;
  slug: string;
  title: string;
  meta_title: string;
  meta_description: string;
  direct_answer: string;
  scope_limitations: string;
  body_markdown: string;
  references_json: Array<{ title: string; url: string; accessed_at: string }>;
  internal_links_json?: InternalLinkSuggestion[];
  tags?: string[];
  status: string;
  index_status?: "noindex" | "index" | string;
  draft_provider?: string;
  draft_model?: string;
  qa_provider?: string;
  qa_model?: string;
  claim_map_json?: ClaimEntryRecord[];
  top_claims?: ClaimEntryRecord[];
  qa_flags_json?: QAFlagRecord[];
  unresolved_blocking_flags?: number;
  human_claim_checks_json?: HumanClaimCheckRecord[];
  revision_count: number;
  human_checklist_json: {
    sources_verified: boolean;
    no_fake_testing: boolean;
    natural_vietnamese: boolean;
    scope_verified: boolean;
  };
  reviewer_minutes: number;
  reviewer_name: string;
  scheduled_for?: string | null;
  updated_at: string;
}

export interface ErrorReportRow {
  id: string;
  article_id: string;
  article_title: string;
  article_slug: string;
  cluster_slug: string;
  reporter_note: string;
  status: "open" | "resolved";
  created_at: string;
}

interface QAReviewRecord {
  id: string;
  revision_number: number;
  passed: boolean;
  quality_score: number;
  findings_json: string[];
  revision_request: string;
}

interface ArticleVersionRecord {
  id: string;
  version_number: number;
  change_note: string;
  publisher_name?: string;
  published_at: string;
}

function defaultScheduleInput(): string {
  const d = new Date(Date.now() + 2 * 60 * 60 * 1000);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export default function ArticlesClient({
  initialArticles,
  initialReports = [],
  initialSelectedId = null,
}: {
  initialArticles: ArticleRow[];
  initialReports?: ErrorReportRow[];
  initialSelectedId?: string | null;
}) {
  const initialArticle =
    (initialSelectedId
      ? initialArticles.find((a) => a.id === initialSelectedId)
      : null) ||
    initialArticles[0] ||
    null;
  const [articles, setArticles] = useState<ArticleRow[]>(initialArticles);
  const [reports, setReports] = useState<ErrorReportRow[]>(initialReports);
  const [selectedId, setSelectedId] = useState<string | null>(
    initialArticle?.id || null
  );
  const [editorTab, setEditorTab] = useState<"edit" | "preview">("preview");
  const [qaReviews, setQAReviews] = useState<QAReviewRecord[]>([]);
  const [versions, setVersions] = useState<ArticleVersionRecord[]>([]);
  const [claimChecks, setClaimChecks] = useState<Record<string, boolean>>({});
  const [fullQARun, setFullQARun] = useState<InlineCLIRunRow | null>(null);
  const [startingFullQA, setStartingFullQA] = useState(false);
  const [title, setTitle] = useState(initialArticle?.title || "");
  const [slug, setSlug] = useState(initialArticle?.slug || "");
  const [tagsInput, setTagsInput] = useState(
    (initialArticle?.tags || []).join(", ")
  );
  const [directAnswer, setDirectAnswer] = useState(
    initialArticle?.direct_answer || ""
  );
  const [scopeLimitations, setScopeLimitations] = useState(
    initialArticle?.scope_limitations || ""
  );
  const [bodyMarkdown, setBodyMarkdown] = useState(
    initialArticle?.body_markdown || ""
  );
  const [pendingPasteImage, setPendingPasteImage] = useState<File | null>(null);
  const markdownTextareaRef = useRef<HTMLTextAreaElement | null>(null);

  const insertMarkdownAtCursor = useCallback((snippet: string) => {
    const el = markdownTextareaRef.current;
    setBodyMarkdown((prev) => {
      if (!el) {
        return prev ? `${prev}\n\n${snippet}\n` : `${snippet}\n`;
      }
      const start = el.selectionStart ?? prev.length;
      const end = el.selectionEnd ?? prev.length;
      const before = prev.slice(0, start);
      const after = prev.slice(end);
      const prefix =
        before.length > 0 && !before.endsWith("\n\n")
          ? before.endsWith("\n")
            ? "\n"
            : "\n\n"
          : "";
      const suffix =
        after.length > 0 && !after.startsWith("\n\n")
          ? after.startsWith("\n")
            ? "\n"
            : "\n\n"
          : "\n";
      const next = `${before}${prefix}${snippet}${suffix}${after}`;
      const cursorPos =
        before.length + prefix.length + snippet.length + suffix.length;
      requestAnimationFrame(() => {
        el.focus();
        el.setSelectionRange(cursorPos, cursorPos);
      });
      return next;
    });
  }, []);
  const [reviewerMinutes, setReviewerMinutes] = useState(
    initialArticle?.reviewer_minutes || 15
  );
  const [scheduledFor, setScheduledFor] = useState(defaultScheduleInput());
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [qaJobId, setQaJobId] = useState<string | null>(null);
  const [qaRun, setQaRun] = useState<InlineCLIRunRow | null>(null);
  const [generatingDiagram, setGeneratingDiagram] = useState(false);

  // In-article AI revision loop state
  const [revInstruction, setRevInstruction] = useState("");
  const [revAllowWeb, setRevAllowWeb] = useState(true);
  const [revRun, setRevRun] = useState<InlineCLIRunRow | null>(null);
  const [startingRev, setStartingRev] = useState(false);

  const selected = articles.find((a) => a.id === selectedId) || null;

  async function loadDetail(articleId: string) {
    const res = await fetch(`/api/admin/articles/${articleId}`, {
      cache: "no-store",
    });
    if (res.ok) {
      const detail = (await res.json()) as {
        qa_reviews?: QAReviewRecord[];
        versions?: ArticleVersionRecord[];
      };
      setQAReviews(detail.qa_reviews || []);
      setVersions(detail.versions || []);
    }
  }

  useEffect(() => {
    if (selectedId) {
      void loadDetail(selectedId);
    }
  }, [selectedId]);

  const syncArticleIntoEditor = useCallback(async (articleId: string) => {
    const res = await fetch("/api/admin/articles", { cache: "no-store" });
    if (res.ok) {
      const data = (await res.json()) as { articles: ArticleRow[] };
      const list = data.articles || [];
      setArticles(list);
      const updated = list.find((a) => a.id === articleId);
      if (updated) {
        setTitle(updated.title);
        setSlug(updated.slug);
        setTagsInput((updated.tags || []).join(", "));
        setDirectAnswer(updated.direct_answer);
        setScopeLimitations(updated.scope_limitations);
        setBodyMarkdown(updated.body_markdown);
      }
    }
    await loadDetail(articleId);
  }, []);

  // Initialize 3-claim checkboxes from saved human_claim_checks_json whenever selected article changes
  useEffect(() => {
    if (!selected) {
      setClaimChecks({});
      return;
    }
    const next: Record<string, boolean> = {};
    for (const hc of selected.human_claim_checks_json || []) {
      if (hc.claim_id) next[hc.claim_id] = Boolean(hc.checked);
    }
    setClaimChecks(next);
  }, [selected?.id, selected?.human_claim_checks_json]);

  // Poll active Full Cross-Vendor QA run every 2s until done
  useEffect(() => {
    if (
      !fullQARun ||
      (fullQARun.status !== "queued" &&
        fullQARun.status !== "running" &&
        fullQARun.status !== "importing")
    ) {
      return;
    }
    const timer = setInterval(async () => {
      const res = await fetch(`/api/admin/cli/runs/${fullQARun.id}`, {
        cache: "no-store",
      });
      if (!res.ok) return;
      const d = (await res.json()) as { run?: InlineCLIRunRow };
      if (!d.run) return;
      setFullQARun(d.run);
      if (d.run.status === "completed" && selectedId) {
        setNotice(
          "✓ Đã chạy xong QA nâng cao (chéo hãng + so khớp quote nguyên văn + kiểm tra khuyến nghị nguồn)."
        );
        await syncArticleIntoEditor(selectedId);
      } else if (d.run.status === "failed") {
        setError(d.run.error_message || "QA nâng cao gặp lỗi");
      }
    }, 2000);
    return () => clearInterval(timer);
  }, [fullQARun, selectedId, syncArticleIntoEditor]);

  async function handleRunFullQA() {
    if (!selected) return;
    setError(null);
    setNotice(null);
    setStartingFullQA(true);
    try {
      const res = await fetch(`/api/admin/articles/${selected.id}/run-full-qa`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({}),
      });
      const d = (await res.json().catch(() => ({}))) as {
        error?: string;
        run?: InlineCLIRunRow;
      };
      if (!res.ok || !d.run) {
        setError(d.error || "Không thể khởi chạy QA nâng cao");
        return;
      }
      setFullQARun(d.run);
    } finally {
      setStartingFullQA(false);
    }
  }

  async function handleToggleFlagResolved(flagId: string, resolved: boolean) {
    if (!selected) return;
    setError(null);
    const res = await fetch(
      `/api/admin/articles/${selected.id}/qa-flags/${encodeURIComponent(flagId)}`,
      {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          resolved,
          resolution_note: resolved ? "Biên tập viên đã xử lý / gỡ bỏ" : "",
        }),
      }
    );
    if (!res.ok) {
      setError("Không thể cập nhật cờ QA");
      return;
    }
    await refreshList();
  }

  // Poll active AI article revision run every 2s until done
  useEffect(() => {
    if (
      !revRun ||
      (revRun.status !== "queued" &&
        revRun.status !== "running" &&
        revRun.status !== "importing")
    ) {
      return;
    }
    const timer = setInterval(async () => {
      const res = await fetch(`/api/admin/cli/runs/${revRun.id}`, {
        cache: "no-store",
      });
      if (!res.ok) return;
      const d = (await res.json()) as { run?: InlineCLIRunRow };
      if (!d.run) return;
      setRevRun(d.run);
      if (d.run.status === "completed" && selectedId) {
        setNotice(
          "✓ AI đã cập nhật xong bài viết theo góp ý của bạn! Hãy xem lại bên dưới, sửa tiếp hoặc tick 4 mục để Duyệt."
        );
        setRevInstruction("");
        await syncArticleIntoEditor(selectedId);
      } else if (d.run.status === "failed") {
        setError(d.run.error_message || "AI sửa bài gặp lỗi");
      }
    }, 2000);
    return () => clearInterval(timer);
  }, [revRun, selectedId, syncArticleIntoEditor]);

  async function handleRequestAIRevision() {
    if (!selected || !revInstruction.trim()) return;
    setError(null);
    setNotice(null);
    setStartingRev(true);
    try {
      const res = await fetch(`/api/admin/articles/${selected.id}/revise-ai`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          instruction: revInstruction.trim(),
          allow_web_search: revAllowWeb,
        }),
      });
      const d = (await res.json().catch(() => ({}))) as {
        error?: string;
        run?: InlineCLIRunRow;
      };
      if (!res.ok || !d.run) {
        setError(d.error || "Không thể gửi yêu cầu sửa bài cho AI");
        return;
      }
      setRevRun(d.run);
    } finally {
      setStartingRev(false);
    }
  }

  async function selectArticle(a: ArticleRow) {
    setSelectedId(a.id);
    setTitle(a.title);
    setSlug(a.slug);
    setTagsInput((a.tags || []).join(", "));
    setDirectAnswer(a.direct_answer);
    setScopeLimitations(a.scope_limitations);
    setBodyMarkdown(a.body_markdown);
    setReviewerMinutes(a.reviewer_minutes || 15);
    setRevRun(null);
    setFullQARun(null);
    setNotice(null);
    setError(null);
    await loadDetail(a.id);
  }

  async function refreshList() {
    const res = await fetch("/api/admin/articles", { cache: "no-store" });
    if (res.ok) {
      const data = (await res.json()) as { articles: ArticleRow[] };
      setArticles(data.articles || []);
    }
    if (selectedId) {
      await loadDetail(selectedId);
    }
  }

  async function refreshReports() {
    const res = await fetch("/api/admin/error-reports", { cache: "no-store" });
    if (res.ok) {
      const data = (await res.json()) as { reports: ErrorReportRow[] };
      setReports(data.reports || []);
    }
  }

  async function saveDraft() {
    if (!selected) return;
    setError(null);
    setNotice(null);
    const parsedTags = tagsInput
      .split(",")
      .map((t) => t.trim().toLowerCase())
      .filter(Boolean);
    const res = await fetch(`/api/admin/articles/${selected.id}`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        slug,
        title,
        direct_answer: directAnswer,
        scope_limitations: scopeLimitations,
        body_markdown: bodyMarkdown,
        tags: parsedTags,
      }),
    });
    if (!res.ok) {
      const d = (await res.json().catch(() => ({}))) as { error?: string };
      setError(d.error || "Lưu bài viết thất bại");
      return;
    }
    await fetch(`/api/admin/articles/${selected.id}/qa`, { method: "POST" });
    await refreshList();
    setNotice("Đã lưu nội dung, thẻ bài viết và chạy lại kiểm tra QA định lượng.");
  }

  async function approveArticle() {
    if (!selected) return;
    setError(null);
    setNotice(null);
    const claimChecksPayload: HumanClaimCheckRecord[] = topThreeClaims.map((c) => ({
      claim_id: c.id,
      claim: c.claim,
      source_url: c.source_url,
      quote: c.quote,
      checked: Boolean(claimChecks[c.id]),
    }));
    const res = await fetch(`/api/admin/articles/${selected.id}/approve`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        checklist: {
          sources_verified: true,
          no_fake_testing: true,
          natural_vietnamese: true,
          scope_verified: true,
        },
        claim_checks: claimChecksPayload,
        reviewer_minutes: Number(reviewerMinutes) || 0,
      }),
    });
    const d = (await res.json().catch(() => ({}))) as { error?: string };
    if (!res.ok) {
      setError(d.error || "Không thể duyệt bài");
      return;
    }
    await refreshList();
    setNotice(
      "✓ Đã xác nhận đủ 3 luận điểm & chuyển bài sang trạng thái INDEX (cho phép Google lập chỉ mục)."
    );
  }

  async function scheduleArticle() {
    if (!selected || !scheduledFor) return;
    setError(null);
    setNotice(null);
    const iso = new Date(scheduledFor).toISOString();
    const res = await fetch(`/api/admin/articles/${selected.id}/schedule`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ scheduled_for: iso }),
    });
    const d = (await res.json().catch(() => ({}))) as { error?: string };
    if (!res.ok) {
      setError(d.error || "Không thể hẹn giờ xuất bản");
      return;
    }
    await refreshList();
    setNotice(
      `Đã hẹn giờ xuất bản lúc ${new Date(iso).toLocaleString("vi-VN")}. Worker sẽ tự động đăng khi đến giờ.`
    );
  }

  async function updateReportStatus(id: string, status: "open" | "resolved") {
    setError(null);
    const res = await fetch(`/api/admin/error-reports/${id}`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ status }),
    });
    if (!res.ok) {
      setError("Không thể cập nhật trạng thái báo lỗi");
      return;
    }
    await refreshReports();
  }

  const topThreeClaims: ClaimEntryRecord[] = (
    selected?.top_claims && selected.top_claims.length > 0
      ? selected.top_claims
      : (selected?.claim_map_json || []).slice(0, 3)
  ).slice(0, 3);
  const unresolvedFlags: QAFlagRecord[] = (selected?.qa_flags_json || []).filter(
    (f) => !f.resolved && (!f.severity || f.severity === "blocking")
  );
  const allTopClaimsChecked =
    topThreeClaims.length > 0 &&
    topThreeClaims.every((c) => Boolean(claimChecks[c.id]));
  const canApproveForIndex =
    unresolvedFlags.length === 0 && allTopClaimsChecked;

  const plainWords = (directAnswer + " " + bodyMarkdown)
    .replace(/```[\s\S]*?```/g, " ")
    .replace(/[#>*`_\[\]()]/g, " ")
    .trim()
    .split(/\s+/)
    .filter(Boolean);
  const wordCount = plainWords.length;
  const estReadMins = Math.max(1, Math.round(wordCount / 220));
  const h2Count = (bodyMarkdown.match(/^##\s+/gm) || []).length;

  const openReportCount = reports.filter((r) => r.status === "open").length;
  const internalLinks = Array.isArray(selected?.internal_links_json)
    ? selected.internal_links_json
    : [];

  return (
    <>
      <header className="bg-light-surface-card border-b border-light-admin-border px-gutter-lg h-16 flex items-center justify-between gap-2">
        <h1 className="font-headline text-xl font-semibold">
          Bài viết &amp; Kiểm duyệt lập chỉ mục
        </h1>
        <span className="text-xs text-light-admin-on-surface-variant">
          Bài tự đăng ở chế độ noindex · Cần 0 cờ QA lỗi + xác nhận 3 luận điểm chính để chuyển sang INDEX
        </span>
      </header>

      <main className="flex-1 p-gutter-lg flex flex-col gap-gutter-lg">
        <WorkflowGuideStrip current="articles" />

        {qaJobId && (
          <InlineCLIRunner
            handoffJobId={qaJobId}
            initialRun={qaRun}
            title="Chạy AI kiểm định chất lượng (QA) cho bài viết"
            nextStepHref="/admin/articles"
            nextStepLabel="Tải lại kết quả QA"
            onCompleted={() => {
              void refreshList();
            }}
          />
        )}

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

        <div className="grid grid-cols-12 gap-gutter-lg items-start">
          {/* Article Queue (3 cols) */}
          <div className="col-span-12 lg:col-span-3 bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
            <div className="px-3 py-2 bg-light-admin-surface border-b border-light-admin-border text-xs font-semibold">
              Hàng chờ bài viết ({articles.length})
            </div>
            {articles.length === 0 ? (
              <p className="p-4 text-xs text-light-admin-on-surface-variant">
                Chưa có bản nháp. Tạo bản nháp từ mục Báo cáo nghiên cứu.
              </p>
            ) : (
              <ul className="divide-y divide-light-admin-border">
                {articles.map((a) => (
                  <li
                    key={a.id}
                    onClick={() => selectArticle(a)}
                    className={`p-3 cursor-pointer text-xs flex flex-col gap-1 ${
                      selected?.id === a.id
                        ? "bg-primary-container"
                        : "hover:bg-light-admin-surface"
                    }`}
                  >
                    <span className="font-medium line-clamp-2">{a.title}</span>
                    <div className="flex items-center justify-between gap-1 text-[11px] text-light-admin-on-surface-variant">
                      <span className="truncate">{a.cluster_name}</span>
                      <div className="flex items-center gap-1 shrink-0">
                        <span
                          className={`px-1.5 py-0.5 rounded font-code text-[10px] font-semibold ${
                            a.index_status === "index"
                              ? "bg-success-container text-on-success-container"
                              : "bg-amber-container text-on-amber-container"
                          }`}
                        >
                          {a.index_status === "index" ? "INDEX" : "NOINDEX"}
                        </span>
                        {(a.unresolved_blocking_flags || 0) > 0 && (
                          <span className="px-1.5 py-0.5 rounded bg-danger-container text-on-danger-container font-code text-[10px] font-semibold">
                            {a.unresolved_blocking_flags} cờ
                          </span>
                        )}
                      </div>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </div>

          {/* Editor / Preview Pane (5 cols) */}
          <section className="col-span-12 lg:col-span-5 bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-3">
            {!selected ? (
              <p className="text-xs text-light-admin-on-surface-variant">
                Chọn bài viết để biên tập.
              </p>
            ) : (
              <>
                {/* Editorial AI Revision Loop Box */}
                <div className="rounded-lg border border-primary bg-primary-container/30 p-3 flex flex-col gap-2 text-xs">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="font-semibold text-light-admin-on-surface">
                      ✨ Yêu cầu AI sửa bài viết này (vòng lặp tinh chỉnh)
                    </span>
                    <Link
                      href="/admin/cli#loop-config"
                      className="text-[11px] text-primary hover:underline font-medium"
                    >
                      Chỉnh Prompt nền ⚙
                    </Link>
                  </div>
                  <textarea
                    rows={2}
                    value={revInstruction}
                    onChange={(e) => setRevInstruction(e.target.value)}
                    placeholder="VD: Viết gọn phần mở đầu, thêm ví dụ bản ghi TXT cụ thể cho Cloudflare, giọng tự nhiên bớt học thuật hơn..."
                    className="rounded border border-light-admin-border bg-light-surface-card p-2 text-xs"
                  />
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <label className="flex items-center gap-1.5 cursor-pointer text-[11px] text-light-admin-on-surface-variant">
                      <input
                        type="checkbox"
                        checked={revAllowWeb}
                        onChange={(e) => setRevAllowWeb(e.target.checked)}
                      />
                      <span>Cho phép AI tìm thêm tài liệu chính thức trên web</span>
                    </label>
                    <div className="flex items-center gap-2">
                      {(revRun?.status === "queued" ||
                        revRun?.status === "running") && (
                        <button
                          type="button"
                          onClick={async () => {
                            const r = await fetch(
                              `/api/admin/cli/runs/${revRun.id}/cancel`,
                              { method: "POST" }
                            );
                            const d = (await r.json().catch(() => ({}))) as {
                              run?: InlineCLIRunRow;
                            };
                            if (d.run) setRevRun(d.run);
                          }}
                          className="px-2.5 py-1 rounded border border-danger text-danger font-medium"
                        >
                          Hủy
                        </button>
                      )}
                      <button
                        type="button"
                        disabled={
                          startingRev ||
                          !revInstruction.trim() ||
                          revRun?.status === "queued" ||
                          revRun?.status === "running"
                        }
                        onClick={handleRequestAIRevision}
                        className="px-3 py-1.5 rounded bg-primary text-on-primary font-semibold disabled:opacity-40"
                      >
                        {startingRev
                          ? "Đang gửi..."
                          : revRun?.status === "running" ||
                              revRun?.status === "queued"
                            ? "AI đang sửa bài..."
                            : "Gửi AI sửa bài"}
                      </button>
                    </div>
                  </div>
                  {revRun?.status === "needs_attention" && (
                    <div className="rounded border border-amber-500/40 bg-amber-container px-2.5 py-2 text-[11px] text-on-amber-container">
                      <strong>⚠️ AI báo thiếu dữ liệu:</strong>{" "}
                      {revRun.error_message}
                    </div>
                  )}
                  {revRun &&
                    (revRun.status === "queued" ||
                      revRun.status === "running" ||
                      revRun.status === "failed") && (
                      <pre className="max-h-28 overflow-auto rounded bg-[#141414] text-[#F3F1EC] p-2 font-code text-[10px] whitespace-pre-wrap">
                        {revRun.log_output || "AI đang xử lý..."}
                      </pre>
                    )}
                </div>

                <div className="flex items-center justify-between gap-2 border-b border-light-admin-border pb-2">
                  <div className="inline-flex rounded border border-light-admin-border bg-light-admin-surface p-0.5 text-xs">
                    <button
                      type="button"
                      onClick={() => setEditorTab("preview")}
                      className={`px-2.5 py-1 rounded font-medium ${
                        editorTab === "preview"
                          ? "bg-primary text-on-primary"
                          : "text-light-admin-on-surface-variant"
                      }`}
                    >
                      Đọc duyệt (Readability)
                    </button>
                    <button
                      type="button"
                      onClick={() => setEditorTab("edit")}
                      className={`px-2.5 py-1 rounded font-medium ${
                        editorTab === "edit"
                          ? "bg-primary text-on-primary"
                          : "text-light-admin-on-surface-variant"
                      }`}
                    >
                      Chỉnh sửa Markdown
                    </button>
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      disabled={generatingDiagram}
                      onClick={async () => {
                        setError(null);
                        setNotice(null);
                        setGeneratingDiagram(true);
                        try {
                          const r = await fetch(
                            `/api/admin/articles/${selected.id}/generate-diagram`,
                            { method: "POST" }
                          );
                          const d = (await r.json().catch(() => ({}))) as {
                            error?: string;
                            body_markdown?: string;
                            steps_count?: number;
                          };
                          if (!r.ok) {
                            setError(
                              d.error || "Không thể tạo ảnh sơ đồ quy trình"
                            );
                            return;
                          }
                          if (d.body_markdown) {
                            setBodyMarkdown(d.body_markdown);
                          }
                          setNotice(
                            `Đã tạo & chèn ảnh sơ đồ hướng dẫn (${d.steps_count || 0} bước) vào đầu bài viết — chuyển sang tab "Xem trước" để xem ảnh.`
                          );
                          await refreshList();
                        } finally {
                          setGeneratingDiagram(false);
                        }
                      }}
                      className="px-2.5 py-1 rounded border border-light-admin-border hover:border-primary text-xs font-medium disabled:opacity-50"
                      title="Tự động trích xuất các bước ## trong bài và vẽ ảnh sơ đồ minh họa SVG để người đọc dễ làm theo"
                    >
                      {generatingDiagram
                        ? "Đang vẽ sơ đồ..."
                        : "Tạo ảnh sơ đồ"}
                    </button>
                    <button
                      type="button"
                      onClick={async () => {
                        setError(null);
                        setNotice(null);
                        const r = await fetch("/api/admin/handoff/jobs", {
                          method: "POST",
                          headers: { "Content-Type": "application/json" },
                          body: JSON.stringify({
                            step: "qa",
                            entity_ids: [selected.id],
                            auto_run: true,
                          }),
                        });
                        const d = (await r.json().catch(() => ({}))) as {
                          error?: string;
                          job?: { id: string };
                          cli_run?: InlineCLIRunRow;
                        };
                        if (!r.ok || !d.job) {
                          setError(d.error || "Không thể tạo QA Handoff Pack");
                          return;
                        }
                        setQaJobId(d.job.id);
                        setQaRun(d.cli_run || null);
                        setNotice(
                          d.cli_run
                            ? `Đã tự động chạy ${d.cli_run.command_summary} để kiểm định QA — xem tiến trình phía trên.`
                            : "Đã tạo gói kiểm định QA. Nhấn «Chạy ngay bằng AI CLI» phía trên để AI rà bài tự động."
                        );
                      }}
                      className="px-2.5 py-1 rounded border border-light-admin-border hover:border-primary text-xs font-medium"
                    >
                      Tạo QA Handoff
                    </button>
                    <button
                      type="button"
                      onClick={saveDraft}
                      className="px-3 py-1 rounded border border-primary text-primary text-xs font-medium"
                    >
                      Lưu &amp; chạy QA
                    </button>
                  </div>
                </div>

                {editorTab === "edit" ? (
                  <>
                    <label className="flex flex-col gap-1 text-xs">
                      <span className="font-medium">Tiêu đề SEO</span>
                      <input
                        value={title}
                        onChange={(e) => setTitle(e.target.value)}
                        className="rounded border border-light-admin-border px-2.5 py-1.5 text-xs"
                      />
                    </label>

                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                      <label className="flex flex-col gap-1 text-xs">
                        <span className="font-medium">Slug</span>
                        <input
                          value={slug}
                          onChange={(e) => setSlug(e.target.value)}
                          className="rounded border border-light-admin-border px-2.5 py-1.5 font-code text-xs"
                        />
                      </label>
                      <label className="flex flex-col gap-1 text-xs">
                        <span className="font-medium">
                          Thẻ (phân tách dấu phẩy)
                        </span>
                        <input
                          value={tagsInput}
                          onChange={(e) => setTagsInput(e.target.value)}
                          placeholder="spf, dkim, google-workspace"
                          className="rounded border border-light-admin-border px-2.5 py-1.5 font-code text-xs"
                        />
                      </label>
                    </div>

                    <label className="flex flex-col gap-1 text-xs">
                      <span className="font-medium">
                        Trả lời nhanh (150 từ đầu)
                      </span>
                      <textarea
                        rows={3}
                        value={directAnswer}
                        onChange={(e) => setDirectAnswer(e.target.value)}
                        className="rounded border border-light-admin-border px-2.5 py-1.5 text-xs"
                      />
                    </label>

                    <label className="flex flex-col gap-1 text-xs">
                      <span className="font-medium">
                        Phạm vi &amp; Giới hạn (Bắt buộc)
                      </span>
                      <textarea
                        rows={2}
                        value={scopeLimitations}
                        onChange={(e) => setScopeLimitations(e.target.value)}
                        className="rounded border border-light-admin-border px-2.5 py-1.5 text-xs"
                      />
                    </label>

                    <ArticleMediaPanel
                      articleId={selected.id}
                      onInsertMarkdown={insertMarkdownAtCursor}
                      pendingFile={pendingPasteImage}
                      onPendingFileHandled={() => setPendingPasteImage(null)}
                    />

                    <label className="flex flex-col gap-1 text-xs">
                      <span className="font-medium">
                        Nội dung Markdown (hỗ trợ dán ảnh Ctrl+V / Cmd+V tại vị trí con trỏ)
                      </span>
                      <textarea
                        ref={markdownTextareaRef}
                        rows={14}
                        value={bodyMarkdown}
                        onChange={(e) => setBodyMarkdown(e.target.value)}
                        onPaste={(e) => {
                          const items = e.clipboardData?.items;
                          if (!items) return;
                          for (const item of Array.from(items)) {
                            if (item.type.startsWith("image/")) {
                              const file = item.getAsFile();
                              if (file) {
                                e.preventDefault();
                                setPendingPasteImage(file);
                                break;
                              }
                            }
                          }
                        }}
                        className="rounded border border-light-admin-border px-2.5 py-1.5 font-code text-xs"
                      />
                    </label>
                  </>
                ) : (
                  <div className="flex flex-col gap-4 max-h-[720px] overflow-y-auto pr-1">
                    <div className="flex flex-wrap items-center justify-between gap-2 rounded bg-light-admin-surface border border-light-admin-border px-3 py-2 text-[11px] text-light-admin-on-surface-variant">
                      <span>
                        <strong>{wordCount}</strong> từ · ~{estReadMins} phút đọc ·{" "}
                        <strong>{h2Count}</strong> mục H2 ·{" "}
                        <strong>{(selected.references_json || []).length}</strong> nguồn chính thức
                      </span>
                      <span
                        className={`px-2 py-0.5 rounded-full font-code font-semibold ${
                          selected.index_status === "index"
                            ? "bg-success-container text-on-success-container"
                            : "bg-amber-container text-on-amber-container"
                        }`}
                      >
                        robots: {selected.index_status === "index" ? "index, follow" : "noindex, follow"}
                      </span>
                    </div>

                    <div className="border-b border-light-border pb-3 flex flex-col gap-1.5">
                      <span className="w-fit px-2 py-0.5 rounded-full bg-primary-container text-on-primary-container text-[11px] font-medium">
                        {selected.cluster_name}
                      </span>
                      <h2 className="font-display text-2xl font-bold text-light-on-surface">
                        {title}
                      </h2>
                      <div className="flex flex-wrap gap-1.5">
                        {tagsInput
                          .split(",")
                          .map((t) => t.trim())
                          .filter(Boolean)
                          .map((tag) => (
                            <span
                              key={tag}
                              className="px-2 py-0.5 rounded-full bg-light-surface-muted border border-light-border font-code text-[11px]"
                            >
                              #{tag}
                            </span>
                          ))}
                      </div>
                    </div>

                    <div className="bg-primary-container border border-primary-border rounded-lg p-3 text-xs">
                      <strong className="block mb-1">Trả lời nhanh</strong>
                      <p>{directAnswer}</p>
                    </div>

                    <div className="bg-light-admin-surface border border-light-admin-border rounded p-2.5 text-xs text-light-admin-on-surface-variant">
                      <strong className="block uppercase text-[11px] mb-0.5">
                        Phạm vi &amp; Giới hạn
                      </strong>
                      {scopeLimitations}
                    </div>

                    <SafeMarkdown markdown={bodyMarkdown} />
                  </div>
                )}
              </>
            )}
          </section>

          {/* Right Pane: Citations, Internal Links, QA, Checklist, Schedule & Versions (4 cols) */}
          <aside className="col-span-12 lg:col-span-4 bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-4">
            {selected && (
              <>
                <div className="flex flex-col gap-1.5 border-b border-light-admin-border pb-3">
                  <div className="text-xs font-semibold">
                    Nguồn tham khảo trích dẫn
                  </div>
                  {(selected.references_json || []).map((ref, i) => (
                    <a
                      key={i}
                      href={ref.url}
                      target="_blank"
                      rel="noreferrer"
                      className="font-code text-[11px] text-primary hover:underline break-all"
                    >
                      {ref.title} — {ref.url}
                    </a>
                  ))}
                </div>

                {internalLinks.length > 0 && (
                  <div className="flex flex-col gap-1.5 border-b border-light-admin-border pb-3 text-xs">
                    <div className="font-semibold">
                      Gợi ý liên kết nội bộ (cùng cụm)
                    </div>
                    <ul className="flex flex-col gap-1">
                      {internalLinks.map((lnk, i) => (
                        <li
                          key={i}
                          className="flex items-center justify-between gap-2 text-[11px]"
                        >
                          <span className="truncate">{lnk.title}</span>
                          <code className="font-code text-primary shrink-0">
                            {lnk.href}
                          </code>
                        </li>
                      ))}
                    </ul>
                  </div>
                )}

                {qaReviews.length > 0 && (
                  <div className="flex flex-col gap-1.5 border-b border-light-admin-border pb-3 text-xs">
                    <div className="font-semibold">
                      Kết quả QA tự động (Lần sửa #{qaReviews[0].revision_number}{" "}
                      · {qaReviews[0].quality_score}/100)
                    </div>
                    {qaReviews[0].passed ? (
                      <span className="text-success font-medium">
                        Đạt toàn bộ kiểm tra định lượng (URL, trích dẫn, cấu
                        trúc, chống bịa đặt).
                      </span>
                    ) : (
                      <ul className="list-disc pl-4 text-danger">
                        {(qaReviews[0].findings_json || []).map((f, i) => (
                          <li key={i}>{f}</li>
                        ))}
                      </ul>
                    )}
                  </div>
                )}

                {/* Cross-Vendor QA & Indexing Status Box */}
                <div className="rounded-lg border border-light-admin-border bg-light-admin-surface p-3 flex flex-col gap-2 text-xs">
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-semibold">
                      Trạng thái lập chỉ mục (Google)
                    </span>
                    <span
                      className={`px-2 py-0.5 rounded-full font-code text-[11px] font-bold ${
                        selected.index_status === "index"
                          ? "bg-success-container text-on-success-container"
                          : "bg-amber-container text-on-amber-container"
                      }`}
                    >
                      {selected.index_status === "index"
                        ? "✓ INDEX"
                        : "NOINDEX"}
                    </span>
                  </div>
                  <div className="text-[11px] text-light-admin-on-surface-variant flex flex-col gap-0.5">
                    <span>
                      Bản nháp:{" "}
                      <code className="font-code text-light-admin-on-surface">
                        {selected.draft_provider || "—"}
                        {selected.draft_model ? ` / ${selected.draft_model}` : ""}
                      </code>
                    </span>
                    <span>
                      QA chéo hãng:{" "}
                      <code className="font-code text-light-admin-on-surface">
                        {selected.qa_provider || "Chưa chạy"}
                        {selected.qa_model ? ` / ${selected.qa_model}` : ""}
                      </code>
                    </span>
                  </div>
                  <button
                    type="button"
                    disabled={
                      startingFullQA ||
                      fullQARun?.status === "queued" ||
                      fullQARun?.status === "running"
                    }
                    onClick={handleRunFullQA}
                    className="w-full py-2 rounded bg-primary text-on-primary text-xs font-semibold disabled:opacity-40"
                  >
                    {startingFullQA ||
                    fullQARun?.status === "queued" ||
                    fullQARun?.status === "running"
                      ? "Đang chạy QA chéo hãng + đối chiếu quote..."
                      : "⚡ Chạy QA nâng cao (Chéo hãng + Quote + Khuyến nghị)"}
                  </button>
                  {fullQARun && (
                    <pre className="max-h-32 overflow-auto rounded bg-[#141414] text-[#F3F1EC] p-2 font-code text-[10px] whitespace-pre-wrap">
                      {fullQARun.log_output || "Đang khởi chạy QA..."}
                    </pre>
                  )}
                </div>

                {/* Unresolved Blocking Flags (Unverified Claims + SHOULD NOT / Deprecated Omissions) */}
                {unresolvedFlags.length > 0 && (
                  <div className="rounded-lg border-2 border-danger bg-danger-container/30 p-3 flex flex-col gap-2 text-xs">
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-bold text-on-danger-container">
                        ✖ {unresolvedFlags.length} cờ kiểm chứng chặn xuất bản / index
                      </span>
                      <button
                        type="button"
                        onClick={() => {
                          const summary = unresolvedFlags
                            .map((f, idx) => {
                              const parts = [
                                `${idx + 1}. [${f.type}${f.term ? ` · ${f.term}` : ""}] ${f.message}`,
                              ];
                              if (f.quote) parts.push(`   Trích dẫn nguồn: "${f.quote}" (${f.source_url || ""})`);
                              if (f.suggested_fix) parts.push(`   Cách sửa: ${f.suggested_fix}`);
                              return parts.join("\n");
                            })
                            .join("\n");
                          setRevInstruction(
                            `Sửa bài viết để xử lý dứt điểm toàn bộ ${unresolvedFlags.length} cờ kiểm chứng sau (gỡ hoặc sửa các luận điểm không khớp trích dẫn và bổ sung đầy đủ khuyến cáo từ tài liệu gốc):\n${summary}`
                          );
                          setNotice(
                            "Đã điền sẵn toàn bộ cờ QA vào ô «Yêu cầu AI sửa bài» bên trái — bấm «Gửi AI sửa bài» để AI tự sửa."
                          );
                        }}
                        className="px-2 py-0.5 rounded bg-danger text-white text-[11px] font-semibold hover:opacity-90"
                      >
                        ✨ Đưa cho AI sửa
                      </button>
                    </div>
                    <ul className="flex flex-col gap-2">
                      {unresolvedFlags.map((flag) => (
                        <li
                          key={flag.id}
                          className="rounded border border-danger/40 bg-light-surface-card p-2 flex flex-col gap-1 text-[11px]"
                        >
                          <div className="flex items-center justify-between gap-2">
                            <span className="font-semibold text-danger">
                              {flag.type === "recommendation_omission"
                                ? "Bỏ sót khuyến nghị nguồn"
                                : flag.type === "recommendation_contradiction"
                                  ? "Mâu thuẫn khuyến nghị nguồn"
                                  : "Trích dẫn không khớp nguồn"}
                              {flag.term ? ` · ${flag.term}` : ""}
                            </span>
                            <button
                              type="button"
                              onClick={() =>
                                handleToggleFlagResolved(flag.id, true)
                              }
                              className="text-[10px] text-light-admin-on-surface-variant hover:text-primary underline shrink-0"
                            >
                              Đánh dấu đã xử lý
                            </button>
                          </div>
                          <p className="text-light-admin-on-surface">
                            {flag.message}
                          </p>
                          {flag.quote && (
                            <blockquote className="border-l-2 border-danger pl-2 italic text-light-admin-on-surface-variant">
                              &ldquo;{flag.quote}&rdquo;
                            </blockquote>
                          )}
                          {flag.source_url && (
                            <a
                              href={flag.source_url}
                              target="_blank"
                              rel="noreferrer"
                              className="font-code text-[10px] text-primary hover:underline break-all"
                            >
                              {flag.source_url} ↗
                            </a>
                          )}
                          {flag.suggested_fix && (
                            <p className="text-[10px] text-light-admin-on-surface-variant">
                              <strong>Gợi ý:</strong> {flag.suggested_fix}
                            </p>
                          )}
                        </li>
                      ))}
                    </ul>
                  </div>
                )}

                {/* 3 Most Important Claims Human Spot-Check Gate */}
                <div className="flex flex-col gap-2.5 text-xs border-b border-light-admin-border pb-3">
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-semibold">
                      3 luận điểm quan trọng nhất (Bắt buộc đối chiếu nguồn)
                    </span>
                    <span className="font-code text-[11px] text-light-admin-on-surface-variant">
                      {topThreeClaims.filter((c) => claimChecks[c.id]).length}/
                      {topThreeClaims.length || 3}
                    </span>
                  </div>

                  {topThreeClaims.length === 0 ? (
                    <div className="rounded border border-amber-500/40 bg-amber-container/30 p-2.5 text-[11px] text-on-amber-container">
                      Bài viết chưa có bảng đối chiếu luận điểm (Claim Map). Hãy bấm{" "}
                      <strong>⚡ Chạy QA nâng cao</strong> ở trên để trích xuất &amp; so khớp trích dẫn trước khi duyệt.
                    </div>
                  ) : (
                    <div className="flex flex-col gap-2">
                      {topThreeClaims.map((cl, idx) => (
                        <div
                          key={cl.id}
                          className={`rounded-lg border p-2.5 flex flex-col gap-1.5 ${
                            claimChecks[cl.id]
                              ? "border-success/60 bg-success-container/20"
                              : "border-light-admin-border bg-light-admin-surface/60"
                          }`}
                        >
                          <div className="flex items-start justify-between gap-2">
                            <span className="font-semibold text-light-admin-on-surface leading-snug">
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
                            <blockquote className="border-l-2 border-primary pl-2 text-[11px] text-light-admin-on-surface-variant italic">
                              &ldquo;{cl.quote}&rdquo;
                            </blockquote>
                          )}
                          <a
                            href={cl.source_url}
                            target="_blank"
                            rel="noreferrer"
                            className="font-code text-[10px] text-primary hover:underline break-all"
                          >
                            Mở trang nguồn đối chiếu ↗ ({cl.source_url})
                          </a>
                          <label className="flex items-center gap-2 pt-1 cursor-pointer font-medium text-light-admin-on-surface">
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
                            <span>
                              Đã thấy trích dẫn này trên trang nguồn (quote found in source)
                            </span>
                          </label>
                        </div>
                      ))}
                    </div>
                  )}

                  {(selected.claim_map_json || []).length > 3 && (
                    <details className="text-[11px]">
                      <summary className="cursor-pointer text-primary hover:underline">
                        Xem toàn bộ Claim Map ({(selected.claim_map_json || []).length} luận điểm)
                      </summary>
                      <ul className="mt-2 flex flex-col gap-1.5">
                        {(selected.claim_map_json || []).map((c) => (
                          <li
                            key={c.id}
                            className="rounded border border-light-admin-border p-2 flex flex-col gap-0.5"
                          >
                            <div className="flex items-center justify-between gap-2">
                              <span className="font-medium">{c.claim}</span>
                              <span
                                className={`font-code text-[10px] ${
                                  c.verified ? "text-success" : "text-danger"
                                }`}
                              >
                                {c.verified ? c.match_method || "verified" : c.match_method || "unverified"}
                              </span>
                            </div>
                            {c.quote && (
                              <span className="italic text-light-admin-on-surface-variant">
                                &ldquo;{c.quote}&rdquo;
                              </span>
                            )}
                          </li>
                        ))}
                      </ul>
                    </details>
                  )}

                  <label className="flex items-center justify-between gap-2 mt-1">
                    <span className="text-light-admin-on-surface-variant">
                      Thời gian đọc soát (phút):
                    </span>
                    <input
                      type="number"
                      min={0}
                      max={180}
                      value={reviewerMinutes}
                      onChange={(e) =>
                        setReviewerMinutes(Number(e.target.value))
                      }
                      className="w-20 rounded border border-light-admin-border px-2 py-1 font-code text-xs text-right"
                    />
                  </label>

                  <button
                    type="button"
                    disabled={!canApproveForIndex}
                    onClick={approveArticle}
                    className="w-full mt-1 py-2.5 rounded bg-primary text-on-primary font-semibold disabled:opacity-40"
                  >
                    {unresolvedFlags.length > 0
                      ? `Chặn duyệt: còn ${unresolvedFlags.length} cờ QA chưa xử lý`
                      : !allTopClaimsChecked
                        ? `Tick đủ ${topThreeClaims.length || 3} ô «quote found in source» để duyệt`
                        : selected.status === "published"
                          ? "✓ Duyệt & Chuyển sang Google INDEX ngay"
                          : "✓ Xác nhận duyệt (Mở khóa Xuất bản INDEX)"}
                  </button>

                  {(selected.status === "ready_to_publish" ||
                    selected.status === "scheduled" ||
                    selected.status === "published") && (
                    <div className="flex flex-col gap-2 mt-2 border-t border-light-admin-border pt-3">
                      <div className="flex gap-2">
                        <button
                          type="button"
                          onClick={async () => {
                            setError(null);
                            setNotice(null);
                            const r = await fetch(
                              `/api/admin/articles/${selected.id}/publish`,
                              {
                                method: "POST",
                                headers: { "Content-Type": "application/json" },
                                body: JSON.stringify({
                                  idempotency_key: `ui-pub-${selected.id}-${Date.now()}`,
                                }),
                              }
                            );
                            const d = (await r.json().catch(() => ({}))) as {
                              error?: string;
                            };
                            if (!r.ok) {
                              setError(d.error || "Không thể xuất bản");
                              return;
                            }
                            await refreshList();
                            setNotice(
                              "Đã xuất bản công khai (tạo phiên bản mới & cập nhật sitemap)."
                            );
                          }}
                          className="flex-1 py-2 rounded bg-success text-on-success font-semibold"
                        >
                          {selected.status === "published"
                            ? "Cập nhật bản công khai"
                            : "Xuất bản ngay"}
                        </button>
                        {selected.status === "published" && (
                          <button
                            type="button"
                            onClick={async () => {
                              setError(null);
                              setNotice(null);
                              const r = await fetch(
                                `/api/admin/articles/${selected.id}/unpublish`,
                                { method: "POST" }
                              );
                              if (!r.ok) {
                                setError("Không thể gỡ bài");
                                return;
                              }
                              await refreshList();
                              setNotice("Đã gỡ bài khỏi trang công khai.");
                            }}
                            className="px-3 py-2 rounded border border-danger text-danger font-medium"
                          >
                            Gỡ bài
                          </button>
                        )}
                      </div>

                      {(selected.status === "ready_to_publish" ||
                        selected.status === "scheduled") && (
                        <div className="flex items-center gap-2">
                          <input
                            type="datetime-local"
                            value={scheduledFor}
                            onChange={(e) => setScheduledFor(e.target.value)}
                            className="flex-1 rounded border border-light-admin-border px-2 py-1.5 font-code text-[11px]"
                          />
                          <button
                            type="button"
                            onClick={scheduleArticle}
                            className="px-3 py-1.5 rounded border border-primary text-primary font-medium shrink-0"
                          >
                            Hẹn giờ đăng
                          </button>
                        </div>
                      )}
                    </div>
                  )}
                </div>

                {versions.length > 0 && (
                  <div className="flex flex-col gap-1.5 border-t border-light-admin-border pt-3 text-xs">
                    <div className="font-semibold">
                      Lịch sử phiên bản đã xuất bản ({versions.length})
                    </div>
                    <ul className="flex flex-col gap-1 text-[11px] text-light-admin-on-surface-variant">
                      {versions.map((v) => (
                        <li key={v.id}>
                          <strong className="font-code text-light-admin-on-surface">
                            v{v.version_number}
                          </strong>{" "}
                          ({new Date(v.published_at).toLocaleString("vi-VN")}):{" "}
                          {v.change_note}
                        </li>
                      ))}
                    </ul>
                  </div>
                )}
              </>
            )}
          </aside>
        </div>

        {/* Reader Error Reports Triage Panel */}
        <section className="bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
          <div className="px-4 py-2.5 bg-light-admin-surface border-b border-light-admin-border flex items-center justify-between text-xs">
            <span className="font-semibold">
              Báo lỗi từ độc giả ({openReportCount} đang mở / {reports.length}{" "}
              tổng)
            </span>
            <button
              type="button"
              onClick={refreshReports}
              className="text-primary hover:underline"
            >
              Làm mới
            </button>
          </div>
          {reports.length === 0 ? (
            <p className="p-4 text-xs text-light-admin-on-surface-variant">
              Chưa có báo lỗi nào từ độc giả.
            </p>
          ) : (
            <ul className="divide-y divide-light-admin-border text-xs">
              {reports.map((rep) => (
                <li
                  key={rep.id}
                  className="px-4 py-3 flex flex-wrap items-center justify-between gap-3"
                >
                  <div className="flex flex-col gap-0.5 max-w-2xl">
                    <div className="flex items-center gap-2">
                      <span
                        className={`px-2 py-0.5 rounded-full font-code text-[10px] font-semibold ${
                          rep.status === "open"
                            ? "bg-amber-container text-on-amber-container"
                            : "bg-success-container text-on-success-container"
                        }`}
                      >
                        {rep.status}
                      </span>
                      <span className="font-medium">{rep.article_title}</span>
                      <span className="font-code text-[11px] text-light-admin-on-surface-variant">
                        /{rep.cluster_slug}/{rep.article_slug}
                      </span>
                    </div>
                    <p className="text-light-admin-on-surface-variant">
                      {rep.reporter_note}
                    </p>
                  </div>
                  <div className="flex items-center gap-2">
                    <span className="font-code text-[11px] text-light-admin-on-surface-variant">
                      {new Date(rep.created_at).toLocaleString("vi-VN")}
                    </span>
                    <button
                      type="button"
                      onClick={() =>
                        updateReportStatus(
                          rep.id,
                          rep.status === "open" ? "resolved" : "open"
                        )
                      }
                      className="px-2.5 py-1 rounded border border-light-admin-border hover:border-primary text-xs font-medium"
                    >
                      {rep.status === "open"
                        ? "Đánh dấu đã xử lý"
                        : "Mở lại"}
                    </button>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </section>
      </main>
    </>
  );
}
