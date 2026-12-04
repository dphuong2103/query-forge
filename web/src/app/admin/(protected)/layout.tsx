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

  const sitesRes = await fetch(`${INTERNAL_API_URL}/api/admin/sites`, {
    headers: { Cookie: cookieHeader },
    cache: "no-store",
  }).catch(() => null);
  const sitesData =
    sitesRes && sitesRes.ok
      ? ((await sitesRes.json()) as { sites: SiteWithSettings[] })
      : { sites: [] };

  return {
    admin: meData.admin,
    activeSite: sitesData.sites[0] || null,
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
      <div className="flex-1 flex flex-col min-w-0">{children}</div>
    </div>
  );
}
