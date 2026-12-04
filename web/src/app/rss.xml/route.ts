import { INTERNAL_API_URL } from "@/lib/api";

export const dynamic = "force-dynamic";

function escXML(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&apos;");
}

export async function GET() {
  const siteUrl = (
    process.env.NEXT_PUBLIC_SITE_URL || "https://hoidungcho.com"
  ).replace(/\/$/, "");

  let items: Array<{
    title: string;
    slug: string;
    cluster_slug: string;
    direct_answer: string;
    published_at: string | null;
    updated_at: string;
  }> = [];

  try {
    const res = await fetch(`${INTERNAL_API_URL}/api/public/articles`, {
      cache: "no-store",
    });
    if (res.ok) {
      const data = (await res.json()) as { articles?: typeof items };
      items = data.articles || [];
    }
  } catch {
    // Return valid empty RSS feed if backend is unavailable.
  }

  const xml = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Hỏi Đúng Chỗ</title>
    <link>${escXML(siteUrl)}</link>
    <description>Công cụ số cho người kinh doanh online và doanh nghiệp nhỏ</description>
    <language>vi</language>
    ${items
      .map(
        (item) => `<item>
      <title>${escXML(item.title)}</title>
      <link>${escXML(`${siteUrl}/${item.cluster_slug}/${item.slug}`)}</link>
      <guid>${escXML(`${siteUrl}/${item.cluster_slug}/${item.slug}`)}</guid>
      <description>${escXML(item.direct_answer)}</description>
      <pubDate>${new Date(item.published_at || item.updated_at).toUTCString()}</pubDate>
    </item>`
      )
      .join("\n")}
  </channel>
</rss>`;

  return new Response(xml, {
    headers: {
      "Content-Type": "application/rss+xml; charset=utf-8",
    },
  });
}
