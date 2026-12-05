import { cookies } from "next/headers";
import { INTERNAL_API_URL, type SiteWithSettings } from "@/lib/api";
import SettingsClient, {
  type AutomationSettingsPayload,
} from "@/components/SettingsClient";

export const dynamic = "force-dynamic";

export default async function AdminSettingsPage() {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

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
      ? ((await autoRes.json()) as AutomationSettingsPayload)
      : null;

  return (
    <SettingsClient
      initialSite={sitesData.sites[0] || null}
      initialAutomation={autoData}
    />
  );
}
