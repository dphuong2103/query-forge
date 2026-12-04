import type { Metadata } from "next";
import { fetchPublicSiteNav } from "@/lib/api";
import { getSiteUrl, SITE_NAME } from "@/lib/editorial";
import PublicLayout from "@/components/PublicLayout";

export const dynamic = "force-dynamic";

const siteUrl = getSiteUrl();
const canonical = `${siteUrl}/chinh-sach-bien-tap`;

export const metadata: Metadata = {
  title: "Chính sách biên tập & Kiểm chứng",
  description:
    "Nguyên tắc đối chiếu tài liệu chính thức, kiểm duyệt thủ công, phạm vi áp dụng và xử lý bình luận phản hồi tại Hỏi Đúng Chỗ.",
  alternates: { canonical },
  openGraph: {
    type: "website",
    locale: "vi_VN",
    siteName: SITE_NAME,
    title: `Chính sách biên tập — ${SITE_NAME}`,
    description:
      "Nguyên tắc đối chiếu tài liệu chính thức và kiểm duyệt bình luận tại Hỏi Đúng Chỗ.",
    url: canonical,
    images: [`${siteUrl}/covers/default-og.png`],
  },
  twitter: {
    card: "summary_large_image",
    title: `Chính sách biên tập — ${SITE_NAME}`,
    description:
      "Nguyên tắc đối chiếu tài liệu chính thức và kiểm duyệt bình luận tại Hỏi Đúng Chỗ.",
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
            Chính sách biên tập &amp; Kiểm chứng
          </h1>
        </header>

        <ul className="flex flex-col divide-y divide-editorial-hairline border-b border-editorial-hairline text-[18px] leading-[1.7] text-editorial-ink">
          <li className="py-5 first:pt-0">
            <strong className="font-semibold">Dẫn chứng tài liệu chính thức:</strong>{" "}
            Mọi bước cấu hình đều đối chiếu tài liệu gốc của nhà cung cấp và ghi rõ ngày truy cập trong mục Nguồn tham khảo.
          </li>
          <li className="py-5">
            <strong className="font-semibold">Kiểm duyệt con người bắt buộc:</strong>{" "}
            Không bật tự xuất bản hàng loạt; mỗi bài đều có người viết và người duyệt rà soát theo checklist 4 tiêu chí trước khi đăng.
          </li>
          <li className="py-5">
            <strong className="font-semibold">Không bịa đặt trải nghiệm thử nghiệm:</strong>{" "}
            Mọi bài viết đều nêu rõ mục <em>Phạm vi &amp; Giới hạn</em> và chỉ sử dụng ảnh chụp thật hoặc sơ đồ kỹ thuật chuẩn xác.
          </li>
          <li className="py-5">
            <strong className="font-semibold">Không bao phủ chủ đề YMYL nhạy cảm:</strong>{" "}
            Từ chối nội dung chẩn đoán y tế, tư vấn pháp lý, kê khai thuế, đầu tư tài chính cá nhân và hồ sơ visa/nhập cư.
          </li>
          <li className="py-5">
            <strong className="font-semibold">Thảo luận &amp; Đính chính từ độc giả:</strong>{" "}
            Độc giả có thể gửi câu hỏi tiếp theo (<em>Hỏi thêm</em>) hoặc báo thông tin đã thay đổi (<em>Báo nội dung sai hoặc đã cũ</em>) trực tiếp trong mục Thảo luận cuối mỗi bài viết. Mọi bình luận đều được kiểm duyệt trước khi hiển thị để chống spam; khi phản hồi dẫn tới cập nhật bài viết, ngày cập nhật ở đầu bài sẽ được làm mới và bình luận được gắn nhãn <em>Đã cập nhật vào bài</em>.
          </li>
        </ul>
      </main>
    </PublicLayout>
  );
}
