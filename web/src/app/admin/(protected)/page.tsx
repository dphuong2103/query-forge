import { cookies } from "next/headers";
import {
  INTERNAL_API_URL,
  type ClusterRecord,
  type SiteWithSettings,
} from "@/lib/api";
import AdminOverviewClient from "@/components/AdminOverviewClient";

export const dynamic = "force-dynamic";

export default async function AdminHomePage() {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

  const [readyRes, sitesRes, clustersRes] = await Promise.all([
    fetch(`${INTERNAL_API_URL}/readyz`, { cache: "no-store" }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/sites`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/clusters`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
  ]);

  const backendHealthy = Boolean(readyRes && readyRes.ok);
  const sitesData =
    sitesRes && sitesRes.ok
      ? ((await sitesRes.json()) as { sites: SiteWithSettings[] })
      : { sites: [] };
  const clustersData =
    clustersRes && clustersRes.ok
      ? ((await clustersRes.json()) as { clusters: ClusterRecord[] })
      : { clusters: [] };

  return (
    <AdminOverviewClient
      backendHealthy={backendHealthy}
      initialSite={sitesData.sites[0] || null}
      initialClusters={clustersData.clusters}
    />
  );
}
