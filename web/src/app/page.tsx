import type { Metadata } from "next";
import Link from "next/link";
import { fetchPublicSiteNav, INTERNAL_API_URL } from "@/lib/api";
import {
  formatDateVN,
  getSiteUrl,
  resolveCoverAssets,
  SITE_NAME,
} from "@/lib/editorial";
import PublicLayout from "@/components/PublicLayout";

export const dynamic = "force-dynamic";

const siteUrl = getSiteUrl();

export const metadata: Metadata = {
  title: `${SITE_NAME} — Câu trả lời tiếng Việt cho câu hỏi thật`,
  description:
    "Hướng dẫn kỹ thuật và vận hành công cụ số bằng tiếng Việt cho người kinh doanh online và doanh nghiệp nhỏ, đối chiếu trực tiếp tài liệu chính thức.",
  alternates: { canonical: siteUrl },
  robots: {
    index: true,
    follow: true,
    googleBot: { index: true, follow: true, "max-image-preview": "large" },
  },
  openGraph: {
    type: "website",
    locale: "vi_VN",
    siteName: SITE_NAME,
    title: `${SITE_NAME} — Câu trả lời tiếng Việt cho câu hỏi thật`,
    description:
      "Hướng dẫn kỹ thuật và vận hành công cụ số bằng tiếng Việt cho người kinh doanh online và doanh nghiệp nhỏ, đối chiếu trực tiếp tài liệu chính thức.",
    url: siteUrl,
    images: [
      {
        url: `${siteUrl}/covers/default-og.png`,
        width: 1200,
        height: 630,
        alt: `${SITE_NAME} — Hướng dẫn thực tế có dẫn chứng nguồn chính thức`,
      },
    ],
  },
  twitter: {
    card: "summary_large_image",
    title: `${SITE_NAME} — Câu trả lời tiếng Việt cho câu hỏi thật`,
    description:
      "Hướng dẫn kỹ thuật và vận hành công cụ số bằng tiếng Việt cho người kinh doanh online và doanh nghiệp nhỏ.",
    images: [`${siteUrl}/covers/default-og.png`],
  },
};

interface HomepageArticle {
  id: string;
  slug: string;
  title: string;
  meta_description: string;
  direct_answer: string;
  author_name: string;
  reviewer_name: string;
  published_at: string | null;
  updated_at: string;
  cluster_slug: string;
  cluster_name: string;
}

interface HomepageCategoryBlock {
  slug: string;
  name: string;
  description: string;
  published_article_count: number;
  is_indexable: boolean;
  articles: HomepageArticle[];
}

interface HomepagePayload {
  featured: HomepageArticle | null;
  curated: HomepageArticle[];
  categories: HomepageCategoryBlock[];
}

async function fetchHomepageData(): Promise<HomepagePayload> {
  try {
    const res = await fetch(`${INTERNAL_API_URL}/api/public/homepage`, {
      cache: "no-store",
    });
    if (res.ok) {
      return (await res.json()) as HomepagePayload;
    }
  } catch {
    // Graceful empty fallback if API is restarting
  }
  return { featured: null, curated: [], categories: [] };
}

