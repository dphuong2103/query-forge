import type { Metadata } from "next";
import Link from "next/link";
import { fetchPublicSiteNav } from "@/lib/api";
import { getSiteUrl, SITE_NAME } from "@/lib/editorial";
import PublicLayout from "@/components/PublicLayout";

export const dynamic = "force-dynamic";

const siteUrl = getSiteUrl();
const canonical = `${siteUrl}/gioi-thieu`;

export const metadata: Metadata = {
  title: "Giới thiệu & Quy trình kiểm chứng",
  description:
    "Giới thiệu Hỏi Đúng Chỗ (hoidungcho.com), đội ngũ biên tập và quy trình đối chiếu nguồn chính thức trước khi xuất bản.",
  alternates: { canonical },
  openGraph: {
    type: "website",
    locale: "vi_VN",
    siteName: SITE_NAME,
    title: `Giới thiệu — ${SITE_NAME}`,
    description:
      "Đội ngũ biên tập và quy trình đối chiếu nguồn chính thức tại Hỏi Đúng Chỗ.",
    url: canonical,
    images: [`${siteUrl}/covers/default-og.png`],
  },
  twitter: {
    card: "summary_large_image",
    title: `Giới thiệu — ${SITE_NAME}`,
    description:
      "Đội ngũ biên tập và quy trình đối chiếu nguồn chính thức tại Hỏi Đúng Chỗ.",
    images: [`${siteUrl}/covers/default-og.png`],
  },
};

export default async function AboutPage() {
  const nav = await fetchPublicSiteNav();
  return (
    <PublicLayout nav={nav}>
      <main className="max-w-[680px] mx-auto px-4 sm:px-6 py-12 flex flex-col gap-8">
        <header className="border-b border-editorial-hairline pb-6 flex flex-col gap-3">
          <span className="kicker">Về tòa soạn</span>
          <h1 className="font-serif text-[36px] sm:text-[42px] leading-[1.16] font-medium tracking-[-0.02em] text-editorial-ink">
            Giới thiệu Hỏi Đúng Chỗ
          </h1>
        </header>

        <div className="flex flex-col gap-5 text-[18px] leading-[1.7] text-editorial-ink">
          <p>
            <strong>Hỏi Đúng Chỗ</strong> (hoidungcho.com) là chuyên trang hướng dẫn kỹ thuật và vận hành thực tế về{" "}
            <strong>{nav.site.umbrella_description}</strong>. Chúng tôi tập trung giải quyết những lỗi thật, cấu hình thật mà người dùng Việt Nam thường gặp khi làm việc với email tên miền riêng, bán hàng quốc tế, tự động hoá và WordPress.
          </p>
          <p>
            Mỗi bài hướng dẫn được tổng hợp có cấu trúc từ tài liệu gốc của nhà cung cấp (Google Workspace, Cloudflare, Payoneer, Etsy, WordPress, MariaDB…) và bắt buộc qua bước đối chiếu, kiểm chứng thủ công trước khi xuất bản.
          </p>
        </div>

        <section className="pt-8 border-t border-editorial-hairline flex flex-col gap-4">
          <h2 className="font-serif text-[26px] leading-[32px] font-medium text-editorial-ink">
            Người viết &amp; Người duyệt
          </h2>
          <div className="divide-y divide-editorial-hairline border-y border-editorial-hairline">
            <div className="py-4 flex flex-col gap-1">
              <h3 className="font-serif text-[20px] font-medium text-editorial-ink">
                Minh Hoàng — Biên tập kỹ thuật
              </h3>
              <p className="text-[15px] leading-6 text-editorial-secondary">
                Phụ trách kiểm tra cấu hình DNS, xác thực email, Google Apps Script và quản trị máy chủ WordPress/Linux.
              </p>
            </div>
            <div className="py-4 flex flex-col gap-1">
              <h3 className="font-serif text-[20px] font-medium text-editorial-ink">
                Lan Anh — Kiểm chứng nội dung &amp; Vận hành
              </h3>
              <p className="text-[15px] leading-6 text-editorial-secondary">
                Phụ trách đối chiếu liên kết tài liệu chính thức, rà soát phạm vi áp dụng và tiếp nhận phản hồi từ mục Thảo luận.
              </p>
            </div>
          </div>
          <p className="text-[15px] leading-6 text-editorial-secondary">
            Xem chi tiết quy trình rà soát và duyệt bình luận tại{" "}
            <Link
              href="/chinh-sach-bien-tap"
              className="text-editorial-accent hover:underline"
            >
              Chính sách biên tập →
            </Link>
          </p>
        </section>
      </main>
    </PublicLayout>
  );
}
