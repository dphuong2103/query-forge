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
    "Cách Hỏi Đúng Chỗ (hoidungcho.com) sử dụng liên kết tiếp thị (affiliate).",
  alternates: { canonical },
  openGraph: {
    type: "website",
    locale: "vi_VN",
    siteName: SITE_NAME,
    title: `Công khai liên kết tiếp thị — ${SITE_NAME}`,
    description:
      "Cách Hỏi Đúng Chỗ (hoidungcho.com) sử dụng liên kết tiếp thị (affiliate).",
    url: canonical,
    images: [`${siteUrl}/covers/default-og.png`],
  },
  twitter: {
    card: "summary_large_image",
    title: `Công khai liên kết tiếp thị — ${SITE_NAME}`,
    description:
      "Cách Hỏi Đúng Chỗ (hoidungcho.com) sử dụng liên kết tiếp thị (affiliate).",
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
            Một số bài trên <strong>Hỏi Đúng Chỗ</strong> có thể dùng liên kết tiếp thị (affiliate) đến dịch vụ phần mềm, tên miền hoặc hosting được nhắc trong bài. Các liên kết này giúp duy trì việc biên tập, đối chiếu tài liệu và vận hành website miễn phí cho độc giả.
          </p>
          <p>
            Nếu bạn đăng ký dịch vụ qua liên kết đó, chúng tôi có thể nhận một khoản hoa hồng nhỏ. Bạn vẫn trả mức phí thông thường. Khoản hoa hồng không ảnh hưởng đến nội dung kiểm chứng kỹ thuật hay thứ tự khuyến nghị trong bài.
          </p>
        </div>
      </main>
    </PublicLayout>
  );
}
