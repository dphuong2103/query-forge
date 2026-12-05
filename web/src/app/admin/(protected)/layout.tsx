import Link from "next/link";
import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { INTERNAL_API_URL, type AdminUser, type SiteWithSettings } from "@/lib/api";
import StudioSidebar from "@/components/StudioSidebar";

export const dynamic = "force-dynamic";

async function loadSessionAndSite() {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

  if (!cookieHeader) {
    return null;
  }

  const meRes = await fetch(`${INTERNAL_API_URL}/api/admin/auth/me`, {
    headers: { Cookie: cookieHeader },
    cache: "no-store",
  }).catch(() => null);

  if (!meRes || !meRes.ok) {
    return null;
  }
  const meData = (await meRes.json()) as { admin: AdminUser };

  const [sitesRes, autoRes] = await Promise.all([
    fetch(`${INTERNAL_API_URL}/api/admin/sites`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/automation/settings`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
  ]);
  const sitesData =
    sitesRes && sitesRes.ok
      ? ((await sitesRes.json()) as { sites: SiteWithSettings[] })
      : { sites: [] };
  const autoData =
    autoRes && autoRes.ok
      ? ((await autoRes.json()) as {
          settings?: { paused?: boolean; pause_reason?: string };
        })
      : {};

  return {
    admin: meData.admin,
    activeSite: sitesData.sites[0] || null,
    automationPaused: Boolean(autoData.settings?.paused),
    automationPauseReason: autoData.settings?.pause_reason || "",
  };
}

export default async function AdminLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  const session = await loadSessionAndSite();
  if (!session) {
    redirect("/admin/login");
  }

  return (
    <div className="min-h-screen bg-light-admin-surface text-light-admin-on-surface flex">
      <StudioSidebar
        adminName={session.admin.display_name}
        adminRole={session.admin.role}
        siteLabel={
          session.activeSite
            ? `${session.activeSite.name} (${session.activeSite.language})`
            : "Hỏi Đúng Chỗ (vi)"
        }
      />
      <div className="flex-1 flex flex-col min-w-0">
        {session.automationPaused && (
          <div className="bg-danger text-white px-gutter-lg py-2.5 text-xs flex flex-wrap items-center justify-between gap-2">
            <span>
              <strong>⛔ KILL SWITCH — PIPELINE ĐANG TẠM DỪNG:</strong>{" "}
              {session.automationPauseReason || "Đã kích hoạt tạm dừng tự động."}
            </span>
            <Link
              href="/admin"
              className="px-2.5 py-1 rounded bg-white text-danger font-semibold hover:opacity-90 shrink-0"
            >
              Mở Dashboard để kiểm tra &amp; Khôi phục →
            </Link>
          </div>
        )}
        {children}
      </div>
    </div>
  );
}
