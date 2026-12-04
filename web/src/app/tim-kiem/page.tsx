import type { Metadata } from "next";
import Link from "next/link";
import { fetchPublicSiteNav, INTERNAL_API_URL } from "@/lib/api";
import { formatDateVN, getSiteUrl, SITE_NAME } from "@/lib/editorial";
import PublicLayout from "@/components/PublicLayout";

export const dynamic = "force-dynamic";

const siteUrl = getSiteUrl();

export const metadata: Metadata = {
  title: "Tìm kiếm hướng dẫn",
  description: "Tìm kiếm bài hướng dẫn theo từ khóa hoặc mã lỗi trên Hỏi Đúng Chỗ.",
  alternates: { canonical: `${siteUrl}/tim-kiem` },
  robots: { index: false, follow: true },
  openGraph: {
    type: "website",
    locale: "vi_VN",
    siteName: SITE_NAME,
    title: `Tìm kiếm — ${SITE_NAME}`,
    description: "Tìm kiếm bài hướng dẫn trên Hỏi Đúng Chỗ.",
    url: `${siteUrl}/tim-kiem`,
    images: [`${siteUrl}/covers/default-og.png`],
  },
  twitter: {
    card: "summary_large_image",
    title: `Tìm kiếm — ${SITE_NAME}`,
    description: "Tìm kiếm bài hướng dẫn trên Hỏi Đúng Chỗ.",
    images: [`${siteUrl}/covers/default-og.png`],
  },
};

export default async function SearchPage({
  searchParams,
}: {
  searchParams: Promise<{ q?: string }>;
}) {
  const sp = await searchParams;
  const query = (sp.q || "").trim();
  const [nav, res] = await Promise.all([
    fetchPublicSiteNav(),
    fetch(
      `${INTERNAL_API_URL}/api/public/articles?q=${encodeURIComponent(query)}`,
      { cache: "no-store" }
    ).catch(() => null),
  ]);

  const articles =
    res && res.ok
      ? (((await res.json()) as {
          articles: Array<{
            id: string;
            slug: string;
            cluster_slug: string;
            cluster_name: string;
            title: string;
            meta_description: string;
            direct_answer: string;
            updated_at: string;
          }>;
        }).articles || [])
      : [];

  return (
    <PublicLayout nav={nav}>
      <main className="max-w-[780px] w-full mx-auto px-4 sm:px-6 py-12 flex flex-col gap-8">
        <header className="flex flex-col gap-4 border-b border-editorial-hairline pb-6">
          <span className="kicker">Tra cứu</span>
          <h1 className="font-serif text-[34px] sm:text-[40px] leading-[1.16] font-medium text-editorial-ink">
            Tìm kiếm hướng dẫn
          </h1>
          <form
            action="/tim-kiem"
            method="GET"
            className="flex items-center gap-4 border-b border-editorial-ink pb-2"
          >
            <label htmlFor="search-q" className="sr-only">
              Nhập từ khóa hoặc mã lỗi
            </label>
            <input
              id="search-q"
              type="search"
              name="q"
              defaultValue={query}
              placeholder="Nhập từ khóa, tên dịch vụ hoặc mã lỗi..."
              className="flex-1 bg-transparent border-0 py-1 text-[17px] text-editorial-ink placeholder:text-editorial-secondary focus:outline-none"
            />
            <button
              type="submit"
              className="text-[14px] font-medium text-editorial-accent hover:underline shrink-0"
            >
              Tìm kiếm →
            </button>
          </form>
        </header>

        {articles.length === 0 ? (
          <p className="text-[16px] leading-7 text-editorial-secondary">
            Không tìm thấy bài hướng dẫn phù hợp{query ? ` cho "${query}"` : ""}.
          </p>
        ) : (
          <div className="divide-y divide-editorial-hairline border-b border-editorial-hairline">
            {articles.map((a) => (
              <article key={a.id} className="py-5 first:pt-0 flex flex-col gap-2">
                <div className="flex items-baseline justify-between gap-4">
                  <span className="kicker">{a.cluster_name}</span>
                  <time
                    dateTime={a.updated_at}
                    className="text-[13px] text-editorial-secondary tabular-nums"
                  >
                    {formatDateVN(a.updated_at)}
                  </time>
                </div>
                <h2 className="font-serif text-[22px] leading-7 font-medium text-editorial-ink">
                  <Link
                    href={`/${a.cluster_slug}/${a.slug}`}
                    className="hover:text-editorial-accent transition-colors"
                  >
                    {a.title}
                  </Link>
                </h2>
                <p className="text-[15px] leading-6 text-editorial-secondary">
                  {a.meta_description || a.direct_answer}
                </p>
              </article>
            ))}
          </div>
        )}
      </main>
    </PublicLayout>
  );
}
