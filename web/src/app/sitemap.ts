import type { MetadataRoute } from "next";
import { INTERNAL_API_URL } from "@/lib/api";

export const dynamic = "force-dynamic";

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const siteUrl = (
    process.env.NEXT_PUBLIC_SITE_URL || "https://hoidungcho.com"
  ).replace(/\/$/, "");

  const staticPages: MetadataRoute.Sitemap = [
    { url: `${siteUrl}/`, changeFrequency: "daily", priority: 1.0 },
    { url: `${siteUrl}/gioi-thieu`, changeFrequency: "monthly", priority: 0.4 },
    { url: `${siteUrl}/chinh-sach-bien-tap`, changeFrequency: "monthly", priority: 0.4 },
    { url: `${siteUrl}/cong-khai-tiep-thi`, changeFrequency: "monthly", priority: 0.3 },
    { url: `${siteUrl}/chinh-sach-bao-mat`, changeFrequency: "monthly", priority: 0.3 },
    { url: `${siteUrl}/lien-he`, changeFrequency: "monthly", priority: 0.3 },
  ];

  try {
    const res = await fetch(`${INTERNAL_API_URL}/api/public/sitemap`, {
      cache: "no-store",
    });
    if (!res.ok) return staticPages;
    const data = (await res.json()) as {
      entries?: Array<{ path: string; last_mod: string }>;
    };
    const dynamicEntries: MetadataRoute.Sitemap = (data.entries || []).map((e) => ({
      url: `${siteUrl}${e.path}`,
      lastModified: new Date(e.last_mod),
      changeFrequency: "weekly",
      priority: e.path.split("/").length > 2 ? 0.8 : 0.6,
    }));
    return [...staticPages, ...dynamicEntries];
  } catch {
    return staticPages;
  }
}
