import { cookies } from "next/headers";
import { INTERNAL_API_URL, type ClusterRecord } from "@/lib/api";
import TopicsClient, { type TopicsPayload } from "@/components/TopicsClient";

export const dynamic = "force-dynamic";

export default async function AdminTopicsPage() {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

  const [topicsRes, clusterRes] = await Promise.all([
    fetch(`${INTERNAL_API_URL}/api/admin/topics`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/clusters`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
  ]);

  const payload: TopicsPayload =
    topicsRes && topicsRes.ok
      ? ((await topicsRes.json()) as TopicsPayload)
      : {
          topics: [],
          funnel: {
            collected_count: 0,
            analyzed_count: 0,
            approved_count: 0,
            rejected_count: 0,
          },
          daily_budget: {
            ai_spent_usd: 0,
            ai_cap_usd: 5,
            serp_spent_usd: 0,
            serp_cap_usd: 2,
            total_spent_usd: 0,
            total_cap_usd: 7,
          },
        };

  const clusters: ClusterRecord[] =
    clusterRes && clusterRes.ok
      ? (((await clusterRes.json()) as { clusters: ClusterRecord[] }).clusters || [])
      : [];

  return <TopicsClient initialData={payload} clusters={clusters} />;
}
