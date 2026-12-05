import type { Metadata } from "next";
import { fetchPublicSiteNav } from "@/lib/api";
import { getSiteUrl, SITE_NAME } from "@/lib/editorial";
import PublicLayout from "@/components/PublicLayout";

export const dynamic = "force-dynamic";

const siteUrl = getSiteUrl();
const canonical = `${siteUrl}/chinh-sach-bien-tap`;

export const metadata: Metadata = {
  title: "Chính sách biên tập và đối chiếu nguồn",
  description:
    "Cách Hỏi Đúng Chỗ biên soạn với hỗ trợ AI từ tài liệu chính thức, đối chiếu trích dẫn tự động, đọc soát trước khi lập chỉ mục và xử lý báo lỗi từ độc giả.",
  alternates: { canonical },
  openGraph: {
    type: "website",
    locale: "vi_VN",
    siteName: SITE_NAME,
    title: `Chính sách biên tập và đối chiếu nguồn — ${SITE_NAME}`,
    description:
      "Cách Hỏi Đúng Chỗ biên soạn với hỗ trợ AI từ tài liệu chính thức, đối chiếu trích dẫn tự động và đọc soát trước khi lập chỉ mục.",
    url: canonical,
    images: [`${siteUrl}/covers/default-og.png`],
  },
  twitter: {
    card: "summary_large_image",
    title: `Chính sách biên tập và đối chiếu nguồn — ${SITE_NAME}`,
    description:
      "Cách Hỏi Đúng Chỗ biên soạn với hỗ trợ AI từ tài liệu chính thức, đối chiếu trích dẫn tự động và đọc soát trước khi lập chỉ mục.",
    images: [`${siteUrl}/covers/default-og.png`],
  },
};

export default async function EditorialPolicyPage() {
  const nav = await fetchPublicSiteNav();
  return (
    <PublicLayout nav={nav}>
      <main className="max-w-[680px] mx-auto px-4 sm:px-6 py-12 flex flex-col gap-8">
        <header className="border-b border-editorial-hairline pb-6 flex flex-col gap-3">
          <span className="kicker">Minh bạch biên tập</span>
          <h1 className="font-serif text-[36px] sm:text-[42px] leading-[1.16] font-medium tracking-[-0.02em] text-editorial-ink">
            Chính sách biên tập và đối chiếu nguồn
          </h1>
        </header>

        <ul className="flex flex-col divide-y divide-editorial-hairline border-b border-editorial-hairline text-[18px] leading-[1.7] text-editorial-ink">
          <li className="py-5 first:pt-0">
            <strong>Biên soạn với hỗ trợ AI từ tài liệu chính thức:</strong> Mỗi bài hướng dẫn được AI tổng hợp dựa trên tài liệu gốc của nhà cung cấp và ghi đầy đủ liên kết cùng ngày truy cập trong mục <strong>Nguồn tham khảo</strong>. Chúng tôi ghi rõ nhãn <em>Ban biên tập Hỏi Đúng Chỗ · Biên soạn với hỗ trợ AI</em> và không dùng tên nhân vật cá nhân hư cấu.
          </li>
          <li className="py-5">
            <strong>Đối chiếu trích dẫn tự động &amp; kiểm tra chéo hãng AI:</strong> Mọi thông số kỹ thuật, giới hạn, câu lệnh và đường dẫn menu đều đi kèm trích dẫn nguyên văn từ trang nguồn. Hệ thống tự động tải từng trang nguồn để so khớp chuỗi nguyên văn, đồng thời dùng một mô hình AI từ hãng khác để rà soát xem bài có bỏ sót hay mâu thuẫn khuyến nghị <code>SHOULD</code> / <code>SHOULD NOT</code> / <code>deprecated</code> của tài liệu gốc hay không. Bài viết còn cờ lỗi chưa xử lý sẽ bị chặn xuất bản.
          </li>
          <li className="py-5">
            <strong>Xuất bản <code>noindex</code> trước, con người đọc soát trước khi <code>index</code>:</strong> Bài viết vượt qua kiểm tra tự động sẽ được xuất bản ở chế độ <code>noindex</code>. Biên tập viên đọc soát độ rõ ràng và tự xác nhận 3 luận điểm quan trọng nhất khớp trực tiếp trên trang tài liệu gốc rồi mới chuyển bài sang trạng thái cho phép lập chỉ mục (<code>index</code>).
          </li>
          <li className="py-5">
            <strong>Không bịa đặt thử nghiệm thực tế:</strong> Chúng tôi chỉ mô tả đúng những gì tài liệu chính thức quy định hoặc đã được xác minh trực tiếp. Mỗi bài đều có mục <em>Phạm vi &amp; Giới hạn</em> nêu rõ điều kiện áp dụng.
          </li>
          <li className="py-5">
            <strong>Loại trừ nội dung YMYL:</strong> Chúng tôi không đăng nội dung về chẩn đoán y tế, tư vấn pháp lý, kê khai thuế, đầu tư tài chính cá nhân hoặc hồ sơ visa và nhập cư.
          </li>
          <li className="py-5">
            <strong>Cơ chế báo lỗi tự động đưa bài về <code>noindex</code>:</strong> Ở mục <strong>Thảo luận</strong> cuối mỗi bài, bạn có thể chọn <em>Hỏi thêm</em> hoặc <em>Báo nội dung sai hoặc đã cũ</em>. Mọi phản hồi báo lỗi sẽ lập tức chuyển bài viết đó về chế độ <code>noindex</code> cho đến khi Ban biên tập kiểm tra, sửa đổi (nếu cần) và phê duyệt lại. Nếu phản hồi dẫn đến chỉnh sửa, chúng tôi cập nhật ngày ở đầu bài và gắn nhãn <em>Đã cập nhật vào bài</em>.
          </li>
        </ul>
      </main>
    </PublicLayout>
  );
}
