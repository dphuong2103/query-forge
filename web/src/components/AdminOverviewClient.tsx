"use client";

import { useState } from "react";
import Link from "next/link";
import type { ClusterRecord, SiteWithSettings } from "@/lib/api";

interface Props {
  backendHealthy: boolean;
  initialSite: SiteWithSettings | null;
  initialClusters: ClusterRecord[];
}

export default function AdminOverviewClient({
  backendHealthy,
  initialSite,
  initialClusters,
}: Props) {
  const [clusters, setClusters] = useState<ClusterRecord[]>(initialClusters);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [draftDomains, setDraftDomains] = useState("");
  const [saving, setSaving] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);

  function startEdit(cluster: ClusterRecord) {
    setEditingId(cluster.id);
    setDraftDomains(cluster.incumbent_domains.join(", "));
    setNotice(null);
  }

  async function saveIncumbents(clusterId: string) {
    setSaving(true);
    setNotice(null);
    try {
      const domains = draftDomains
        .split(/[,\n]/)
        .map((s) => s.trim())
        .filter(Boolean);
      const res = await fetch(`/api/admin/clusters/${clusterId}`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ incumbent_domains: domains }),
      });
      if (!res.ok) {
        const data = (await res.json().catch(() => ({}))) as { error?: string };
        setNotice(data.error || "Cập nhật thất bại");
        return;
      }
      const data = (await res.json()) as { cluster: ClusterRecord };
      setClusters((prev) =>
        prev.map((c) => (c.id === clusterId ? data.cluster : c))
      );
      setEditingId(null);
      setNotice("Đã lưu danh sách tên miền cạnh tranh cho cụm.");
    } finally {
      setSaving(false);
    }
  }

  return (
    <>
      <header className="bg-light-surface-card border-b border-light-admin-border px-gutter-lg h-16 flex items-center justify-between gap-gutter-md">
        <h1 className="font-headline text-xl font-semibold">
          Tổng quan nền tảng
        </h1>
        <div className="flex items-center gap-2">
          <Link
            href="/admin/guide"
            className="px-3 py-1 rounded border border-light-admin-border text-xs font-medium hover:border-primary"
          >
            Hướng dẫn vận hành →
          </Link>
          <span
            className={`px-3 py-1 rounded-full text-xs font-medium border ${
              backendHealthy
                ? "bg-success-container text-on-success-container border-success"
                : "bg-danger-container text-on-danger-container border-danger"
            }`}
          >
            {backendHealthy ? "API & DB: Sẵn sàng" : "API / DB: Không kết nối"}
          </span>
        </div>
      </header>

      <main className="flex-1 p-gutter-lg flex flex-col gap-gutter-lg">
        {initialSite && (
          <section className="grid grid-cols-1 md:grid-cols-4 gap-gutter-md">
            <div className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-1">
              <span className="text-xs text-light-admin-on-surface-variant">
                Chế độ tự xuất bản
              </span>
              <span className="font-code text-lg font-semibold">
                {initialSite.auto_publish ? "ON" : "OFF (Mặc định)"}
              </span>
            </div>
            <div className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-1">
              <span className="text-xs text-light-admin-on-surface-variant">
                Giới hạn xuất bản/ngày
              </span>
              <span className="font-code text-lg font-semibold tabular-nums">
                {initialSite.daily_publish_cap} bài (mục tiêu{" "}
                {initialSite.target_daily_cadence_min}–
                {initialSite.target_daily_cadence_max})
              </span>
            </div>
            <div className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-1">
              <span className="text-xs text-light-admin-on-surface-variant">
                Ngưỡng mở chuyên mục công khai
              </span>
              <span className="font-code text-lg font-semibold tabular-nums">
                ≥ {initialSite.hub_min_published_articles} bài
              </span>
            </div>
            <div className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-1">
              <span className="text-xs text-light-admin-on-surface-variant">
                Ngân sách AI / SERP ngày
              </span>
              <span className="font-code text-lg font-semibold tabular-nums">
                ${initialSite.daily_ai_budget_usd.toFixed(2)} / $
                {initialSite.daily_serp_budget_usd.toFixed(2)}
              </span>
            </div>
          </section>
        )}

        <section className="bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
          <div className="px-gutter-md py-gutter-sm border-b border-light-admin-border flex items-center justify-between">
            <div>
              <h2 className="font-headline text-base font-semibold">
                4 Cụm chủ đề Pilot &amp; Tên miền cạnh tranh (Incumbents)
              </h2>
              {initialSite && (
                <p className="text-xs text-light-admin-on-surface-variant">
                  Phạm vi tên miền: {initialSite.umbrella_description}
                </p>
              )}
            </div>
            {notice && (
              <span className="text-xs text-primary font-medium">{notice}</span>
            )}
          </div>

          <div className="overflow-x-auto">
            <table className="w-full text-left border-collapse text-sm">
              <thead className="bg-light-admin-surface border-b border-light-admin-border text-xs text-light-admin-on-surface-variant">
                <tr>
                  <th className="px-gutter-md py-2">Cụm</th>
                  <th className="px-gutter-md py-2">Slug</th>
                  <th className="px-gutter-md py-2">Trạng thái</th>
                  <th className="px-gutter-md py-2">Bài xuất bản</th>
                  <th className="px-gutter-md py-2">Tên miền cạnh tranh (SERP gap)</th>
                  <th className="px-gutter-md py-2 text-right">Hành động</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-light-admin-border">
                {clusters.map((cluster) => (
                  <tr key={cluster.id}>
                    <td className="px-gutter-md py-3 font-medium">
                      {cluster.name}
                    </td>
                    <td className="px-gutter-md py-3 font-code text-xs text-light-admin-on-surface-variant">
                      /{cluster.slug}/
                    </td>
                    <td className="px-gutter-md py-3">
                      <span className="px-2 py-0.5 rounded-full text-xs bg-primary-container text-on-primary-container border border-primary-border">
                        {cluster.status}
                      </span>
                    </td>
                    <td className="px-gutter-md py-3 font-code text-xs tabular-nums">
                      {cluster.published_article_count} / {cluster.min_published_articles}
                    </td>
                    <td className="px-gutter-md py-3">
                      {editingId === cluster.id ? (
                        <input
                          type="text"
                          value={draftDomains}
                          onChange={(e) => setDraftDomains(e.target.value)}
                          className="w-full rounded border border-primary px-2 py-1 font-code text-xs"
                          placeholder="azdigi.com, vietnix.vn, matbao.net"
                        />
                      ) : (
                        <span className="font-code text-xs text-light-admin-on-surface-variant">
                          {cluster.incumbent_domains.join(", ") || "—"}
                        </span>
                      )}
                    </td>
                    <td className="px-gutter-md py-3 text-right whitespace-nowrap">
                      {editingId === cluster.id ? (
                        <div className="inline-flex gap-2">
                          <button
                            type="button"
                            disabled={saving}
                            onClick={() => saveIncumbents(cluster.id)}
                            className="px-2.5 py-1 rounded bg-primary text-on-primary text-xs font-medium"
                          >
                            Lưu
                          </button>
                          <button
                            type="button"
                            onClick={() => setEditingId(null)}
                            className="px-2.5 py-1 rounded border border-light-admin-border text-xs"
                          >
                            Hủy
                          </button>
                        </div>
                      ) : (
                        <button
                          type="button"
                          onClick={() => startEdit(cluster)}
                          className="px-2.5 py-1 rounded border border-light-admin-border text-xs hover:border-primary"
                        >
                          Sửa incumbents
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      </main>
    </>
  );
}
