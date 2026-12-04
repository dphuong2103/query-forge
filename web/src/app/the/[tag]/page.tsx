import type { Metadata } from "next";
import Link from "next/link";
import { fetchPublicSiteNav, INTERNAL_API_URL } from "@/lib/api";
import { formatDateVN, getSiteUrl, SITE_NAME } from "@/lib/editorial";
import PublicLayout from "@/components/PublicLayout";

export const dynamic = "force-dynamic";

interface TagArticle {
  id: string;
  slug: string;
  title: string;
  direct_answer: string;
  cluster_slug: string;
  cluster_name: string;
  updated_at: string;
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ tag: string }>;
}): Promise<Metadata> {
  const { tag } = await params;
  const decoded = decodeURIComponent(tag);
  const siteUrl = getSiteUrl();
  const canonical = `${siteUrl}/the/${encodeURIComponent(decoded)}`;
  return {
    title: `Chủ đề #${decoded}`,
    description: `Danh sách bài viết hướng dẫn liên quan đến #${decoded} trên Hỏi Đúng Chỗ.`,
    alternates: { canonical },
    robots: { index: false, follow: true },
    openGraph: {
      type: "website",
      locale: "vi_VN",
      siteName: SITE_NAME,
      title: `Chủ đề #${decoded} — ${SITE_NAME}`,
      description: `Danh sách bài viết hướng dẫn liên quan đến #${decoded}.`,
      url: canonical,
      images: [`${siteUrl}/covers/default-og.png`],
    },
    twitter: {
      card: "summary_large_image",
      title: `Chủ đề #${decoded} — ${SITE_NAME}`,
      description: `Danh sách bài viết hướng dẫn liên quan đến #${decoded}.`,
      images: [`${siteUrl}/covers/default-og.png`],
    },
  };
}

export default async function TagListingPage({
  params,
}: {
  params: Promise<{ tag: string }>;
}) {
  const { tag } = await params;
  const decoded = decodeURIComponent(tag);

  const [nav, res] = await Promise.all([
    fetchPublicSiteNav(),
    fetch(`${INTERNAL_API_URL}/api/public/tags/${encodeURIComponent(decoded)}`, {
      cache: "no-store",
    }).catch(() => null),
  ]);

  const payload: { tag: string; articles: TagArticle[] } =
    res && res.ok
      ? ((await res.json()) as { tag: string; articles: TagArticle[] })
      : { tag: decoded, articles: [] };

  const articles = payload.articles || [];

  return (
    <PublicLayout nav={nav}>
      <main className="max-w-[780px] w-full mx-auto px-4 sm:px-6 py-12 flex flex-col gap-8">
        <header className="flex flex-col gap-3 border-b border-editorial-ink pb-6">
          <nav className="text-[13px] text-editorial-secondary flex items-center gap-2">
            <Link href="/" className="hover:text-editorial-accent">
              Trang chủ
            </Link>
            <span aria-hidden="true">/</span>
            <span>Thẻ</span>
            <span aria-hidden="true">/</span>
            <span className="font-code text-editorial-ink">#{payload.tag}</span>
          </nav>
          <span className="kicker">Tập hợp theo từ khóa</span>
          <h1 className="font-serif text-[34px] leading-[1.18] font-medium text-editorial-ink">
            Chủ đề <span className="font-code text-[28px] text-editorial-accent">#{payload.tag}</span>
          </h1>
          <p className="text-[14px] text-editorial-secondary tabular-nums">
            {articles.length} bài viết đã kiểm chứng
          </p>
        </header>

        {articles.length === 0 ? (
          <p className="text-[16px] leading-7 text-editorial-secondary">
            Chưa có bài viết nào được gắn thẻ <code className="font-code">#{payload.tag}</code>.
          </p>
        ) : (
          <div className="divide-y divide-editorial-hairline border-b border-editorial-hairline">
            {articles.map((art) => (
              <article key={art.id} className="py-5 first:pt-0 flex flex-col gap-2">
                <div className="flex items-baseline justify-between gap-4">
                  <span className="kicker">{art.cluster_name}</span>
                  <time
                    dateTime={art.updated_at}
                    className="text-[13px] text-editorial-secondary tabular-nums"
                  >
                    {formatDateVN(art.updated_at)}
                  </time>
                </div>
                <h2 className="font-serif text-[22px] leading-7 font-medium text-editorial-ink">
                  <Link
                    href={`/${art.cluster_slug}/${art.slug}`}
                    className="hover:text-editorial-accent transition-colors"
                  >
                    {art.title}
                  </Link>
                </h2>
                <p className="text-[15px] leading-6 text-editorial-secondary">
                  {art.direct_answer}
                </p>
              </article>
            ))}
          </div>
        )}
      </main>
    </PublicLayout>
  );
}
