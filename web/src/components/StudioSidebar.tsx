"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";

interface StudioSidebarProps {
  adminName: string;
  adminRole: string;
  siteLabel: string;
}

const navGroups = [
  {
    label: "Pipeline",
    items: [
      { href: "/admin", label: "Tổng quan" },
      { href: "/admin/sources", label: "Nguồn dữ liệu" },
      { href: "/admin/topics", label: "Chủ đề & SEO" },
      { href: "/admin/clusters", label: "Hiệu quả theo cụm" },
      { href: "/admin/handoff", label: "Handoff LLM" },
      { href: "/admin/research", label: "Báo cáo nghiên cứu" },
    ],
  },
  {
    label: "Biên tập",
    items: [
      { href: "/admin/articles", label: "Bài viết & Duyệt" },
      { href: "/admin/comments", label: "Bình luận & Duyệt" },
      { href: "/admin/schedule", label: "Lịch xuất bản" },
    ],
  },
  {
    label: "Vận hành",
    items: [
      { href: "/admin/jobs", label: "Hàng đợi Jobs" },
      { href: "/admin/costs", label: "AI & Chi phí" },
      { href: "/admin/settings", label: "Cấu hình" },
    ],
  },
];

export default function StudioSidebar({
  adminName,
  adminRole,
  siteLabel,
}: StudioSidebarProps) {
  const pathname = usePathname();
  const router = useRouter();

  const initials = adminName
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((s) => s[0]?.toUpperCase() || "")
    .join("");

  async function handleLogout() {
    await fetch("/api/admin/auth/logout", { method: "POST" });
    router.push("/admin/login");
    router.refresh();
  }

  return (
    <aside className="w-[240px] shrink-0 bg-light-surface-card border-r border-light-admin-border min-h-screen flex flex-col justify-between p-gutter-md">
      <div className="flex flex-col gap-gutter-lg">
        <div className="flex flex-col gap-gutter-sm">
          <div className="flex items-center gap-gutter-sm px-1">
            <span className="inline-flex items-center justify-center w-7 h-7 rounded bg-primary text-on-primary text-xs font-bold">
              QF
            </span>
            <span className="font-headline text-sm font-semibold">
              QueryForge Studio
            </span>
          </div>

          <div className="w-full flex items-center justify-between px-2.5 py-1.5 rounded border border-light-admin-border bg-light-admin-surface text-xs font-medium">
            <span>{siteLabel}</span>
          </div>
        </div>

        <nav aria-label="Điều hướng quản trị" className="flex flex-col gap-gutter-lg">
          {navGroups.map((group) => (
            <div key={group.label} className="flex flex-col gap-1">
              <span className="px-2 text-[11px] font-semibold uppercase tracking-wider text-light-admin-on-surface-variant">
                {group.label}
              </span>
              {group.items.map((item) => {
                const active = pathname === item.href;
                return (
                  <Link
                    key={item.href}
                    href={item.href}
                    className={`px-2.5 py-1.5 rounded text-sm font-medium transition-colors ${
                      active
                        ? "bg-primary-container text-on-primary-container border border-primary-border"
                        : "text-light-admin-on-surface-variant hover:bg-light-admin-surface hover:text-light-admin-on-surface"
                    }`}
                  >
                    {item.label}
                  </Link>
                );
              })}
            </div>
          ))}
        </nav>
      </div>

      <div className="pt-gutter-md border-t border-light-admin-border flex items-center justify-between gap-2 px-1">
        <div className="flex items-center gap-2 min-w-0">
          <span className="w-7 h-7 rounded-full bg-primary text-on-primary inline-flex items-center justify-center text-xs font-semibold shrink-0">
            {initials || "AD"}
          </span>
          <div className="flex flex-col min-w-0">
            <span className="text-xs font-semibold truncate">{adminName}</span>
            <span className="text-[11px] text-light-admin-on-surface-variant capitalize">
              {adminRole}
            </span>
          </div>
        </div>
        <button
          type="button"
          onClick={handleLogout}
          className="text-xs text-light-admin-on-surface-variant hover:text-danger"
        >
          Thoát
        </button>
      </div>
    </aside>
  );
}
