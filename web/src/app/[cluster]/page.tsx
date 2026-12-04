import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { fetchPublicSiteNav, INTERNAL_API_URL } from "@/lib/api";
import { formatDateVN, getSiteUrl, SITE_NAME } from "@/lib/editorial";
import PublicLayout from "@/components/PublicLayout";

export const dynamic = "force-dynamic";

interface ClusterHubPayload {
  cluster: {
    slug: string;
    name: string;
    description: string;
    status: string;
  };
  articles: Array<{
    id: string;
    slug: string;
    cluster_slug: string;
    title: string;
    meta_description: string;
    direct_answer: string;
    updated_at: string;
  }>;
  page: number;
  per_page: number;
  total: number;
  total_pages: number;
  is_indexable: boolean;
  min_articles: number;
}

async function loadClusterHub(
  slug: string,
  page: number
): Promise<ClusterHubPayload | null> {
  const res = await fetch(
    `${INTERNAL_API_URL}/api/public/clusters/${encodeURIComponent(
      slug
    )}?page=${page}&per_page=12`,
    { cache: "no-store" }
  ).catch(() => null);
  if (!res || !res.ok) return null;
  return (await res.json()) as ClusterHubPayload;
}

export async function generateMetadata({
  params,
  searchParams,
}: {
  params: Promise<{ cluster: string }>;
  searchParams: Promise<{ page?: string }>;
}): Promise<Metadata> {
  const { cluster } = await params;
  const sp = await searchParams;
  const page = Math.max(1, Number.parseInt(sp.page || "1", 10) || 1);
  const data = await loadClusterHub(cluster, page);
  if (!data) return { title: `Không tìm thấy chuyên mục — ${SITE_NAME}` };

  const siteUrl = getSiteUrl();
  const canonical =
    page > 1
      ? `${siteUrl}/${data.cluster.slug}?page=${page}`
      : `${siteUrl}/${data.cluster.slug}`;

  return {
    title:
      page > 1
        ? `${data.cluster.name} — Trang ${page}`
        : data.cluster.name,
    description: data.cluster.description,
    alternates: { canonical },
    robots: data.is_indexable
      ? {
          index: true,
          follow: true,
          googleBot: { index: true, follow: true, "max-image-preview": "large" },
        }
      : { index: false, follow: true },
    openGraph: {
      type: "website",
      locale: "vi_VN",
      siteName: SITE_NAME,
      title: `${data.cluster.name} — ${SITE_NAME}`,
      description: data.cluster.description,
      url: canonical,
      images: [`${siteUrl}/covers/default-og.png`],
    },
    twitter: {
      card: "summary_large_image",
      title: `${data.cluster.name} — ${SITE_NAME}`,
      description: data.cluster.description,
      images: [`${siteUrl}/covers/default-og.png`],
    },
  };
}

export default async function ClusterHubPage({
  params,
  searchParams,
}: {
  params: Promise<{ cluster: string }>;
  searchParams: Promise<{ page?: string }>;
}) {
  const { cluster } = await params;
  const sp = await searchParams;
  const page = Math.max(1, Number.parseInt(sp.page || "1", 10) || 1);

  const [nav, data] = await Promise.all([
    fetchPublicSiteNav(),
    loadClusterHub(cluster, page),
  ]);
  if (!data) notFound();

  const siteUrl = getSiteUrl();
  const breadcrumbJsonLd = {
    "@context": "https://schema.org",
    "@type": "BreadcrumbList",
    itemListElement: [
      { "@type": "ListItem", position: 1, name: "Trang chủ", item: siteUrl },
      {
        "@type": "ListItem",
        position: 2,
        name: data.cluster.name,
        item: `${siteUrl}/${data.cluster.slug}`,
      },
    ],
  };

  return (
    <PublicLayout nav={nav}>
      <script
        type="application/ld+json"
        dangerouslySetInnerHTML={{
          __html: JSON.stringify(breadcrumbJsonLd).replace(/</g, "\\u003c"),
        }}
      />

      <main className="max-w-[920px] w-full mx-auto px-4 sm:px-6 lg:px-8 py-10 flex flex-col gap-10">
        <header className="border-b border-editorial-ink pb-6 flex flex-col gap-3">
          <nav
            aria-label="Đường dẫn"
            className="flex items-center gap-2 text-[13px] text-editorial-secondary"
          >
            <Link href="/" className="hover:text-editorial-accent">
              Trang chủ
            </Link>
            <span aria-hidden="true">/</span>
            <span className="text-editorial-ink">{data.cluster.name}</span>
          </nav>

          <span className="kicker">Chuyên mục</span>
          <h1 className="font-serif text-[34px] sm:text-[42px] leading-[1.16] font-medium tracking-[-0.02em] text-editorial-ink">
            {data.cluster.name}
          </h1>
          <p className="text-[17px] leading-[1.65] text-editorial-secondary max-w-2xl">
            {data.cluster.description}
          </p>
          <p className="text-[13px] text-editorial-secondary tabular-nums">
            {data.total} bài hướng dẫn đã kiểm chứng
          </p>
        </header>

        {data.articles.length === 0 ? (
          <p className="text-[16px] leading-7 text-editorial-secondary">
            Chúng tôi đang chuẩn bị bài hướng dẫn cho chuyên mục này. Bài sẽ được đăng sau khi đối chiếu với tài liệu chính thức.
          </p>
        ) : (
          <div className="divide-y divide-editorial-hairline border-b border-editorial-hairline">
            {data.articles.map((a) => (
              <article key={a.id} className="py-6 first:pt-0 flex flex-col gap-2">
                <div className="flex items-baseline justify-between gap-4">
                  <h2 className="font-serif text-[24px] leading-[30px] font-medium text-editorial-ink">
                    <Link
                      href={`/${a.cluster_slug}/${a.slug}`}
                      className="hover:text-editorial-accent transition-colors"
                    >
                      {a.title}
                    </Link>
                  </h2>
                  <time
                    dateTime={a.updated_at}
                    className="text-[13px] text-editorial-secondary tabular-nums shrink-0"
                  >
                    {formatDateVN(a.updated_at)}
                  </time>
                </div>
                <p className="text-[16px] leading-[1.65] text-editorial-secondary max-w-[680px]">
                  {a.meta_description || a.direct_answer}
                </p>
              </article>
            ))}
          </div>
        )}

        {/* Pagination */}
        {data.total_pages > 1 && (
          <nav
            aria-label="Phân trang chuyên mục"
            className="flex items-center justify-between pt-2 text-[14px]"
          >
            <div>
              {data.page > 1 ? (
                <Link
                  href={`/${data.cluster.slug}?page=${data.page - 1}`}
                  className="text-editorial-accent hover:underline"
                >
                  ← Trang trước
                </Link>
              ) : (
                <span className="text-editorial-secondary/50">← Trang trước</span>
              )}
            </div>
            <span className="text-editorial-secondary tabular-nums">
              Trang {data.page} / {data.total_pages}
            </span>
            <div>
              {data.page < data.total_pages ? (
                <Link
                  href={`/${data.cluster.slug}?page=${data.page + 1}`}
                  className="text-editorial-accent hover:underline"
                >
                  Trang sau →
                </Link>
              ) : (
                <span className="text-editorial-secondary/50">Trang sau →</span>
              )}
            </div>
          </nav>
        )}
      </main>
    </PublicLayout>
  );
}
