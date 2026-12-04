"use client";

import { FormEvent, useState } from "react";
import type { SiteWithSettings } from "@/lib/api";

export default function SettingsClient({
  initialSite,
}: {
  initialSite: SiteWithSettings | null;
}) {
  const [autoPublish, setAutoPublish] = useState(
    initialSite?.auto_publish ?? false
  );
  const [dailyCap, setDailyCap] = useState(initialSite?.daily_publish_cap ?? 5);
  const [cadenceMin, setCadenceMin] = useState(
    initialSite?.target_daily_cadence_min ?? 1.0
  );
  const [cadenceMax, setCadenceMax] = useState(
    initialSite?.target_daily_cadence_max ?? 1.5
  );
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

  async function handleSave(e: FormEvent) {
    e.preventDefault();
    if (!initialSite) return;
    setNotice(null);
    setError(null);
    const res = await fetch(`/api/admin/sites/${initialSite.id}/settings`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        auto_publish: autoPublish,
        daily_publish_cap: Number(dailyCap),
        target_daily_cadence_min: Number(cadenceMin),
        target_daily_cadence_max: Number(cadenceMax),
        hub_min_published_articles: Number(hubMin),
        daily_ai_budget_usd: Number(dailyAI),
        daily_serp_budget_usd: Number(dailySERP),
        per_job_ai_budget_usd: Number(perJobAI),
      }),
    });
    const d = (await res.json().catch(() => ({}))) as { error?: string };
    if (!res.ok) {
      setError(d.error || "Lưu cấu hình thất bại");
      return;
    }
    setNotice("Đã lưu cấu hình vận hành và giới hạn an toàn.");
  }

  return (
    <>
      <header className="bg-light-surface-card border-b border-light-admin-border px-gutter-lg h-16 flex items-center justify-between">
        <h1 className="font-headline text-xl font-semibold">Cấu hình vận hành &amp; An toàn</h1>
      </header>

      <main className="flex-1 p-gutter-lg max-w-2xl">
        {notice && (
          <div className="mb-4 rounded border border-primary-border bg-primary-container px-4 py-2 text-xs text-on-primary-container">
            {notice}
          </div>
        )}
        {error && (
          <div className="mb-4 rounded border border-danger bg-danger-container px-4 py-2 text-xs text-on-danger-container">
            {error}
          </div>
        )}

        <form
          onSubmit={handleSave}
          className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-lg flex flex-col gap-4 text-sm"
        >
          <label className="flex items-center justify-between gap-4">
            <div>
              <div className="font-medium">Tự động xuất bản (Auto-Publish)</div>
              <div className="text-xs text-light-admin-on-surface-variant">
                Khuyến nghị luôn TẮT trong giai đoạn 90 ngày pilot.
              </div>
            </div>
            <input
              type="checkbox"
              checked={autoPublish}
              onChange={(e) => setAutoPublish(e.target.checked)}
              className="rounded border-light-admin-border text-primary"
            />
          </label>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <label className="flex flex-col gap-1 text-xs">
              <span className="font-medium">Giới hạn xuất bản tối đa / ngày (Hard Cap)</span>
              <input
                type="number"
                min={1}
                max={50}
                value={dailyCap}
                onChange={(e) => setDailyCap(Number(e.target.value))}
                className="rounded border border-light-admin-border px-3 py-2 font-code"
              />
            </label>
            <label className="flex flex-col gap-1 text-xs">
              <span className="font-medium">Ngưỡng mở chuyên mục công khai (bài)</span>
              <input
                type="number"
                min={1}
                value={hubMin}
                onChange={(e) => setHubMin(Number(e.target.value))}
                className="rounded border border-light-admin-border px-3 py-2 font-code"
              />
            </label>
            <label className="flex flex-col gap-1 text-xs">
              <span className="font-medium">Nhịp xuất bản mục tiêu tối thiểu / ngày</span>
              <input
                type="number"
                step="0.1"
                value={cadenceMin}
                onChange={(e) => setCadenceMin(Number(e.target.value))}
                className="rounded border border-light-admin-border px-3 py-2 font-code"
              />
            </label>
            <label className="flex flex-col gap-1 text-xs">
              <span className="font-medium">Nhịp xuất bản mục tiêu tối đa / ngày</span>
              <input
                type="number"
                step="0.1"
                value={cadenceMax}
                onChange={(e) => setCadenceMax(Number(e.target.value))}
                className="rounded border border-light-admin-border px-3 py-2 font-code"
              />
            </label>
            <label className="flex flex-col gap-1 text-xs">
              <span className="font-medium">Ngân sách AI tối đa / ngày (USD)</span>
              <input
                type="number"
                step="0.5"
                min={0}
                value={dailyAI}
                onChange={(e) => setDailyAI(Number(e.target.value))}
                className="rounded border border-light-admin-border px-3 py-2 font-code"
              />
            </label>
            <label className="flex flex-col gap-1 text-xs">
              <span className="font-medium">Ngân sách SERP tối đa / ngày (USD)</span>
              <input
                type="number"
                step="0.5"
                min={0}
                value={dailySERP}
                onChange={(e) => setDailySERP(Number(e.target.value))}
                className="rounded border border-light-admin-border px-3 py-2 font-code"
              />
            </label>
            <label className="flex flex-col gap-1 text-xs">
              <span className="font-medium">Trần chi phí AI / 1 job (USD)</span>
              <input
                type="number"
                step="0.1"
                min={0}
                value={perJobAI}
                onChange={(e) => setPerJobAI(Number(e.target.value))}
                className="rounded border border-light-admin-border px-3 py-2 font-code"
              />
            </label>
          </div>

          <button
            type="submit"
            className="w-fit px-4 py-2 rounded bg-primary text-on-primary text-xs font-semibold"
          >
            Lưu cấu hình
          </button>
        </form>
      </main>
    </>
  );
}