export default async function HomePage() {
  const [nav, data] = await Promise.all([
    fetchPublicSiteNav(),
    fetchHomepageData(),
  ]);

  const featured = data.featured;
  const curated = (data.curated || []).slice(0, 3);
  const categories =
    data.categories && data.categories.length > 0
      ? data.categories
      : nav.categories.map((c) => ({
          slug: c.slug,
          name: c.name,
          description: c.description || "",
          published_article_count: c.published_article_count,
          is_indexable: Boolean(c.is_indexable),
          articles: [],
        }));

  const featuredCover = featured ? resolveCoverAssets(featured.slug) : null;

  return (
    <PublicLayout nav={nav}>
      <main className="max-w-[1200px] w-full mx-auto px-4 sm:px-6 lg:px-8 py-8 sm:py-12 flex flex-col gap-12">
        {/* (1) Short Editorial Intro Line */}
        <section
          aria-label="Giới thiệu ngắn"
          className="border-b border-editorial-hairline pb-6 flex flex-col gap-2"
        >
          <h1 className="sr-only">
            Hỏi Đúng Chỗ — Câu trả lời tiếng Việt cho câu hỏi kỹ thuật và vận hành công cụ số
          </h1>
          <p className="font-serif text-[22px] sm:text-[26px] leading-[1.4] font-medium tracking-[-0.01em] text-editorial-ink max-w-4xl">
            Hướng dẫn tiếng Việt giải quyết các lỗi kỹ thuật về email tên miền, bán hàng quốc tế, tự động hoá và WordPress cho người kinh doanh online và doanh nghiệp nhỏ — mỗi bài viết đều đối chiếu trực tiếp tài liệu chính thức và được biên tập viên kiểm chứng trước khi đăng.
          </p>
        </section>

        {/* (2) One Large Featured Article with Typographic Cover Image */}
        {featured && featuredCover && (
          <section
            aria-label="Bài viết nổi bật"
            className="border-b border-editorial-hairline pb-12"
          >
            <article className="grid grid-cols-1 lg:grid-cols-12 gap-8 items-start">
              <div className="lg:col-span-5 flex flex-col gap-4 order-2 lg:order-1">
                <Link
                  href={`/${featured.cluster_slug}`}
                  className="kicker w-fit hover:underline"
                >
                  {featured.cluster_name}
                </Link>
                <h2 className="font-serif text-[32px] sm:text-[38px] leading-[1.18] font-medium tracking-[-0.02em] text-editorial-ink">
                  <Link
                    href={`/${featured.cluster_slug}/${featured.slug}`}
                    className="hover:text-editorial-accent transition-colors"
                  >
                    {featured.title}
                  </Link>
                </h2>
                <p className="text-[17px] leading-[1.65] text-editorial-secondary">
                  {featured.meta_description || featured.direct_answer}
                </p>
                <div className="flex flex-wrap items-center gap-2 text-[14px] text-editorial-secondary tabular-nums pt-1">
                  <span>Cập nhật {formatDateVN(featured.updated_at)}</span>
                  <span aria-hidden="true">·</span>
                  <span>Đã kiểm chứng</span>
                </div>
              </div>

              <div className="lg:col-span-7 order-1 lg:order-2">
                <Link
                  href={`/${featured.cluster_slug}/${featured.slug}`}
                  className="block border border-editorial-hairline hover:border-editorial-ink transition-colors"
                >
                  <img
                    src={featuredCover.webp}
                    alt={`Bìa hướng dẫn: ${featured.title}`}
                    width={1200}
                    height={630}
                    loading="eager"
                    fetchPriority="high"
                    className="w-full h-auto block"
                  />
                </Link>
              </div>
            </article>
          </section>
        )}

        {/* (3) 3–4 Curated Articles with Small Cover Images */}
        {curated.length > 0 && (
          <section
            aria-labelledby="curated-heading"
            className="border-b border-editorial-hairline pb-12 flex flex-col gap-6"
          >
            <div className="flex items-baseline justify-between border-b border-editorial-ink pb-2">
              <h2
                id="curated-heading"
                className="font-serif text-[24px] leading-[30px] font-medium text-editorial-ink"
              >
                Bài viết tuyển chọn
              </h2>
              <span className="text-[13px] text-editorial-secondary">
                Vấn đề thường gặp nhất
              </span>
            </div>

            <div className="grid grid-cols-1 md:grid-cols-3 gap-8 divide-y md:divide-y-0 md:divide-x divide-editorial-hairline">
              {curated.map((item, idx) => {
                const cover = resolveCoverAssets(item.slug);
                return (
                  <article
                    key={item.id}
                    className={`flex flex-col gap-3 ${
                      idx > 0 ? "pt-6 md:pt-0 md:pl-8" : ""
                    }`}
                  >
                    <Link
                      href={`/${item.cluster_slug}/${item.slug}`}
                      className="block border border-editorial-hairline hover:border-editorial-ink transition-colors"
                    >
                      <img
                        src={cover.smWebp}
                        alt={`Bìa hướng dẫn: ${item.title}`}
                        width={640}
                        height={360}
                        loading="lazy"
                        decoding="async"
                        className="w-full h-auto block"
                      />
                    </Link>
                    <Link
                      href={`/${item.cluster_slug}`}
                      className="kicker w-fit hover:underline pt-1"
                    >
                      {item.cluster_name}
                    </Link>
                    <h3 className="font-serif text-[21px] leading-[28px] font-medium text-editorial-ink">
                      <Link
                        href={`/${item.cluster_slug}/${item.slug}`}
                        className="hover:text-editorial-accent transition-colors"
                      >
                        {item.title}
                      </Link>
                    </h3>
                    <span className="text-[13px] text-editorial-secondary tabular-nums">
                      Cập nhật {formatDateVN(item.updated_at)}
                    </span>
                  </article>
                );
              })}
            </div>
          </section>
        )}

        {/* (4) One Block per Category: Name + 1-sentence Description + 3 Latest Titles (Text Only) + "Xem tất cả" */}
        <section
          aria-labelledby="categories-heading"
          className="border-b border-editorial-hairline pb-12 flex flex-col gap-8"
        >
          <div className="flex items-baseline justify-between border-b border-editorial-ink pb-2">
            <h2
              id="categories-heading"
              className="font-serif text-[24px] leading-[30px] font-medium text-editorial-ink"
            >
              Theo chuyên mục
            </h2>
            <span className="text-[13px] text-editorial-secondary">
              4 nhóm vấn đề cốt lõi
            </span>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-2 gap-x-12 gap-y-10">
            {categories.map((cat) => (
              <div
                key={cat.slug}
                className="flex flex-col justify-between gap-4 pb-6 border-b border-editorial-hairline"
              >
                <div className="flex flex-col gap-1.5">
                  <h3 className="font-serif text-[24px] leading-[30px] font-medium text-editorial-ink">
                    <Link
                      href={`/${cat.slug}`}
                      className="hover:text-editorial-accent transition-colors"
                    >
                      {cat.name}
                    </Link>
                  </h3>
                  <p className="text-[15px] leading-6 text-editorial-secondary">
                    {cat.description}
                  </p>
                </div>

                {cat.articles.length === 0 ? (
                  <p className="text-[14px] text-editorial-secondary py-3 border-t border-editorial-hairline">
                    Chuyên mục đang được biên tập và kiểm chứng bài viết mới.
                  </p>
                ) : (
                  <ul className="divide-y divide-editorial-hairline border-t border-editorial-hairline">
                    {cat.articles.slice(0, 3).map((art) => (
                      <li key={art.id} className="py-3">
                        <Link
                          href={`/${art.cluster_slug}/${art.slug}`}
                          className="block text-[16px] leading-6 text-editorial-ink hover:text-editorial-accent transition-colors"
                        >
                          {art.title}
                        </Link>
                      </li>
                    ))}
                  </ul>
                )}

                <Link
                  href={`/${cat.slug}`}
                  className="text-[14px] font-medium text-editorial-accent hover:underline w-fit"
                >
                  Xem tất cả →
                </Link>
              </div>
            ))}
          </div>
        </section>

        {/* (5) Short "Cách chúng tôi kiểm chứng" Block Linking to /gioi-thieu */}
        <section
          aria-labelledby="verification-heading"
          className="flex flex-col gap-6"
        >
          <div className="flex flex-col sm:flex-row sm:items-baseline sm:justify-between gap-2">
            <h2
              id="verification-heading"
              className="font-serif text-[24px] leading-[30px] font-medium text-editorial-ink"
            >
              Cách chúng tôi kiểm chứng
            </h2>
            <Link
              href="/gioi-thieu"
              className="text-[14px] font-medium text-editorial-accent hover:underline"
            >
              Tìm hiểu thêm về quy trình tại trang Giới thiệu →
            </Link>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-3 gap-8 border-t border-b border-editorial-hairline py-6">
            <div className="flex items-baseline gap-4">
              <span
                aria-hidden="true"
                className="font-serif text-[30px] leading-none font-medium text-editorial-accent tabular-nums shrink-0"
              >
                01
              </span>
              <div className="flex flex-col gap-1">
                <h3 className="font-serif text-[20px] leading-7 font-medium text-editorial-ink">
                  Chọn câu hỏi thật
                </h3>
                <p className="text-[14px] leading-6 text-editorial-secondary">
                  Bắt đầu từ lỗi cụ thể mà người kinh doanh online và doanh nghiệp nhỏ gặp thực tế.
                </p>
              </div>
            </div>

            <div className="flex items-baseline gap-4">
              <span
                aria-hidden="true"
                className="font-serif text-[30px] leading-none font-medium text-editorial-accent tabular-nums shrink-0"
              >
                02
              </span>
              <div className="flex flex-col gap-1">
                <h3 className="font-serif text-[20px] leading-7 font-medium text-editorial-ink">
                  Đối chiếu tài liệu gốc
                </h3>
                <p className="text-[14px] leading-6 text-editorial-secondary">
                  Mọi thông số và bước cấu hình đều gắn nguồn chính thức kèm ngày truy cập rõ ràng.
                </p>
              </div>
            </div>

            <div className="flex items-baseline gap-4">
              <span
                aria-hidden="true"
                className="font-serif text-[30px] leading-none font-medium text-editorial-accent tabular-nums shrink-0"
              >
                03
              </span>
              <div className="flex flex-col gap-1">
                <h3 className="font-serif text-[20px] leading-7 font-medium text-editorial-ink">
                  Biên tập viên rà soát
                </h3>
                <p className="text-[14px] leading-6 text-editorial-secondary">
                  Không tự động xuất bản; mọi bài viết đều có người duyệt và phạm vi áp dụng minh bạch.
                </p>
              </div>
            </div>
          </div>
        </section>
      </main>
    </PublicLayout>
  );
}
