"use client";

import { useState, FormEvent } from "react";
import { useRouter } from "next/navigation";

export default function AdminLoginPage() {
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setLoading(true);
    try {
      const res = await fetch("/api/admin/auth/login", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email, password }),
      });
      if (!res.ok) {
        const data = (await res.json().catch(() => ({}))) as { error?: string };
        setError(data.error || "Đăng nhập không thành công");
        return;
      }
      router.push("/admin");
      router.refresh();
    } catch {
      setError("Không thể kết nối máy chủ API");
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="min-h-screen bg-light-admin-surface text-light-admin-on-surface flex items-center justify-center p-gutter-lg">
      <div className="w-full max-w-md bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-xl flex flex-col gap-gutter-lg">
        <div className="flex flex-col gap-1">
          <div className="flex items-center gap-2">
            <span className="inline-flex items-center justify-center w-7 h-7 rounded bg-primary text-on-primary text-xs font-bold">
              QF
            </span>
            <span className="font-headline text-base font-semibold">
              QueryForge Studio
            </span>
          </div>
          <h1 className="text-xl font-bold mt-2">Đăng nhập quản trị</h1>
          <p className="text-sm text-light-admin-on-surface-variant">
            Sử dụng tài khoản biên tập viên để truy cập quy trình SEO và xuất bản.
          </p>
        </div>

        <form onSubmit={handleSubmit} className="flex flex-col gap-gutter-md">
          <label className="flex flex-col gap-1 text-sm font-medium">
            <span>Email</span>
            <input
              type="email"
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="admin@hoidungcho.com"
              className="rounded border border-light-admin-border bg-light-admin-surface px-3 py-2 text-sm focus:bg-light-surface-card focus:border-primary focus:outline-none"
            />
          </label>

          <label className="flex flex-col gap-1 text-sm font-medium">
            <span>Mật khẩu</span>
            <input
              type="password"
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="••••••••"
              className="rounded border border-light-admin-border bg-light-admin-surface px-3 py-2 text-sm focus:bg-light-surface-card focus:border-primary focus:outline-none"
            />
          </label>

          {error && (
            <div className="rounded border border-danger bg-danger-container px-3 py-2 text-xs text-on-danger-container">
              {error}
            </div>
          )}

          <button
            type="submit"
            disabled={loading}
            className="rounded bg-primary text-on-primary py-2 px-4 text-sm font-semibold hover:opacity-95 disabled:opacity-60 transition-opacity"
          >
            {loading ? "Đang đăng nhập..." : "Đăng nhập"}
          </button>
        </form>
      </div>
    </div>
  );
}
