import type { Metadata } from "next";
import { fetchPublicSiteNav } from "@/lib/api";
import { getSiteUrl, SITE_NAME } from "@/lib/editorial";
import PublicLayout from "@/components/PublicLayout";

export const dynamic = "force-dynamic";

const siteUrl = getSiteUrl();
const canonical = `${siteUrl}/lien-he`;

export const metadata: Metadata = {
  title: "Liên hệ tòa soạn",
  description:
    "Liên hệ ban biên tập Hỏi Đúng Chỗ (hoidungcho.com) để báo lỗi nội dung hoặc đề xuất câu hỏi mới.",
  alternates: { canonical },
  openGraph: {
    type: "website",
    locale: "vi_VN",
    siteName: SITE_NAME,
    title: `Liên hệ — ${SITE_NAME}`,
    description: "Liên hệ ban biên tập Hỏi Đúng Chỗ (hoidungcho.com).",
    url: canonical,
    images: [`${siteUrl}/covers/default-og.png`],
  },
  twitter: {
    card: "summary_large_image",
    title: `Liên hệ — ${SITE_NAME}`,
    description: "Liên hệ ban biên tập Hỏi Đúng Chỗ (hoidungcho.com).",
    images: [`${siteUrl}/covers/default-og.png`],
  },
};

export default async function ContactPage() {
  const nav = await fetchPublicSiteNav();
  return (
    <PublicLayout nav={nav}>
      <main className="max-w-[680px] mx-auto px-4 sm:px-6 py-12 flex flex-col gap-6">
        <header className="border-b border-editorial-hairline pb-6 flex flex-col gap-3">
          <span className="kicker">Tòa soạn</span>
          <h1 className="font-serif text-[36px] sm:text-[42px] leading-[1.16] font-medium tracking-[-0.02em] text-editorial-ink">
            Liên hệ
          </h1>
        </header>

        <div className="flex flex-col gap-5 text-[18px] leading-[1.7] text-editorial-ink">
          <p>
            Nếu bạn phát hiện bước hướng dẫn đã cũ, liên kết tài liệu gốc thay đổi hoặc muốn đặt câu hỏi mới về{" "}
            {nav.site.umbrella_description}, cách nhanh nhất là chọn mục{" "}
            <strong>Thảo luận</strong> ở cuối bài viết liên quan.
          </p>
          <p>
            Với các trao đổi khác gửi tới ban biên tập, vui lòng viết thư về{" "}
            <a
              href="mailto:bientap@hoidungcho.com"
              className="font-code text-[16px] text-editorial-accent hover:underline"
            >
              bientap@hoidungcho.com
            </a>
            .
          </p>
        </div>
      </main>
    </PublicLayout>
  );
}
