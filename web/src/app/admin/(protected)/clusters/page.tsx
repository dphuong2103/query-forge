import { cookies } from "next/headers";
import { INTERNAL_API_URL } from "@/lib/api";
import ClustersAnalyticsClient, {
  type ClusterAnalyticsPayload,
  type PublishedArticleOption,
} from "@/components/ClustersAnalyticsClient";

export const dynamic = "force-dynamic";

export default async function AdminClustersAnalyticsPage() {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

  const [analyticsRes, articlesRes] = await Promise.all([
    fetch(`${INTERNAL_API_URL}/api/admin/analytics/clusters?window=day60`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/articles`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
  ]);

  const initial: ClusterAnalyticsPayload =
    analyticsRes && analyticsRes.ok
      ? ((await analyticsRes.json()) as ClusterAnalyticsPayload)
      : {
          window: "day60",
          min_age_days: 21,
          allowed_decisions: ["SCALE", "WATCH"],
          kill_allowed: false,
          gsc_caveat:
            "Dữ liệu Google Search Console API có độ trễ 2-3 ngày và chỉ mang tính mẫu đại diện.",
          kpis: {
            total_published: 0,
            total_impressions: 0,
            total_clicks: 0,
            affiliate_revenue_usd: 0,
          },
          clusters: [],
        };

  const rawArticles =
    articlesRes && articlesRes.ok
      ? (
          (await articlesRes.json()) as {
            articles?: Array<{
              id: string;
              title: string;
              cluster_name: string;
              status: string;
            }>;
          }
        ).articles || []
      : [];

  const publishedArticles: PublishedArticleOption[] = rawArticles
    .filter((a) => a.status === "published")
    .map((a) => ({
      id: a.id,
      title: a.title,
      cluster_name: a.cluster_name,
    }));

  return (
    <ClustersAnalyticsClient
      initial={initial}
      publishedArticles={publishedArticles}
    />
  );
}
