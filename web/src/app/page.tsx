import type { Metadata } from "next";
import Link from "next/link";
import { fetchPublicSiteNav, INTERNAL_API_URL } from "@/lib/api";
import {
  formatDateVN,
  getSiteUrl,
  SITE_NAME,
} from "@/lib/editorial";
import PublicLayout from "@/components/PublicLayout";

export const dynamic = "force-dynamic";

const siteUrl = getSiteUrl();

export const metadata: Metadata = {
  title: `${SITE_NAME} — Hướng dẫn sử dụng công cụ số`,
  description:
    "Hướng dẫn kỹ thuật bằng tiếng Việt về cách sử dụng công cụ số, có đối chiếu với tài liệu chính thức.",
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
    title: `${SITE_NAME} — Hướng dẫn sử dụng công cụ số`,
    description:
      "Hướng dẫn kỹ thuật bằng tiếng Việt về cách sử dụng công cụ số, có đối chiếu với tài liệu chính thức.",
    url: siteUrl,
    images: [
      {
        url: `${siteUrl}/covers/default-og.png`,
        width: 1200,
        height: 630,
        alt: `${SITE_NAME} — Hướng dẫn thực tế dựa trên tài liệu chính thức`,
      },
    ],
  },
  twitter: {
    card: "summary_large_image",
    title: `${SITE_NAME} — Hướng dẫn sử dụng công cụ số`,
    description:
      "Hướng dẫn kỹ thuật bằng tiếng Việt về cách sử dụng công cụ số, có đối chiếu với tài liệu chính thức.",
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
  references_count?: number;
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

  return (
    <PublicLayout nav={nav}>
      <main className="max-w-[1200px] w-full mx-auto px-4 sm:px-6 lg:px-8 py-8 sm:py-12 flex flex-col gap-12">
        {/* (1) Short Editorial Intro Line */}
        <section
          aria-label="Giới thiệu ngắn"
          className="border-b border-editorial-hairline pb-6 flex flex-col gap-2"
        >
          <h1 className="sr-only">
            Hỏi Đúng Chỗ — Hướng dẫn kỹ thuật và xử lý sự cố khi dùng công cụ số
          </h1>
          <p className="font-serif text-[22px] sm:text-[26px] leading-[1.4] font-medium tracking-[-0.01em] text-editorial-ink max-w-4xl">
            Hướng dẫn xử lý lỗi khi dùng email tên miền, công cụ bán hàng quốc tế, tự động hoá và WordPress. Mỗi bài được AI biên soạn từ tài liệu chính thức của nhà cung cấp, đối chiếu trích dẫn tự động và biên tập viên đọc soát trước khi cho phép lập chỉ mục.
          </p>
        </section>

        {/* (2) Featured Article */}
        {featured && (
          <section
            aria-label="Bài viết nổi bật"
            className="border-b border-editorial-hairline pb-12"
          >
            <article className="flex flex-col gap-4 max-w-3xl">
              <Link
                href={`/${featured.cluster_slug}`}
                className="kicker w-fit hover:underline"
              >
                {featured.cluster_name}
              </Link>
              <h2 className="font-serif text-[32px] sm:text-[40px] leading-[1.16] font-medium tracking-[-0.02em] text-editorial-ink">
                <Link
                  href={`/${featured.cluster_slug}/${featured.slug}`}
                  className="hover:text-editorial-accent transition-colors"
                >
                  {featured.title}
                </Link>
              </h2>
              <p className="text-[17px] leading-[1.68] text-editorial-secondary">
                {featured.meta_description || featured.direct_answer}
              </p>
              <div className="flex flex-wrap items-center gap-2 text-[14px] text-editorial-secondary tabular-nums pt-1">
                <span>Cập nhật {formatDateVN(featured.updated_at)}</span>
                <span aria-hidden="true">·</span>
                <span>
                  Đối chiếu với tài liệu chính thức
                  {typeof featured.references_count === "number" &&
                  featured.references_count > 0
                    ? ` · ${featured.references_count} nguồn`
                    : ""}
                </span>
              </div>
            </article>
          </section>
        )}

        {/* (3) Curated Articles */}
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
              {curated.map((item, idx) => (
                  <article
                    key={item.id}
                    className={`flex flex-col gap-3 ${
                      idx > 0 ? "pt-6 md:pt-0 md:pl-8" : ""
                    }`}
                  >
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
              ))}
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
              4 nhóm hướng dẫn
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
                    Chúng tôi đang biên soạn và đối chiếu bài hướng dẫn cho chuyên mục này.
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

        {/* (5) Short "Cách chúng tôi biên soạn và đối chiếu" Block Linking to /gioi-thieu */}
        <section
          aria-labelledby="verification-heading"
          className="flex flex-col gap-6"
        >
          <div className="flex flex-col sm:flex-row sm:items-baseline sm:justify-between gap-2">
            <h2
              id="verification-heading"
              className="font-serif text-[24px] leading-[30px] font-medium text-editorial-ink"
            >
              Cách chúng tôi biên soạn và đối chiếu
            </h2>
            <Link
              href="/gioi-thieu"
              className="text-[14px] font-medium text-editorial-accent hover:underline"
            >
              Xem quy trình đầy đủ trên trang Giới thiệu →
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
                  Biên soạn AI từ tài liệu gốc
                </h3>
                <p className="text-[14px] leading-6 text-editorial-secondary">
                  AI tổng hợp hướng dẫn từ tài liệu chính thức của nhà cung cấp và lập bảng ánh xạ từng thông số kèm trích dẫn nguyên văn.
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
                  Đối chiếu trích dẫn tự động
                </h3>
                <p className="text-[14px] leading-6 text-editorial-secondary">
                  Hệ thống tự tải từng trang nguồn để so khớp nguyên văn trích dẫn, đồng thời dùng mô hình AI khác hãng rà khuyến nghị bị bỏ sót hoặc mâu thuẫn.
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
                  Đọc soát trước khi lập chỉ mục
                </h3>
                <p className="text-[14px] leading-6 text-editorial-secondary">
                  Bài mới đăng ở chế độ noindex; biên tập viên đọc soát và đối chiếu các luận điểm quan trọng nhất trên trang nguồn trước khi mở lập chỉ mục.
                </p>
              </div>
            </div>
          </div>
        </section>
      </main>
    </PublicLayout>
  );
}
