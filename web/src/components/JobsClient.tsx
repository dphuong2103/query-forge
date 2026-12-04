"use client";

import { useState } from "react";

export interface JobRow {
  id: number;
  kind: string;
  state: string;
  queue: string;
  attempt: number;
  max_attempts: number;
  created_at: string;
  errors_count: number;
}

export default function JobsClient({ initialJobs }: { initialJobs: JobRow[] }) {
  const [jobs, setJobs] = useState<JobRow[]>(initialJobs);
  const [notice, setNotice] = useState<string | null>(null);

  async function refresh() {
    const res = await fetch("/api/admin/ops/jobs", { cache: "no-store" });
    if (res.ok) {
      const data = (await res.json()) as { jobs: JobRow[] };
      setJobs(data.jobs || []);
    }
  }

  async function retryJob(id: number) {
    setNotice(null);
    const res = await fetch(`/api/admin/ops/jobs/${id}/retry`, { method: "POST" });
    if (res.ok) {
      setNotice(`Đã đưa job #${id} trở lại hàng đợi thực thi.`);
      await refresh();
    }
  }

  return (
    <>
      <header className="bg-light-surface-card border-b border-light-admin-border px-gutter-lg h-16 flex items-center justify-between">
        <h1 className="font-headline text-xl font-semibold">Hàng đợi Jobs (River / PostgreSQL)</h1>
        <button
          type="button"
          onClick={refresh}
          className="px-3 py-1.5 rounded border border-light-admin-border text-xs font-medium hover:border-primary"
        >
          Làm mới
        </button>
      </header>

      <main className="flex-1 p-gutter-lg flex flex-col gap-gutter-md">
        {notice && (
          <div className="rounded border border-primary-border bg-primary-container px-4 py-2 text-xs text-on-primary-container">
            {notice}
          </div>
        )}
        <div className="bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
          <table className="w-full text-left border-collapse text-xs">
            <thead className="bg-light-admin-surface border-b border-light-admin-border text-light-admin-on-surface-variant">
              <tr>
                <th className="px-4 py-2.5">ID</th>
                <th className="px-3 py-2.5">Kind</th>
                <th className="px-3 py-2.5">Trạng thái</th>
                <th className="px-3 py-2.5">Lần thử</th>
                <th className="px-3 py-2.5">Lỗi</th>
                <th className="px-3 py-2.5">Thời gian tạo</th>
                <th className="px-4 py-2.5 text-right">Hành động</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-light-admin-border font-code">
              {jobs.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-4 py-8 text-center font-sans text-light-admin-on-surface-variant">
                    Chưa có background job nào trong River.
                  </td>
                </tr>
              ) : (
                jobs.map((j) => (
                  <tr key={j.id}>
                    <td className="px-4 py-2.5">#{j.id}</td>
                    <td className="px-3 py-2.5">{j.kind}</td>
                    <td className="px-3 py-2.5">{j.state}</td>
                    <td className="px-3 py-2.5">
                      {j.attempt}/{j.max_attempts}
                    </td>
                    <td className="px-3 py-2.5">{j.errors_count}</td>
                    <td className="px-3 py-2.5">
                      {new Date(j.created_at).toLocaleString("vi-VN")}
                    </td>
                    <td className="px-4 py-2.5 text-right">
                      {(j.state === "discarded" || j.state === "retryable") && (
                        <button
                          type="button"
                          onClick={() => retryJob(j.id)}
                          className="px-2.5 py-1 rounded border border-primary text-primary font-sans font-medium"
                        >
                          Thử lại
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
