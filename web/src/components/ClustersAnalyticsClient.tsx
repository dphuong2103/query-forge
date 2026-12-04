"use client";

import { useState } from "react";

export interface ClusterAnalyticsRow {
  cluster_id: string;
  cluster_slug: string;
  cluster_name: string;
  total_published: number;
  eligible_articles: number;
  indexation_rate_pct: number;
  impressions: number;
  impressions_per_article: number;
  wow_impression_growth_pct: number;
  clicks: number;
  ctr_pct: number;
  avg_position: number;
  pct_top20: number;
  pct_top10: number;
  affiliate_outbound_clicks: number;
  affiliate_ctr_pct: number;
  affiliate_revenue_usd: number;
  avg_review_minutes: number;
  avg_cost_per_article_usd: number;
  decision: "SCALE" | "WATCH" | "KILL";
  decision_rationale: string;
}

export interface ClusterAnalyticsPayload {
  window: "day60" | "day90";
  min_age_days: number;
  allowed_decisions: string[];
  kill_allowed: boolean;
  gsc_caveat: string;
  kpis: {
    total_published: number;
    total_impressions: number;
    total_clicks: number;
    affiliate_revenue_usd: number;
  };
  clusters: ClusterAnalyticsRow[];
}

export interface PublishedArticleOption {
  id: string;
  title: string;
  cluster_name: string;
}

