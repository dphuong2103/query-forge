import type { Metadata } from "next";
import { fetchPublicSiteNav } from "@/lib/api";
import { getSiteUrl, SITE_NAME } from "@/lib/editorial";
import PublicLayout from "@/components/PublicLayout";

export const dynamic = "force-dynamic";

const siteUrl = getSiteUrl();
const canonical = `${siteUrl}/chinh-sach-bien-tap`;

export const metadata: Metadata = {
  title: "Chính sách biên tập và kiểm chứng",
  description:
    "Cách Hỏi Đúng Chỗ đối chiếu tài liệu chính thức, rà soát bài viết, nêu phạm vi áp dụng và duyệt bình luận.",
  alternates: { canonical },
  openGraph: {
    type: "website",
    locale: "vi_VN",
    siteName: SITE_NAME,
    title: `Chính sách biên tập và kiểm chứng — ${SITE_NAME}`,
    description:
      "Cách Hỏi Đúng Chỗ đối chiếu tài liệu chính thức, rà soát bài viết, nêu phạm vi áp dụng và duyệt bình luận.",
    url: canonical,
    images: [`${siteUrl}/covers/default-og.png`],
  },
  twitter: {
    card: "summary_large_image",
    title: `Chính sách biên tập và kiểm chứng — ${SITE_NAME}`,
    description:
      "Cách Hỏi Đúng Chỗ đối chiếu tài liệu chính thức, rà soát bài viết, nêu phạm vi áp dụng và duyệt bình luận.",
    images: [`${siteUrl}/covers/default-og.png`],
  },
};

export default async function EditorialPolicyPage() {
  const nav = await fetchPublicSiteNav();
  return (
    <PublicLayout nav={nav}>
      <main className="max-w-[680px] mx-auto px-4 sm:px-6 py-12 flex flex-col gap-8">
        <header className="border-b border-editorial-hairline pb-6 flex flex-col gap-3">
          <span className="kicker">Chuẩn mực E-E-A-T</span>
          <h1 className="font-serif text-[36px] sm:text-[42px] leading-[1.16] font-medium tracking-[-0.02em] text-editorial-ink">
            Chính sách biên tập và kiểm chứng
          </h1>
        </header>

        <ul className="flex flex-col divide-y divide-editorial-hairline border-b border-editorial-hairline text-[18px] leading-[1.7] text-editorial-ink">
          <li className="py-5 first:pt-0">
            Chúng tôi đối chiếu từng bước cấu hình với tài liệu gốc của nhà cung cấp và ghi ngày truy cập trong mục <strong>Nguồn tham khảo</strong>.
          </li>
          <li className="py-5">
            Chúng tôi không tự động xuất bản hàng loạt. Trước khi đăng, mỗi bài đều có người viết và người duyệt rà soát theo 4 tiêu chí.
          </li>
          <li className="py-5">
            Chúng tôi chỉ mô tả những thử nghiệm đã thực hiện. Mỗi bài đều có mục <em>Phạm vi &amp; Giới hạn</em> và chỉ dùng ảnh chụp thật hoặc sơ đồ kỹ thuật chính xác.
          </li>
          <li className="py-5">
            Chúng tôi không đăng nội dung YMYL về chẩn đoán y tế, tư vấn pháp lý, kê khai thuế, đầu tư tài chính cá nhân hoặc hồ sơ visa và nhập cư.
          </li>
          <li className="py-5">
            Ở mục <strong>Thảo luận</strong> cuối mỗi bài, bạn có thể chọn <em>Hỏi thêm</em> hoặc <em>Báo nội dung sai hoặc đã cũ</em>. Chúng tôi duyệt bình luận trước khi hiển thị để lọc spam. Nếu phản hồi dẫn đến chỉnh sửa, chúng tôi đổi ngày cập nhật ở đầu bài và gắn nhãn <em>Đã cập nhật vào bài</em> cho bình luận đó.
          </li>
        </ul>
      </main>
    </PublicLayout>
  );
}
