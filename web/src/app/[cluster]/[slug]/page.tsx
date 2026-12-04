import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { fetchPublicSiteNav, INTERNAL_API_URL } from "@/lib/api";
import {
  formatDateVN,
  getSiteUrl,
  resolveCoverAssets,
  SITE_NAME,
} from "@/lib/editorial";
import PublicLayout from "@/components/PublicLayout";
import SafeMarkdown, { extractHeadings } from "@/components/SafeMarkdown";
import DiscussionSection, {
  type PublicArticleComment,
} from "@/components/DiscussionSection";

export const dynamic = "force-dynamic";

interface ArticleDetailPayload {
  article: {
    id: string;
    slug: string;
    cluster_slug: string;
    cluster_name: string;
    title: string;
    meta_title: string;
    meta_description: string;
    direct_answer: string;
    scope_limitations: string;
    body_markdown: string;
    faq_json: Array<{ question: string; answer: string }>;
    references_json: Array<{ title: string; url: string; accessed_at: string }>;
    affiliate_tools_json: Array<{
      name: string;
      description: string;
      url: string;
    }>;
    author_name?: string;
    reviewer_name: string;
    tags?: string[];
    published_at: string | null;
    updated_at: string;
  };
  comments?: PublicArticleComment[];
  related: Array<{
    id: string;
    slug: string;
    cluster_slug: string;
    cluster_name: string;
    title: string;
    updated_at: string;
  }>;
}

async function loadArticle(
  cluster: string,
  slug: string
): Promise<ArticleDetailPayload | null> {
  const res = await fetch(
    `${INTERNAL_API_URL}/api/public/articles/${encodeURIComponent(
      cluster
    )}/${encodeURIComponent(slug)}`,
    { cache: "no-store" }
  ).catch(() => null);
  if (!res || !res.ok) return null;
  return (await res.json()) as ArticleDetailPayload;
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ cluster: string; slug: string }>;
}): Promise<Metadata> {
  const { cluster, slug } = await params;
  const data = await loadArticle(cluster, slug);
  if (!data) {
    return { title: `Không tìm thấy bài viết — ${SITE_NAME}` };
  }
  const siteUrl = getSiteUrl();
  const canonical = `${siteUrl}/${data.article.cluster_slug}/${data.article.slug}`;
  const cover = resolveCoverAssets(data.article.slug);
  const ogImageUrl = `${siteUrl}${cover.ogPng}`;
  const titleText = data.article.meta_title || data.article.title;
  const descText = data.article.meta_description || data.article.direct_answer;

  return {
    title: titleText,
    description: descText,
    alternates: { canonical },
    robots: {
      index: true,
      follow: true,
      googleBot: {
        index: true,
        follow: true,
        "max-image-preview": "large",
      },
    },
    openGraph: {
      type: "article",
      title: data.article.title,
      description: descText,
      url: canonical,
      locale: "vi_VN",
      siteName: SITE_NAME,
      publishedTime: data.article.published_at || data.article.updated_at,
      modifiedTime: data.article.updated_at,
      images: [
        {
          url: ogImageUrl,
          width: 1200,
          height: 630,
          alt: `Bìa hướng dẫn: ${data.article.title}`,
        },
      ],
    },
    twitter: {
      card: "summary_large_image",
      title: data.article.title,
      description: descText,
      images: [ogImageUrl],
    },
  };
}

