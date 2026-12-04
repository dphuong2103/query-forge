import { cookies } from "next/headers";
import { INTERNAL_API_URL, type ClusterRecord } from "@/lib/api";
import SourcesClient, { type SourceRecord } from "@/components/SourcesClient";

export const dynamic = "force-dynamic";

export default async function AdminSourcesPage() {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

  const [srcRes, clusterRes] = await Promise.all([
    fetch(`${INTERNAL_API_URL}/api/admin/sources`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/clusters`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
  ]);

  const sources =
    srcRes && srcRes.ok
      ? (((await srcRes.json()) as { sources: SourceRecord[] }).sources || [])
      : [];
  const clusters =
    clusterRes && clusterRes.ok
      ? (((await clusterRes.json()) as { clusters: ClusterRecord[] }).clusters || [])
      : [];

  return <SourcesClient initialSources={sources} clusters={clusters} />;
}
