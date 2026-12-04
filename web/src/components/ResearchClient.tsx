"use client";

import Link from "next/link";
import { useState } from "react";
import WorkflowGuideStrip from "@/components/WorkflowGuideStrip";
import InlineCLIRunner, {
  type InlineCLIRunRow,
} from "@/components/InlineCLIRunner";

export interface ResearchReportRow {
  id: string;
  topic_id: string;
  canonical_query_vi: string;
  cluster_name: string;
  status: string;
  summary: string;
  sources_json: Array<{ url: string; title: string; accessed_at: string; excerpt?: string }>;
  claims_json: Array<{ claim: string; source_url: string }>;
  conflicts_json: string[];
  cost_usd: number;
  tokens_in: number;
  tokens_out: number;
  updated_at: string;
}

export default function ResearchClient({
  initialReports,
}: {
  initialReports: ResearchReportRow[];
}) {
  const [reports] = useState<ResearchReportRow[]>(initialReports);
  const [selectedId, setSelectedId] = useState<string | null>(
    initialReports[0]?.id || null
  );
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [draftJobId, setDraftJobId] = useState<string | null>(null);
  const [draftRun, setDraftRun] = useState<InlineCLIRunRow | null>(null);

  const selected = reports.find((r) => r.id === selectedId) || reports[0] || null;

  async function triggerDraft(topicId: string) {
    setBusy(true);
    setNotice(null);
    setError(null);
    try {
      const res = await fetch(`/api/admin/topics/${topicId}/draft`, {
        method: "POST",
      });
      const data = (await res.json().catch(() => ({}))) as {
        error?: string;
        mode?: string;
        handoff_job?: { id: string };
        cli_run?: InlineCLIRunRow;
        article?: { status: string };
      };
      if (!res.ok) {
        setError(data.error || "Không thể tạo bản nháp");
        return;
      }
      if (data.mode === "handoff" && data.handoff_job) {
        setDraftJobId(data.handoff_job.id);
        setDraftRun(data.cli_run || null);
        setNotice(
          data.cli_run
            ? `Đã tự động chạy ${data.cli_run.command_summary} để viết bản nháp tiếng Việt — xem tiến trình bên dưới.`
            : "Đã tạo gói viết bản nháp tiếng Việt. Nhấn «Chạy ngay bằng AI CLI» bên dưới để AI viết bài tự động."
        );
        return;
      }
      setNotice(
        `Đã tạo bản nháp & chạy QA tự động (trạng thái: ${data.article?.status}). Chuyển sang mục Bài viết & Duyệt để kiểm chứng.`
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <header className="bg-light-surface-card border-b border-light-admin-border px-gutter-lg h-16 flex items-center justify-between">
        <h1 className="font-headline text-xl font-semibold">
          Báo cáo nghiên cứu
        </h1>
        <span className="text-xs text-light-admin-on-surface-variant">
          Mỗi luận điểm bắt buộc ánh xạ tới URL tài liệu chính thức đã tải an toàn (chống SSRF)
        </span>
      </header>

      <main className="flex-1 p-gutter-lg flex flex-col gap-gutter-md">
        <WorkflowGuideStrip current="research" />

        {notice && (
          <div className="rounded border border-primary-border bg-primary-container px-4 py-2 text-xs text-on-primary-container flex items-center justify-between gap-2">
            <span>{notice}</span>
            <Link href="/admin/handoff" className="font-semibold text-primary hover:underline shrink-0">
              Mở Handoff LLM →
            </Link>
          </div>
        )}
        {error && (
          <div className="rounded border border-danger bg-danger-container px-4 py-2 text-xs text-on-danger-container">
            {error}
          </div>
        )}

        <div className="grid grid-cols-12 gap-gutter-lg items-start">
          <div className="col-span-12 lg:col-span-5 bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
            <div className="px-4 py-2.5 bg-light-admin-surface border-b border-light-admin-border text-xs font-semibold">
              Danh sách báo cáo ({reports.length})
            </div>
            {reports.length === 0 ? (
              <p className="p-6 text-xs text-light-admin-on-surface-variant">
                Chưa có báo cáo nghiên cứu. Duyệt một chủ đề ở mục Chủ đề &amp; SEO và nhấn &quot;Bắt đầu AI Research&quot;.
              </p>
            ) : (
              <ul className="divide-y divide-light-admin-border">
                {reports.map((r) => (
                  <li
                    key={r.id}
                    onClick={() => {
                      setSelectedId(r.id);
                      setDraftJobId(null);
                      setDraftRun(null);
                    }}
                    className={`p-3 cursor-pointer text-xs flex flex-col gap-1 ${
                      selected?.id === r.id ? "bg-primary-container" : "hover:bg-light-admin-surface"
                    }`}
                  >
                    <div className="font-medium text-light-admin-on-surface">
                      {r.canonical_query_vi}
                    </div>
                    <div className="flex items-center justify-between text-light-admin-on-surface-variant">
                      <span>{r.cluster_name}</span>
                      <span className="font-code tabular-nums">
                        {r.sources_json?.length || 0} nguồn · ${r.cost_usd.toFixed(4)}
                      </span>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </div>

          <section className="col-span-12 lg:col-span-7 bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-lg flex flex-col gap-gutter-md">
            {!selected ? (
              <p className="text-xs text-light-admin-on-surface-variant">
                Chọn một báo cáo bên trái để kiểm tra dẫn chứng nguồn.
              </p>
            ) : (
              <>
                <div className="flex items-start justify-between gap-4 border-b border-light-admin-border pb-3">
                  <div>
                    <h2 className="font-headline text-base font-semibold">
                      {selected.canonical_query_vi}
                    </h2>
                    <p className="text-xs text-light-admin-on-surface-variant mt-1">
                      {selected.summary}
                    </p>
                  </div>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => triggerDraft(selected.topic_id)}
                    className="px-3 py-1.5 rounded bg-primary text-on-primary text-xs font-semibold shrink-0 disabled:opacity-50"
                  >
                    {busy ? "Đang tạo gói viết bài..." : "Bước tiếp: Viết bản nháp tiếng Việt"}
                  </button>
                </div>

                {(selected.claims_json?.length || 0) <= 1 && (
                  <div className="rounded border border-amber-500/40 bg-amber-container px-3 py-2 text-xs text-on-amber-container flex flex-wrap items-center justify-between gap-2">
                    <span>
                      <strong>Lưu ý:</strong> Báo cáo này mới chỉ có{" "}
                      {selected.claims_json?.length || 0} luận điểm (có thể được tạo trước khi bật AI tự tìm kiếm web). Hãy quay lại{" "}
                      <strong>Chủ đề &amp; SEO</strong> nhấn chạy lại Nghiên cứu để AI tự tìm đủ 2–5 tài liệu chính thức trước khi viết bài.
                    </span>
                    <Link
                      href="/admin/topics"
                      className="font-semibold underline shrink-0"
                    >
                      Chạy lại Nghiên cứu →
                    </Link>
                  </div>
                )}

                {draftJobId && (
                  <InlineCLIRunner
                    handoffJobId={draftJobId}
                    initialRun={draftRun}
                    title="Chạy AI viết bản nháp tiếng Việt từ báo cáo nghiên cứu"
                    nextStepHref="/admin/articles"
                    nextStepLabel="Mở Bài viết & Duyệt"
                  />
                )}

                <div>
                  <h3 className="text-xs font-semibold mb-2">
                    Nguồn chính thức đã xác minh ({selected.sources_json?.length || 0})
                  </h3>
                  <ul className="flex flex-col gap-2 text-xs">
                    {(selected.sources_json || []).map((s, idx) => (
                      <li key={idx} className="border border-light-admin-border rounded p-2.5 bg-light-admin-surface">
                        <div className="font-medium">{s.title}</div>
                        <a
                          href={s.url}
                          target="_blank"
                          rel="noreferrer"
                          className="font-code text-[11px] text-primary hover:underline break-all"
                        >
                          {s.url}
                        </a>
                        <div className="text-[11px] text-light-admin-on-surface-variant mt-1">
                          Truy cập: {s.accessed_at}
                        </div>
                      </li>
                    ))}
                  </ul>
                </div>

                <div>
                  <h3 className="text-xs font-semibold mb-2">
                    Ánh xạ luận điểm → nguồn (Claim-to-Source)
                  </h3>
                  <ul className="flex flex-col gap-1.5 text-xs">
                    {(selected.claims_json || []).map((c, idx) => (
                      <li key={idx} className="border-l-2 border-primary pl-2.5 py-0.5">
                        <div>{c.claim}</div>
                        <div className="font-code text-[11px] text-primary truncate">
                          {c.source_url}
                        </div>
                      </li>
                    ))}
                  </ul>
                </div>
              </>
            )}
          </section>
        </div>
      </main>
    </>
  );
}
