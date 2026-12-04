import { cookies } from "next/headers";
import { INTERNAL_API_URL, type SiteWithSettings } from "@/lib/api";
import SettingsClient from "@/components/SettingsClient";

export const dynamic = "force-dynamic";

export default async function AdminSettingsPage() {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

  const res = await fetch(`${INTERNAL_API_URL}/api/admin/sites`, {
    headers: { Cookie: cookieHeader },
    cache: "no-store",
  }).catch(() => null);

  const sitesData =
    res && res.ok
      ? ((await res.json()) as { sites: SiteWithSettings[] })
      : { sites: [] };

  return <SettingsClient initialSite={sitesData.sites[0] || null} />;
}
