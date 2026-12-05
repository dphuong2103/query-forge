"use client";

import { FormEvent, useState } from "react";
import type { ClusterRecord } from "@/lib/api";

export interface SourceRecord {
  id: string;
  platform: string;
  name: string;
  is_enabled: boolean;
  requires_commercial_license: boolean;
  commercial_license_confirmed: boolean;
  license_note: string;
  rate_limit_rpm: number;
  last_collected_at?: string | null;
}

export default function SourcesClient({
  initialSources,
  clusters,
}: {
  initialSources: SourceRecord[];
  clusters: ClusterRecord[];
}) {
  const [sources, setSources] = useState<SourceRecord[]>(initialSources);
  const [question, setQuestion] = useState("");
  const [userExample, setUserExample] = useState("");
  const [sourceUrl, setSourceUrl] = useState("");
  const [clusterId, setClusterId] = useState("");
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function handleManualSubmit(e: FormEvent) {
    e.preventDefault();
    setMessage(null);
    setError(null);
    setBusy(true);
    try {
      const res = await fetch("/api/admin/sources/manual", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          question,
          user_example: userExample,
          source_url: sourceUrl,
          cluster_id: clusterId,
          analyze_now: true,
        }),
      });
      const data = (await res.json().catch(() => ({}))) as {
        error?: string;
        topic?: { status: string };
        classified_cluster_name?: string;
        classification_method?: string;
      };
      if (!res.ok) {
        setError(data.error || "Không thể thêm câu hỏi");
        return;
      }
      setQuestion("");
      setUserExample("");
      setSourceUrl("");
      const clsLabel = data.classified_cluster_name
        ? ` · ${
            data.classification_method === "ai"
              ? "AI phân loại vào cụm"
              : data.classification_method === "keyword"
                ? "Tự động phân loại vào cụm"
                : "Cụm"
          } «${data.classified_cluster_name}»`
        : "";
      setMessage(
        `Đã thêm & phân tích chủ đề${clsLabel} (trạng thái: ${data.topic?.status || "analyzed"}). Xem tại mục Chủ đề & SEO.`
      );
    } finally {
      setBusy(false);
    }
  }

  async function toggleSource(src: SourceRecord) {
    setMessage(null);
    setError(null);
    const res = await fetch(`/api/admin/sources/${src.id}`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ is_enabled: !src.is_enabled }),
    });
    const data = (await res.json().catch(() => ({}))) as {
      error?: string;
      source?: SourceRecord;
    };
    if (!res.ok) {
      setError(data.error || "Không thể cập nhật nguồn");
      return;
    }
    if (data.source) {
      setSources((prev) =>
        prev.map((s) => (s.id === src.id ? data.source! : s))
      );
    }
  }

  async function triggerCollect(src: SourceRecord) {
    setMessage(null);
    setError(null);
    const res = await fetch(`/api/admin/sources/${src.id}/collect`, {
      method: "POST",
    });
    const data = (await res.json().catch(() => ({}))) as {
      error?: string;
      job_id?: number;
      status?: string;
    };
    if (!res.ok) {
      setError(data.error || "Không thể chạy thu thập");
      return;
    }
    setMessage(
      `Đã đưa nguồn "${src.name}" vào hàng đợi thu thập (${data.status}${data.job_id ? ` #${data.job_id}` : ""}).`
    );
  }

  return (
    <>
      <header className="bg-light-surface-card border-b border-light-admin-border px-gutter-lg h-16 flex items-center justify-between">
        <h1 className="font-headline text-xl font-semibold">Nguồn dữ liệu</h1>
        <span className="text-xs text-light-admin-on-surface-variant">
          Cấm crawl trái phép VOZ / Tinh Tế / Facebook / Google trực tiếp
        </span>
      </header>

      <main className="flex-1 p-gutter-lg flex flex-col gap-gutter-lg">
        {message && (
          <div className="rounded border border-primary-border bg-primary-container px-4 py-2 text-sm text-on-primary-container">
            {message}
          </div>
        )}
        {error && (
          <div className="rounded border border-danger bg-danger-container px-4 py-2 text-sm text-on-danger-container">
            {error}
          </div>
        )}

        <section className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-lg flex flex-col gap-gutter-md">
          <div>
            <h2 className="font-headline text-base font-semibold">
              + Thêm câu hỏi thủ công (AI tự phân loại cụm &amp; chấm điểm SEO ngay)
            </h2>
            <p className="text-xs text-light-admin-on-surface-variant mt-0.5">
              Nhập câu hỏi kèm ví dụ thực tế / tình huống cụ thể (nếu có) — AI sẽ tự chọn đúng chuyên mục và dùng ví dụ đó để nghiên cứu &amp; viết bài sát thực tế hơn.
            </p>
          </div>
          <form onSubmit={handleManualSubmit} className="flex flex-col gap-3">
            <div className="grid grid-cols-1 md:grid-cols-12 gap-3">
              <input
                type="text"
                required
                value={question}
                onChange={(e) => setQuestion(e.target.value)}
                placeholder="Câu hỏi / Chủ đề (VD: Email tên miền riêng bị vào Spam Gmail cách cấu hình SPF DKIM DMARC)"
                className="md:col-span-8 rounded border border-light-admin-border px-3 py-2 text-sm"
              />
              <input
                type="url"
                value={sourceUrl}
                onChange={(e) => setSourceUrl(e.target.value)}
                placeholder="URL tài liệu tham chiếu (tùy chọn)"
                className="md:col-span-4 rounded border border-light-admin-border px-3 py-2 text-sm"
              />
            </div>

            <textarea
              rows={3}
              value={userExample}
              onChange={(e) => setUserExample(e.target.value)}
              placeholder="Ví dụ thực tế / Ngữ cảnh cụ thể của người dùng (tùy chọn) — VD: Shop Etsy mới mở bị khóa ngay sau khi đổi tài khoản Payoneer, nhận mail báo 'account suspended'; hoặc bản ghi TXT / dòng log lỗi thực tế đang gặp..."
              className="w-full rounded border border-light-admin-border px-3 py-2 text-sm leading-relaxed"
            />

            <div className="flex flex-wrap items-center justify-between gap-3">
              <label className="flex items-center gap-2 text-xs">
                <span className="font-medium text-light-admin-on-surface-variant">
                  Chuyên mục:
                </span>
                <select
                  value={clusterId}
                  onChange={(e) => setClusterId(e.target.value)}
                  className="rounded border border-light-admin-border px-2.5 py-1.5 text-sm bg-light-surface-card"
                >
                  <option value="">
                    ✨ Tự động phân loại bằng AI (Khuyên dùng)
                  </option>
                  {clusters.map((c) => (
                    <option key={c.id} value={c.id}>
                      Chọn thủ công: {c.name}
                    </option>
                  ))}
                </select>
              </label>

              <button
                type="submit"
                disabled={busy}
                className="rounded bg-primary text-on-primary px-4 py-2 text-sm font-semibold disabled:opacity-60"
              >
                {busy
                  ? clusterId === ""
                    ? "AI đang phân loại & phân tích..."
                    : "Đang thêm & phân tích..."
                  : "+ Thêm câu hỏi"}
              </button>
            </div>
          </form>
        </section>

        <section className="bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
          <table className="w-full text-left border-collapse text-sm">
            <thead className="bg-light-admin-surface border-b border-light-admin-border text-xs text-light-admin-on-surface-variant">
              <tr>
                <th className="px-gutter-md py-2.5">Nền tảng</th>
                <th className="px-gutter-md py-2.5">Trạng thái</th>
                <th className="px-gutter-md py-2.5">Giới hạn</th>
                <th className="px-gutter-md py-2.5">Ghi chú bản quyền / ToS</th>
                <th className="px-gutter-md py-2.5 text-right">Hành động</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-light-admin-border">
              {sources.map((src) => (
                <tr key={src.id}>
                  <td className="px-gutter-md py-3 font-medium">
                    <div>{src.name}</div>
                    <div className="font-code text-xs text-light-admin-on-surface-variant">
                      {src.platform}
                    </div>
                  </td>
                  <td className="px-gutter-md py-3">
                    {src.requires_commercial_license && !src.commercial_license_confirmed ? (
                      <span className="px-2 py-0.5 rounded-full text-xs bg-amber-container text-on-amber-container">
                        Tạm khóa (chưa có giấy phép thương mại)
                      </span>
                    ) : src.is_enabled ? (
                      <span className="px-2 py-0.5 rounded-full text-xs bg-success-container text-on-success-container">
                        Đang bật
                      </span>
                    ) : (
                      <span className="px-2 py-0.5 rounded-full text-xs bg-light-admin-surface text-light-admin-on-surface-variant border border-light-admin-border">
                        Đang tắt
                      </span>
                    )}
                  </td>
                  <td className="px-gutter-md py-3 font-code text-xs tabular-nums">
                    {src.rate_limit_rpm} req/phút
                  </td>
                  <td className="px-gutter-md py-3 text-xs text-light-admin-on-surface-variant max-w-md">
                    {src.license_note}
                  </td>
                  <td className="px-gutter-md py-3 text-right whitespace-nowrap">
                    <div className="inline-flex gap-2">
                      {src.platform !== "manual" && (
                        <>
                          <button
                            type="button"
                            onClick={() => toggleSource(src)}
                            className="px-2.5 py-1 rounded border border-light-admin-border text-xs hover:border-primary"
                          >
                            {src.is_enabled ? "Tắt" : "Bật"}
                          </button>
                          <button
                            type="button"
                            disabled={!src.is_enabled}
                            onClick={() => triggerCollect(src)}
                            className="px-2.5 py-1 rounded bg-primary text-on-primary text-xs font-medium disabled:opacity-40"
                          >
                            Thu thập
                          </button>
                        </>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      </main>
    </>
  );
}