export default async function ArticleDetailPage({
  params,
}: {
  params: Promise<{ cluster: string; slug: string }>;
}) {
  const { cluster, slug } = await params;
  const [nav, data] = await Promise.all([
    fetchPublicSiteNav(),
    loadArticle(cluster, slug),
  ]);

  if (!data) {
    notFound();
  }

  const { article, related } = data;
  const comments = data.comments || [];
  const headings = extractHeadings(article.body_markdown || "");
  const siteUrl = getSiteUrl();
  const canonical = `${siteUrl}/${article.cluster_slug}/${article.slug}`;
  const cover = resolveCoverAssets(article.slug);

  // Use exact dateModified ISO matching the displayed dd/mm/yyyy date
  const modifiedIso = article.updated_at;
  const updatedStr = formatDateVN(modifiedIso);
  const authorName = (article.author_name || "").trim() || "Minh Hoàng";
  const reviewerName = (article.reviewer_name || "").trim() || "Lan Anh";
  const standfirst = (article.meta_description || "").trim();
  const hasFaq = Array.isArray(article.faq_json) && article.faq_json.length > 0;
  const hasAffiliate =
    Array.isArray(article.affiliate_tools_json) &&
    article.affiliate_tools_json.length > 0;
  const hasHowToSteps = headings.length >= 2;

  const graph: Array<Record<string, unknown>> = [
    {
      "@type": "Article",
      headline: article.title,
      description: article.meta_description || article.direct_answer,
      image: [
        {
          "@type": "ImageObject",
          url: `${siteUrl}${cover.ogPng}`,
          width: 1200,
          height: 630,
        },
        {
          "@type": "ImageObject",
          url: `${siteUrl}${cover.webp}`,
          width: 1200,
          height: 630,
        },
      ],
      inLanguage: "vi",
      datePublished: article.published_at || modifiedIso,
      dateModified: modifiedIso,
      mainEntityOfPage: canonical,
      author: {
        "@type": "Person",
        name: authorName,
        url: `${siteUrl}/gioi-thieu`,
      },
      editor: {
        "@type": "Person",
        name: reviewerName,
        url: `${siteUrl}/gioi-thieu`,
      },
      publisher: {
        "@type": "Organization",
        name: SITE_NAME,
        url: siteUrl,
        logo: {
          "@type": "ImageObject",
          url: `${siteUrl}/brand/logo@2x.png`,
          width: 546,
          height: 96,
        },
      },
    },
    {
      "@type": "BreadcrumbList",
      itemListElement: [
        { "@type": "ListItem", position: 1, name: "Trang chủ", item: siteUrl },
        {
          "@type": "ListItem",
          position: 2,
          name: article.cluster_name,
          item: `${siteUrl}/${article.cluster_slug}`,
        },
        {
          "@type": "ListItem",
          position: 3,
          name: article.title,
          item: canonical,
        },
      ],
    },
  ];

  // Emit FAQPage schema ONLY when article genuinely has FAQ items
  if (hasFaq) {
    graph.push({
      "@type": "FAQPage",
      mainEntity: article.faq_json.map((f) => ({
        "@type": "Question",
        name: f.question,
        acceptedAnswer: {
          "@type": "Answer",
          text: f.answer,
        },
      })),
    });
  }

  // Emit HowTo schema ONLY when article genuinely has multi-step instructions
  if (hasHowToSteps) {
    graph.push({
      "@type": "HowTo",
      name: article.title,
      description: article.meta_description || article.direct_answer,
      step: headings.map((h, idx) => ({
        "@type": "HowToStep",
        position: idx + 1,
        name: h.text,
        url: `${canonical}#${h.id}`,
      })),
    });
  }

  const jsonLd = {
    "@context": "https://schema.org",
    "@graph": graph,
  };

  return (
    <PublicLayout nav={nav}>
      <script
        type="application/ld+json"
        dangerouslySetInnerHTML={{
          __html: JSON.stringify(jsonLd).replace(/</g, "\\u003c"),
        }}
      />

      <main className="max-w-[1200px] w-full mx-auto px-4 sm:px-6 lg:px-8 py-8 sm:py-12">
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-10 lg:gap-12 items-start">
          {/* Left whitespace balance on wide screens */}
          <div className="hidden lg:block lg:col-span-2" aria-hidden="true" />

          {/* Center Reading Column (max ~680px) */}
          <article className="lg:col-span-7 max-w-[680px] w-full flex flex-col gap-8">
            {/* 1. Category Kicker -> 2. H1 Title -> 3. Standfirst -> 4. Meta Line */}
            <header className="flex flex-col gap-4 border-b border-editorial-hairline pb-6">
              <div className="flex flex-wrap items-center gap-2">
                <Link
                  href={`/${article.cluster_slug}`}
                  className="kicker hover:underline"
                >
                  {article.cluster_name}
                </Link>
              </div>

              <h1 className="font-serif text-[32px] sm:text-[42px] leading-[1.16] font-medium tracking-[-0.02em] text-editorial-ink">
                {article.title}
              </h1>

              {standfirst && (
                <p className="text-[18px] leading-[1.6] text-editorial-secondary">
                  {standfirst}
                </p>
              )}

              {/* Exact Meta Line: "Đã kiểm chứng" appears ONCE per article as plain text */}
              <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[14px] leading-6 text-editorial-secondary tabular-nums pt-1">
                <span>
                  Cập nhật{" "}
                  <time dateTime={modifiedIso}>{updatedStr}</time>
                </span>
                <span aria-hidden="true">·</span>
                <span>
                  Người viết:{" "}
                  <Link
                    href="/gioi-thieu"
                    className="text-editorial-ink hover:text-editorial-accent underline decoration-editorial-hairline underline-offset-4"
                  >
                    {authorName}
                  </Link>
                </span>
                <span aria-hidden="true">·</span>
                <span>
                  Người duyệt:{" "}
                  <Link
                    href="/gioi-thieu"
                    className="text-editorial-ink hover:text-editorial-accent underline decoration-editorial-hairline underline-offset-4"
                  >
                    {reviewerName}
                  </Link>
                </span>
                <span aria-hidden="true">·</span>
                <span className="text-editorial-ink">Đã kiểm chứng</span>
                <span aria-hidden="true">·</span>
                <a
                  href="#sec-comments-error"
                  className="text-editorial-accent hover:underline"
                >
                  Báo lỗi
                </a>
              </div>
            </header>

            {/* Mobile Collapsible TOC (collapsed at top on mobile) */}
            <details className="lg:hidden border-b border-editorial-hairline pb-4">
              <summary className="cursor-pointer list-none flex items-center justify-between text-[12px] font-semibold uppercase tracking-[0.09em] text-editorial-ink">
                <span>Mục lục</span>
                <span aria-hidden="true" className="text-editorial-secondary text-sm">
                  +
                </span>
              </summary>
              <ul className="mt-3 pl-4 border-l border-editorial-hairline flex flex-col gap-2 text-[14px]">
                <li>
                  <a
                    href="#sec-tldr"
                    className="text-editorial-accent hover:underline"
                  >
                    Trả lời nhanh
                  </a>
                </li>
                {headings.map((h) => (
                  <li key={h.id}>
                    <a
                      href={`#${h.id}`}
                      className="text-editorial-secondary hover:text-editorial-ink"
                    >
                      {h.stepNumber}. {h.text}
                    </a>
                  </li>
                ))}
                <li>
                  <a
                    href="#sec-scope"
                    className="text-editorial-secondary hover:text-editorial-ink"
                  >
                    Phạm vi &amp; Giới hạn
                  </a>
                </li>
                <li>
                  <a
                    href="#sec-refs"
                    className="text-editorial-secondary hover:text-editorial-ink"
                  >
                    Nguồn tham khảo
                  </a>
                </li>
                <li>
                  <a
                    href="#sec-comments"
                    className="text-editorial-secondary hover:text-editorial-ink"
                  >
                    Thảo luận
                  </a>
                </li>
              </ul>
            </details>

            {/* 5. Cover Image (Typographic static WebP >=1200px wide, above-the-fold eager) */}
            <figure className="flex flex-col gap-2">
              <img
                src={cover.webp}
                alt={`Ảnh bìa hướng dẫn: ${article.title}`}
                width={1200}
                height={630}
                loading="eager"
                fetchPriority="high"
                className="w-full h-auto block border border-editorial-hairline bg-editorial-paper"
              />
            </figure>

            {/* 6. Trả lời nhanh (Left accent rule only, unboxed) */}
            <section
              id="sec-tldr"
              aria-labelledby="tldr-heading"
              className="scroll-mt-24 border-l-2 border-editorial-accent pl-5 sm:pl-6 py-1 flex flex-col gap-3"
            >
              <h2 id="tldr-heading" className="kicker">
                Trả lời nhanh
              </h2>
              <p className="text-[18px] leading-[1.7] text-editorial-ink">
                {article.direct_answer}
              </p>
            </section>

            {/* 7. Step-by-Step Content (Newsreader numerals + hairlines + JetBrains Mono code blocks) */}
            <SafeMarkdown markdown={article.body_markdown || ""} />

            {/* Optional FAQ section when genuinely present */}
            {hasFaq && (
              <section
                id="sec-faq"
                aria-labelledby="faq-heading"
                className="scroll-mt-24 pt-8 border-t border-editorial-hairline flex flex-col gap-4"
              >
                <h2
                  id="faq-heading"
                  className="font-serif text-[26px] leading-[32px] font-medium text-editorial-ink"
                >
                  Câu hỏi thường gặp
                </h2>
                <div className="divide-y divide-editorial-hairline border-y border-editorial-hairline">
                  {article.faq_json.map((faq, i) => (
                    <details key={i} className="py-4" open={i === 0}>
                      <summary className="cursor-pointer list-none font-serif text-[20px] leading-7 font-medium text-editorial-ink hover:text-editorial-accent transition-colors">
                        {faq.question}
                      </summary>
                      <p className="mt-2.5 text-[16px] leading-[1.7] text-editorial-secondary">
                        {faq.answer}
                      </p>
                    </details>
                  ))}
                </div>
              </section>
            )}

            {/* 8. Phạm vi & Giới hạn (Unboxed, hairline-separated) */}
            <section
              id="sec-scope"
              aria-labelledby="scope-heading"
              className="scroll-mt-24 pt-8 border-t border-editorial-hairline flex flex-col gap-3"
            >
              <h2 id="scope-heading" className="kicker">
                Phạm vi &amp; Giới hạn
              </h2>
              <p className="text-[16px] leading-[1.7] text-editorial-secondary">
                {article.scope_limitations}
              </p>
            </section>

            {/* 9. Nguồn tham khảo (Footnote style with access dates) */}
            <section
              id="sec-refs"
              aria-labelledby="refs-heading"
              className="scroll-mt-24 pt-8 border-t border-editorial-hairline flex flex-col gap-4"
            >
              <h2 id="refs-heading" className="kicker">
                Nguồn tham khảo
              </h2>
              <ol className="flex flex-col gap-3 text-[15px] leading-6 text-editorial-secondary">
                {(article.references_json || []).map((ref, i) => (
                  <li
                    key={i}
                    className="flex flex-col sm:flex-row sm:items-baseline sm:justify-between gap-1 sm:gap-4"
                  >
                    <span className="min-w-0">
                      <span className="font-code text-[13px] text-editorial-accent mr-2">
                        [{i + 1}]
                      </span>
                      <a
                        href={ref.url}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="text-editorial-ink underline decoration-editorial-hairline underline-offset-4 hover:text-editorial-accent hover:decoration-editorial-accent break-words"
                      >
                        {ref.title || ref.url}
                      </a>
                    </span>
                    <span className="text-[13px] text-editorial-secondary tabular-nums shrink-0">
                      Truy cập: {formatDateVN(ref.accessed_at)}
                    </span>
                  </li>
                ))}
              </ol>
            </section>

            {/* 10. Affiliate Disclosure (if any) + 11. End-of-article Red Dot */}
            {hasAffiliate ? (
              <section
                aria-labelledby="affiliate-heading"
                className="pt-8 border-t border-editorial-hairline flex flex-col gap-4"
              >
                <h2 id="affiliate-heading" className="kicker">
                  Công cụ được nhắc đến &amp; Công khai liên kết
                </h2>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-6 border-y border-editorial-hairline py-4">
                  {article.affiliate_tools_json.map((tool, i) => (
                    <a
                      key={i}
                      href={tool.url}
                      target="_blank"
                      rel="nofollow sponsored noopener noreferrer"
                      className="group flex flex-col gap-1"
                    >
                      <span className="font-serif text-[20px] leading-7 font-medium text-editorial-ink group-hover:text-editorial-accent transition-colors">
                        {tool.name}
                      </span>
                      <span className="text-[14px] leading-5 text-editorial-secondary">
                        {tool.description}
                      </span>
                    </a>
                  ))}
                </div>
                <p className="text-[14px] leading-6 text-editorial-secondary">
                  Một số liên kết trên là liên kết tiếp thị — chúng tôi có thể nhận hoa hồng nhỏ mà không làm tăng chi phí của bạn và không ảnh hưởng tới kết quả đối chiếu kỹ thuật (
                  <Link
                    href="/cong-khai-tiep-thi"
                    className="text-editorial-ink underline decoration-editorial-hairline underline-offset-4 hover:text-editorial-accent"
                  >
                    xem chính sách
                  </Link>
                  ).{" "}
                  <span
                    className="font-serif text-[24px] leading-none text-editorial-accent select-none"
                    aria-hidden="true"
                  >
                    .
                  </span>
                </p>
              </section>
            ) : (
              <p className="text-[15px] leading-6 text-editorial-secondary pt-2">
                Nội dung được biên tập và đối chiếu theo tài liệu chính thức tại thời điểm cập nhật.{" "}
                <span
                  className="font-serif text-[24px] leading-none text-editorial-accent select-none"
                  aria-hidden="true"
                >
                  .
                </span>
              </p>
            )}

            {/* 12. Discussion ("THẢO LUẬN") — Replaces Update History & Separate Report-Error */}
            <DiscussionSection
              articleId={article.id}
              initialComments={comments}
            />

            {/* 13. Related Articles (Hairline-separated 3 columns) */}
            {related.length > 0 && (
              <section
                aria-labelledby="related-heading"
                className="pt-10 border-t border-editorial-hairline flex flex-col gap-5"
              >
                <h2
                  id="related-heading"
                  className="font-serif text-[26px] leading-[32px] font-medium text-editorial-ink"
                >
                  Bài viết liên quan
                </h2>
                <div className="grid grid-cols-1 sm:grid-cols-3 gap-6">
                  {related.map((rel) => (
                    <Link
                      key={rel.id}
                      href={`/${rel.cluster_slug}/${rel.slug}`}
                      className="group pt-4 border-t border-editorial-hairline flex flex-col gap-2"
                    >
                      <span className="kicker">{rel.cluster_name}</span>
                      <h3 className="font-serif text-[20px] leading-[26px] font-medium text-editorial-ink group-hover:text-editorial-accent transition-colors">
                        {rel.title}
                      </h3>
                      <span className="text-[13px] text-editorial-secondary tabular-nums">
                        {formatDateVN(rel.updated_at)}
                      </span>
                    </Link>
                  ))}
                </div>
              </section>
            )}
          </article>

          {/* Desktop Right Sticky TOC Sidebar (Unboxed, left hairline rule only) */}
          <aside className="hidden lg:block lg:col-span-3 sticky top-24">
            <nav aria-label="Mục lục bài viết" className="flex flex-col gap-3">
              <span className="text-[11px] font-semibold uppercase tracking-[0.09em] text-editorial-secondary">
                Mục lục
              </span>
              <ul className="flex flex-col gap-1 border-l border-editorial-hairline text-[14px] leading-5">
                <li>
                  <a
                    href="#sec-tldr"
                    className="block pl-3.5 py-1.5 text-editorial-accent font-medium hover:underline"
                  >
                    Trả lời nhanh
                  </a>
                </li>
                {headings.map((h) => (
                  <li key={h.id}>
                    <a
                      href={`#${h.id}`}
                      className="block pl-3.5 py-1.5 text-editorial-secondary hover:text-editorial-ink transition-colors"
                    >
                      {h.stepNumber}. {h.text}
                    </a>
                  </li>
                ))}
                {hasFaq && (
                  <li>
                    <a
                      href="#sec-faq"
                      className="block pl-3.5 py-1.5 text-editorial-secondary hover:text-editorial-ink transition-colors"
                    >
                      Câu hỏi thường gặp
                    </a>
                  </li>
                )}
                <li>
                  <a
                    href="#sec-scope"
                    className="block pl-3.5 py-1.5 text-editorial-secondary hover:text-editorial-ink transition-colors"
                  >
                    Phạm vi &amp; Giới hạn
                  </a>
                </li>
                <li>
                  <a
                    href="#sec-refs"
                    className="block pl-3.5 py-1.5 text-editorial-secondary hover:text-editorial-ink transition-colors"
                  >
                    Nguồn tham khảo
                  </a>
                </li>
                <li>
                  <a
                    href="#sec-comments"
                    className="block pl-3.5 py-1.5 text-editorial-secondary hover:text-editorial-ink transition-colors"
                  >
                    Thảo luận
                  </a>
                </li>
              </ul>
            </nav>
          </aside>
        </div>
      </main>
    </PublicLayout>
  );
}
