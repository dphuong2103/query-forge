"use client";

import Link from "next/link";
import { useState } from "react";

export interface SchedulePayload {
  items: Array<{
    id: string;
    slug: string;
    title: string;
    status: string;
    scheduled_for: string | null;
    published_at: string | null;
    cluster_slug: string;
    cluster_name: string;
  }>;
  today_published: number;
  daily_publish_cap: number;
  auto_publish: boolean;
}

export default function ScheduleClient({ initial }: { initial: SchedulePayload }) {
  const [data, setData] = useState<SchedulePayload>(initial);
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function refresh() {
    const res = await fetch("/api/admin/schedule", { cache: "no-store" });
    if (res.ok) setData((await res.json()) as SchedulePayload);
  }

  async function publishNow(id: string) {
    setNotice(null);
    setError(null);
    const res = await fetch(`/api/admin/articles/${id}/publish`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ idempotency_key: `sched-pub-${id}-${Date.now()}` }),
    });
    const d = (await res.json().catch(() => ({}))) as { error?: string };
    if (!res.ok) {
      setError(d.error || "Xuất bản thất bại");
      return;
    }
    await refresh();
    setNotice("Đã xuất bản thành công.");
  }

  return (
    <>
      <header className="bg-light-surface-card border-b border-light-admin-border px-gutter-lg h-16 flex items-center justify-between">
        <h1 className="font-headline text-xl font-semibold">Lịch xuất bản</h1>
        <div className="flex items-center gap-3 text-xs font-code">
          <span className="px-2.5 py-1 rounded-full bg-light-admin-surface border border-light-admin-border">
            Hôm nay: {data.today_published} / {data.daily_publish_cap} bài
          </span>
          <span className="px-2.5 py-1 rounded-full bg-amber-container text-on-amber-container">
            Auto-publish: {data.auto_publish ? "ON" : "OFF"}
          </span>
        </div>
      </header>

      <main className="flex-1 p-gutter-lg flex flex-col gap-gutter-md">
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

        <div className="bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
          <table className="w-full text-left border-collapse text-xs">
            <thead className="bg-light-admin-surface border-b border-light-admin-border text-light-admin-on-surface-variant">
              <tr>
                <th className="px-4 py-2.5">Bài viết</th>
                <th className="px-3 py-2.5">Cụm</th>
                <th className="px-3 py-2.5">Trạng thái</th>
                <th className="px-3 py-2.5">Thời gian</th>
                <th className="px-4 py-2.5 text-right">Hành động</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-light-admin-border">
              {data.items.length === 0 ? (
                <tr>
                  <td colSpan={5} className="px-4 py-8 text-center text-light-admin-on-surface-variant">
                    Chưa có bài viết sẵn sàng xuất bản hoặc đã xuất bản.
                  </td>
                </tr>
              ) : (
                data.items.map((item) => (
                  <tr key={item.id}>
                    <td className="px-4 py-3 font-medium">
                      {item.status === "published" ? (
                        <Link
                          href={`/${item.cluster_slug}/${item.slug}`}
                          target="_blank"
                          className="text-primary hover:underline"
                        >
                          {item.title}
                        </Link>
                      ) : (
                        item.title
                      )}
                    </td>
                    <td className="px-3 py-3">{item.cluster_name}</td>
                    <td className="px-3 py-3 font-code">{item.status}</td>
                    <td className="px-3 py-3 font-code">
                      {item.published_at
                        ? new Date(item.published_at).toLocaleString("vi-VN")
                        : item.scheduled_for
                          ? new Date(item.scheduled_for).toLocaleString("vi-VN")
                          : "—"}
                    </td>
                    <td className="px-4 py-3 text-right">
                      {item.status !== "published" && (
                        <button
                          type="button"
                          onClick={() => publishNow(item.id)}
                          className="px-2.5 py-1 rounded bg-primary text-on-primary font-medium"
                        >
                          Xuất bản ngay
                        </button>
                      )}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </main>
    </>
  );
}