export default function ClustersAnalyticsClient({
  initial,
  publishedArticles = [],
}: {
  initial: ClusterAnalyticsPayload;
  publishedArticles?: PublishedArticleOption[];
}) {
  const [data, setData] = useState<ClusterAnalyticsPayload>(initial);
  const [loading, setLoading] = useState(false);
  const [articleId, setArticleId] = useState(publishedArticles[0]?.id || "");
  const [metricDate, setMetricDate] = useState(
    new Date().toISOString().slice(0, 10)
  );
  const [indexed, setIndexed] = useState(true);
  const [impressions, setImpressions] = useState(120);
  const [clicks, setClicks] = useState(8);
  const [avgPosition, setAvgPosition] = useState(11.4);
  const [affClicks, setAffClicks] = useState(3);
  const [affConversions, setAffConversions] = useState(0);
  const [affRevenue, setAffRevenue] = useState(0);
  const [savingMetric, setSavingMetric] = useState(false);
  const [metricMsg, setMetricMsg] = useState<string | null>(null);
  const [metricErr, setMetricErr] = useState<string | null>(null);

  async function switchWindow(win: "day60" | "day90") {
    setLoading(true);
    try {
      const res = await fetch(`/api/admin/analytics/clusters?window=${win}`, {
        cache: "no-store",
      });
      if (res.ok) {
        setData((await res.json()) as ClusterAnalyticsPayload);
      }
    } finally {
      setLoading(false);
    }
  }

  async function submitMetric(e: React.FormEvent) {
    e.preventDefault();
    if (!articleId) return;
    setSavingMetric(true);
    setMetricMsg(null);
    setMetricErr(null);
    try {
      const res = await fetch("/api/admin/analytics/metrics", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          article_id: articleId,
          metric_date: metricDate,
          indexed,
          impressions: Number(impressions) || 0,
          clicks: Number(clicks) || 0,
          avg_position: Number(avgPosition) || 0,
          affiliate_outbound_clicks: Number(affClicks) || 0,
          affiliate_conversions: Number(affConversions) || 0,
          affiliate_revenue_usd: Number(affRevenue) || 0,
        }),
      });
      const d = (await res.json().catch(() => ({}))) as { error?: string };
      if (!res.ok) {
        setMetricErr(d.error || "Không thể lưu chỉ số GSC / Affiliate");
        return;
      }
      await switchWindow(data.window);
      setMetricMsg("Đã ghi nhận chỉ số và cập nhật đánh giá cụm chủ đề.");
    } finally {
      setSavingMetric(false);
    }
  }

  return (
    <>
      <header className="bg-light-surface-card border-b border-light-admin-border px-gutter-lg h-16 flex items-center justify-between gap-4">
        <div className="flex items-center gap-2 flex-wrap">
          <h1 className="font-headline text-xl font-semibold">
            Hiệu quả theo cụm chủ đề
          </h1>
          <span className="px-2 py-0.5 rounded bg-primary-container text-on-primary-container border border-primary-border font-code text-[11px]">
            [Google Search Console]
          </span>
          <span className="px-2 py-0.5 rounded bg-amber-container text-on-amber-container font-code text-[11px]">
            [Affiliate]
          </span>
        </div>

        <div className="inline-flex rounded border border-light-admin-border bg-light-admin-surface p-0.5 text-xs">
          <button
            type="button"
            disabled={loading}
            onClick={() => switchWindow("day60")}
            className={`px-3 py-1 rounded font-medium ${
              data.window === "day60"
                ? "bg-primary text-on-primary"
                : "text-light-admin-on-surface-variant"
            }`}
          >
            Ngày 60 (Chỉ báo sớm · ≥ 21 ngày)
          </button>
          <button
            type="button"
            disabled={loading}
            onClick={() => switchWindow("day90")}
            className={`px-3 py-1 rounded font-medium ${
              data.window === "day90"
                ? "bg-primary text-on-primary"
                : "text-light-admin-on-surface-variant"
            }`}
          >
            Ngày 90 (SCALE / WATCH / KILL · ≥ 30 ngày)
          </button>
        </div>
      </header>

      <main className="flex-1 p-gutter-lg flex flex-col gap-gutter-lg">
        <p className="text-xs text-light-admin-on-surface-variant bg-light-surface-card border border-light-admin-border rounded px-3 py-2">
          {data.gsc_caveat} Chỉ đánh giá bài viết đã xuất bản tối thiểu{" "}
          <strong className="font-code">{data.min_age_days} ngày</strong>.
        </p>

        {/* KPI Row */}
        <section className="grid grid-cols-2 md:grid-cols-4 gap-gutter-md">
          <div className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md">
            <div className="text-xs text-light-admin-on-surface-variant">Tổng bài xuất bản</div>
            <div className="font-display text-2xl font-bold tabular-nums mt-1">
              {data.kpis.total_published}
            </div>
          </div>
          <div className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md">
            <div className="text-xs text-light-admin-on-surface-variant">Tổng lượt hiển thị [GSC]</div>
            <div className="font-display text-2xl font-bold tabular-nums mt-1">
              {data.kpis.total_impressions.toLocaleString("vi-VN")}
            </div>
          </div>
          <div className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md">
            <div className="text-xs text-light-admin-on-surface-variant">Tổng click [GSC]</div>
            <div className="font-display text-2xl font-bold text-primary tabular-nums mt-1">
              {data.kpis.total_clicks.toLocaleString("vi-VN")}
            </div>
          </div>
          <div className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md">
            <div className="text-xs text-light-admin-on-surface-variant">Doanh thu [Affiliate]</div>
            <div className="font-display text-2xl font-bold text-success tabular-nums mt-1">
              ${data.kpis.affiliate_revenue_usd.toFixed(2)}
            </div>
          </div>
        </section>

        {/* Main Table + Decision Gate Panel */}
        <section className="grid grid-cols-12 gap-gutter-lg items-start">
          <div className="col-span-12 xl:col-span-8 bg-light-surface-card border border-light-admin-border rounded-lg overflow-x-auto">
            <table className="w-full text-left border-collapse text-xs tabular-nums">
              <thead className="bg-light-admin-surface border-b border-light-admin-border text-light-admin-on-surface-variant">
                <tr>
                  <th className="px-3 py-2.5">Cụm</th>
                  <th className="px-2 py-2.5 text-right">Bài (Đủ tuổi)</th>
                  <th className="px-2 py-2.5 text-right">Index %</th>
                  <th className="px-2 py-2.5 text-right">Impr/bài</th>
                  <th className="px-2 py-2.5 text-right">WoW %</th>
                  <th className="px-2 py-2.5 text-right">Click / CTR</th>
                  {data.window === "day90" && (
                    <th className="px-2 py-2.5 text-right">% Top 10</th>
                  )}
                  <th className="px-2 py-2.5 text-right">Aff CTR / DT</th>
                  <th className="px-2 py-2.5 text-right">Review / Chi phí</th>
                  <th className="px-3 py-2.5 text-right">Đề xuất</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-light-admin-border">
                {data.clusters.map((c) => (
                  <tr key={c.cluster_id} title={c.decision_rationale}>
                    <td className="px-3 py-3 font-medium">{c.cluster_name}</td>
                    <td className="px-2 py-3 text-right font-code">
                      {c.total_published} ({c.eligible_articles})
                    </td>
                    <td className="px-2 py-3 text-right font-code">
                      {c.indexation_rate_pct.toFixed(0)}%
                    </td>
                    <td className="px-2 py-3 text-right font-code">
                      {c.impressions_per_article.toFixed(1)}
                    </td>
                    <td className="px-2 py-3 text-right font-code">
                      {c.wow_impression_growth_pct >= 0 ? "+" : ""}
                      {c.wow_impression_growth_pct.toFixed(1)}%
                    </td>
                    <td className="px-2 py-3 text-right font-code">
                      {c.clicks} ({c.ctr_pct.toFixed(1)}%)
                    </td>
                    {data.window === "day90" && (
                      <td className="px-2 py-3 text-right font-code">
                        {c.pct_top10.toFixed(0)}%
                      </td>
                    )}
                    <td className="px-2 py-3 text-right font-code">
                      {c.affiliate_ctr_pct.toFixed(1)}% / ${c.affiliate_revenue_usd.toFixed(0)}
                    </td>
                    <td className="px-2 py-3 text-right font-code">
                      {c.avg_review_minutes.toFixed(0)}p / ${c.avg_cost_per_article_usd.toFixed(3)}
                    </td>
                    <td className="px-3 py-3 text-right">
                      <span
                        className={`px-2 py-0.5 rounded-full font-semibold ${
                          c.decision === "SCALE"
                            ? "bg-success-container text-on-success-container"
                            : c.decision === "KILL"
                              ? "bg-danger-container text-on-danger-container"
                              : "bg-amber-container text-on-amber-container"
                        }`}
                      >
                        {c.decision}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <aside className="col-span-12 xl:col-span-4 bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-3 text-xs">
            <h2 className="font-headline text-sm font-semibold">
              {data.window === "day60"
                ? "Quy tắc Ngày 60 (Chỉ báo sớm)"
                : "Quy tắc Ngày 90 (SCALE / WATCH / KILL)"}
            </h2>

            {data.window === "day60" ? (
              <div className="rounded border border-primary-border bg-primary-container p-3 flex flex-col gap-1.5 text-on-primary-container">
                <strong>Chỉ cho phép SCALE hoặc WATCH — không KILL trước Ngày 90</strong>
                <p className="text-light-admin-on-surface-variant">
                  Tên miền mới cần 3–6 tháng để xây độ tin cậy. Ngày 60 chỉ đánh giá trên chỉ báo sớm (Index ≥ 80%, ≥ 40% bài có hiển thị, tăng trưởng WoW dương, thời gian review ≤ 20 phút/bài) và không áp ngưỡng thứ hạng Top 20.
                </p>
              </div>
            ) : (
              <div className="rounded border border-danger bg-danger-container p-3 flex flex-col gap-1.5 text-on-danger-container">
                <strong>Hành động khi KILL (từ Ngày 90)</strong>
                <p>
                  Dừng xuất bản bài mới trong cụm, gộp hoặc gắn <code>noindex</code> các trang mỏng không có lượt hiển thị, và chuyển ngân sách sang các cụm SCALE.
                </p>
              </div>
            )}

            <div className="flex flex-col gap-2 border-t border-light-admin-border pt-2">
              {data.clusters.map((c) => (
                <div key={c.cluster_id} className="border border-light-admin-border rounded p-2.5 flex flex-col gap-1">
                  <div className="flex justify-between font-medium">
                    <span>{c.cluster_name}</span>
                    <span className="font-code">{c.decision}</span>
                  </div>
                  <p className="text-[11px] text-light-admin-on-surface-variant">
                    {c.decision_rationale}
                  </p>
                </div>
              ))}
            </div>
          </aside>
        </section>

        {/* Manual GSC / Affiliate Metrics Entry Form */}
        <section className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="font-headline text-sm font-semibold">
              Ghi nhận chỉ số GSC / Affiliate hàng ngày
            </h2>
            <span className="text-[11px] text-light-admin-on-surface-variant">
              Cập nhật thủ công số liệu từ Google Search Console &amp; dashboard Affiliate
            </span>
          </div>

          {metricMsg && (
            <div className="rounded border border-primary-border bg-primary-container px-3 py-2 text-xs text-on-primary-container">
              {metricMsg}
            </div>
          )}
          {metricErr && (
            <div className="rounded border border-danger bg-danger-container px-3 py-2 text-xs text-on-danger-container">
              {metricErr}
            </div>
          )}

          {publishedArticles.length === 0 ? (
            <p className="text-xs text-light-admin-on-surface-variant">
              Chưa có bài viết đã xuất bản để ghi nhận chỉ số.
            </p>
          ) : (
            <form
              onSubmit={submitMetric}
              className="grid grid-cols-2 md:grid-cols-12 gap-2.5 text-xs items-end"
            >
              <label className="col-span-2 md:col-span-4 flex flex-col gap-1">
                <span className="font-medium">Bài viết đã xuất bản</span>
                <select
                  value={articleId}
                  onChange={(e) => setArticleId(e.target.value)}
                  className="rounded border border-light-admin-border px-2 py-1.5"
                >
                  {publishedArticles.map((a) => (
                    <option key={a.id} value={a.id}>
                      [{a.cluster_name}] {a.title}
                    </option>
                  ))}
                </select>
              </label>

              <label className="col-span-1 md:col-span-2 flex flex-col gap-1">
                <span className="font-medium">Ngày</span>
                <input
                  type="date"
                  required
                  value={metricDate}
                  onChange={(e) => setMetricDate(e.target.value)}
                  className="rounded border border-light-admin-border px-2 py-1.5 font-code"
                />
              </label>

              <label className="col-span-1 md:col-span-1 flex flex-col gap-1">
                <span className="font-medium">Impr</span>
                <input
                  type="number"
                  min={0}
                  value={impressions}
                  onChange={(e) => setImpressions(Number(e.target.value))}
                  className="rounded border border-light-admin-border px-2 py-1.5 font-code"
                />
              </label>

              <label className="col-span-1 md:col-span-1 flex flex-col gap-1">
                <span className="font-medium">Clicks</span>
                <input
                  type="number"
                  min={0}
                  value={clicks}
                  onChange={(e) => setClicks(Number(e.target.value))}
                  className="rounded border border-light-admin-border px-2 py-1.5 font-code"
                />
              </label>

              <label className="col-span-1 md:col-span-1 flex flex-col gap-1">
                <span className="font-medium">Vị trí</span>
                <input
                  type="number"
                  min={0}
                  step="0.1"
                  value={avgPosition}
                  onChange={(e) => setAvgPosition(Number(e.target.value))}
                  className="rounded border border-light-admin-border px-2 py-1.5 font-code"
                />
              </label>

              <label className="col-span-1 md:col-span-1 flex flex-col gap-1">
                <span className="font-medium">Aff Click</span>
                <input
                  type="number"
                  min={0}
                  value={affClicks}
                  onChange={(e) => setAffClicks(Number(e.target.value))}
                  className="rounded border border-light-admin-border px-2 py-1.5 font-code"
                />
              </label>

              <label className="col-span-1 md:col-span-1 flex flex-col gap-1">
                <span className="font-medium">Aff USD</span>
                <input
                  type="number"
                  min={0}
                  step="0.01"
                  value={affRevenue}
                  onChange={(e) => setAffRevenue(Number(e.target.value))}
                  className="rounded border border-light-admin-border px-2 py-1.5 font-code"
                />
              </label>

              <div className="col-span-2 md:col-span-1 flex flex-col gap-1">
                <label className="flex items-center gap-1.5 text-[11px]">
                  <input
                    type="checkbox"
                    checked={indexed}
                    onChange={(e) => setIndexed(e.target.checked)}
                  />
                  Indexed
                </label>
                <button
                  type="submit"
                  disabled={savingMetric}
                  className="py-1.5 px-2.5 rounded bg-primary text-on-primary font-semibold disabled:opacity-50"
                >
                  {savingMetric ? "..." : "Lưu"}
                </button>
              </div>
              <input
                type="hidden"
                value={affConversions}
                onChange={(e) => setAffConversions(Number(e.target.value))}
              />
            </form>
          )}
        </section>
      </main>
    </>
  );
}
