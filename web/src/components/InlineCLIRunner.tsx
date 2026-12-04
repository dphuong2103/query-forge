"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import type { CLIProviderView } from "@/components/CLIRunnerClient";

export interface InlineCLIRunRow {
  id: string;
  handoff_job_id: string;
  provider_id: string;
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
  error_message: string;
}

export default function InlineCLIRunner({
  handoffJobId,
  initialRun = null,
  title,
  nextStepHref,
  nextStepLabel,
  onCompleted,
}: {
  handoffJobId: string;
  initialRun?: InlineCLIRunRow | null;
  title: string;
  nextStepHref: string;
  nextStepLabel: string;
  onCompleted?: () => void;
}) {
  const [providers, setProviders] = useState<CLIProviderView[]>([]);
  const [providerId, setProviderId] = useState<string>("codex");
  const [run, setRun] = useState<InlineCLIRunRow | null>(initialRun);
  const [starting, setStarting] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    fetch("/api/admin/cli/providers", { cache: "no-store" })
      .then((r) => (r.ok ? r.json() : null))
      .then((d: { providers?: CLIProviderView[] } | null) => {
        if (!active || !d?.providers) return;
        setProviders(d.providers);
        const ready =
          d.providers.find((p) => p.enabled && p.installed && p.authenticated) ||
          d.providers.find((p) => p.enabled && p.installed);
        if (ready) setProviderId(ready.id);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, []);

  useEffect(() => {
    setRun(initialRun || null);
    setErr(null);
  }, [handoffJobId, initialRun]);

  useEffect(() => {
    if (
      !run ||
      (run.status !== "queued" &&
        run.status !== "running" &&
        run.status !== "importing")
    ) {
      return;
    }
    const timer = setInterval(async () => {
      const res = await fetch(`/api/admin/cli/runs/${run.id}`, {
        cache: "no-store",
      });
      if (!res.ok) return;
      const d = (await res.json()) as { run?: InlineCLIRunRow };
      if (!d.run) return;
      setRun(d.run);
      if (d.run.status === "completed") {
        onCompleted?.();
      } else if (d.run.status === "failed") {
        setErr(d.run.error_message || "Tiến trình CLI gặp lỗi");
      }
    }, 2000);
    return () => clearInterval(timer);
  }, [run, onCompleted]);

  const runnable = providers.filter((p) => p.enabled && p.installed);
  const inFlight =
    run?.status === "queued" ||
    run?.status === "running" ||
    run?.status === "importing";

  async function startRun() {
    setErr(null);
    setStarting(true);
    try {
      const res = await fetch(
        `/api/admin/handoff/jobs/${handoffJobId}/run-cli`,
        {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ provider_id: providerId }),
        }
      );
      const d = (await res.json().catch(() => ({}))) as {
        error?: string;
        run?: InlineCLIRunRow;
      };
      if (!res.ok || !d.run) {
        setErr(d.error || "Không thể khởi chạy CLI");
        return;
      }
      setRun(d.run);
    } finally {
      setStarting(false);
    }
  }

  async function cancelRun() {
    if (!run) return;
    const res = await fetch(`/api/admin/cli/runs/${run.id}/cancel`, {
      method: "POST",
    });
    const d = (await res.json().catch(() => ({}))) as { run?: InlineCLIRunRow };
    if (d.run) setRun(d.run);
  }

  return (
    <div className="rounded-lg border-2 border-primary bg-light-surface-card p-3 flex flex-col gap-2.5 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="font-semibold text-light-admin-on-surface">
          {title}
        </span>
        <Link
          href="/admin/handoff"
          className="text-[11px] text-light-admin-on-surface-variant hover:text-primary hover:underline"
        >
          Xem chi tiết Prompt Pack →
        </Link>
      </div>

      {run?.status === "completed" ? (
        <div className="rounded border border-success bg-success-container px-3 py-2.5 text-on-success-container flex flex-wrap items-center justify-between gap-2">
          <span className="font-medium">
            ✓ AI đã chạy xong và tự động lưu kết quả!
          </span>
          <Link
            href={nextStepHref}
            className="px-3 py-1.5 rounded bg-success text-on-success font-semibold shrink-0"
          >
            {nextStepLabel} →
          </Link>
        </div>
      ) : (
        <div className="flex flex-wrap items-center gap-2">
          {runnable.length > 0 ? (
            <>
              <select
                value={providerId}
                onChange={(e) => setProviderId(e.target.value)}
                disabled={inFlight}
                className="rounded border border-light-admin-border bg-light-admin-surface px-2.5 py-1.5 text-xs"
              >
                {runnable.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.display_name}
                    {p.authenticated ? " ✓" : " (chưa đăng nhập)"}
                  </option>
                ))}
              </select>
              <button
                type="button"
                disabled={starting || inFlight}
                onClick={startRun}
                className="px-3.5 py-1.5 rounded bg-primary text-on-primary font-semibold disabled:opacity-40"
              >
                {starting
                  ? "Đang gửi..."
                  : inFlight
                    ? "AI đang xử lý..."
                    : "Chạy ngay bằng AI CLI"}
              </button>
              {inFlight && (
                <button
                  type="button"
                  onClick={cancelRun}
                  className="px-2.5 py-1.5 rounded border border-danger text-danger font-medium"
                >
                  Hủy
                </button>
              )}
            </>
          ) : (
            <div className="flex flex-wrap items-center gap-2">
              <Link
                href="/admin/cli"
                className="px-3 py-1.5 rounded bg-primary text-on-primary font-semibold"
              >
                Đăng nhập AI CLI (Codex / Claude / Gemini) →
              </Link>
              <Link
                href="/admin/handoff"
                className="px-3 py-1.5 rounded border border-light-admin-border font-medium"
              >
                Hoặc copy Prompt Pack thủ công
              </Link>
            </div>
          )}
        </div>
      )}

      {run?.status === "needs_attention" && (
        <div className="rounded border border-amber-500/40 bg-amber-container px-3 py-2.5 text-on-amber-container flex flex-col gap-1">
          <div className="font-semibold">
            ⚠️ AI báo thiếu dữ liệu hoặc cần bạn kiểm tra:
          </div>
          <p>{run.error_message}</p>
        </div>
      )}

      {err && (
        <div className="rounded border border-danger bg-danger-container px-2.5 py-1.5 text-[11px] text-on-danger-container">
          {err}
        </div>
      )}

      {run && run.status !== "completed" && (
        <pre className="max-h-32 overflow-auto rounded bg-[#141414] text-[#F3F1EC] p-2 font-code text-[11px] whitespace-pre-wrap">
          {run.log_output || "Đang chờ AI phản hồi..."}
        </pre>
      )}
    </div>
  );
}
