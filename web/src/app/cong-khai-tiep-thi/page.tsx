import type { Metadata } from "next";
import { fetchPublicSiteNav } from "@/lib/api";
import { getSiteUrl, SITE_NAME } from "@/lib/editorial";
import PublicLayout from "@/components/PublicLayout";

export const dynamic = "force-dynamic";

const siteUrl = getSiteUrl();
const canonical = `${siteUrl}/cong-khai-tiep-thi`;

export const metadata: Metadata = {
  title: "Công khai liên kết tiếp thị",
  description:
    "Chính sách minh bạch về liên kết tiếp thị (affiliate) trên Hỏi Đúng Chỗ (hoidungcho.com).",
  alternates: { canonical },
  openGraph: {
    type: "website",
    locale: "vi_VN",
    siteName: SITE_NAME,
    title: `Công khai liên kết tiếp thị — ${SITE_NAME}`,
    description:
      "Chính sách minh bạch về liên kết tiếp thị (affiliate) trên Hỏi Đúng Chỗ.",
    url: canonical,
    images: [`${siteUrl}/covers/default-og.png`],
  },
  twitter: {
    card: "summary_large_image",
    title: `Công khai liên kết tiếp thị — ${SITE_NAME}`,
    description:
      "Chính sách minh bạch về liên kết tiếp thị (affiliate) trên Hỏi Đúng Chỗ.",
    images: [`${siteUrl}/covers/default-og.png`],
  },
};

export default async function AffiliateDisclosurePage() {
  const nav = await fetchPublicSiteNav();
  return (
    <PublicLayout nav={nav}>
      <main className="max-w-[680px] mx-auto px-4 sm:px-6 py-12 flex flex-col gap-6">
        <header className="border-b border-editorial-hairline pb-6 flex flex-col gap-3">
          <span className="kicker">Minh bạch</span>
          <h1 className="font-serif text-[36px] sm:text-[42px] leading-[1.16] font-medium tracking-[-0.02em] text-editorial-ink">
            Công khai liên kết tiếp thị
          </h1>
        </header>

        <div className="flex flex-col gap-5 text-[18px] leading-[1.7] text-editorial-ink">
          <p>
            Để duy trì hoạt động biên tập, đối chiếu tài liệu và hạ tầng miễn phí cho độc giả, một số bài viết trên{" "}
            <strong>Hỏi Đúng Chỗ</strong> có thể chứa liên kết tiếp thị (affiliate) tới các dịch vụ phần mềm, tên miền hoặc hosting được nhắc tới trong hướng dẫn.
          </p>
          <p>
            Nếu bạn đăng ký dịch vụ qua liên kết đó, chúng tôi có thể nhận một khoản hoa hồng nhỏ mà không phát sinh thêm chi phí nào cho bạn. Hoa hồng không bao giờ quyết định tính chính xác kỹ thuật hoặc thứ tự khuyến nghị trong bài viết.
          </p>
        </div>
      </main>
    </PublicLayout>
  );
}
