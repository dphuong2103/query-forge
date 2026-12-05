import type { Metadata } from "next";
import Link from "next/link";
import { fetchPublicSiteNav } from "@/lib/api";
import { getSiteUrl, SITE_NAME } from "@/lib/editorial";
import PublicLayout from "@/components/PublicLayout";

export const dynamic = "force-dynamic";

const siteUrl = getSiteUrl();
const canonical = `${siteUrl}/gioi-thieu`;

export const metadata: Metadata = {
  title: "Giới thiệu & Quy trình biên soạn",
  description:
    "Giới thiệu Hỏi Đúng Chỗ (hoidungcho.com) và quy trình biên soạn với hỗ trợ AI, đối chiếu trích dẫn tự động từ tài liệu chính thức, và đọc soát trước khi lập chỉ mục.",
  alternates: { canonical },
  openGraph: {
    type: "website",
    locale: "vi_VN",
    siteName: SITE_NAME,
    title: `Giới thiệu — ${SITE_NAME}`,
    description:
      "Quy trình biên soạn với hỗ trợ AI, đối chiếu trích dẫn tự động và đọc soát biên tập tại Hỏi Đúng Chỗ.",
    url: canonical,
    images: [`${siteUrl}/covers/default-og.png`],
  },
  twitter: {
    card: "summary_large_image",
    title: `Giới thiệu — ${SITE_NAME}`,
    description:
      "Quy trình biên soạn với hỗ trợ AI, đối chiếu trích dẫn tự động và đọc soát biên tập tại Hỏi Đúng Chỗ.",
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
            <strong>Hỏi Đúng Chỗ</strong> (hoidungcho.com) là chuyên trang hướng dẫn kỹ thuật tiếng Việt do <strong>Ban biên tập Hỏi Đúng Chỗ</strong> vận hành với sự hỗ trợ của AI. Chúng tôi tập trung giải quyết các lỗi thiết lập và vận hành phổ biến khi dùng email tên miền riêng, bán hàng quốc tế, tự động hoá và WordPress.
          </p>
          <p>
            Chúng tôi minh bạch về cách tạo nội dung: các bài viết không phải trải nghiệm thử nghiệm phần cứng cá nhân hay bút danh nhân vật hư cấu, mà được biên soạn từ tài liệu chính thức của nhà cung cấp (Google Workspace, Cloudflare, IETF RFC, WordPress, Etsy, Payoneer…) và đi qua quy trình kiểm tra nhiều lớp trước khi cho phép công cụ tìm kiếm lập chỉ mục.
          </p>
        </div>

        <section className="pt-8 border-t border-editorial-hairline flex flex-col gap-4">
          <h2 className="font-serif text-[26px] leading-[32px] font-medium text-editorial-ink">
            Quy trình biên soạn &amp; đối chiếu nguồn
          </h2>
          <ol className="divide-y divide-editorial-hairline border-y border-editorial-hairline">
            <li className="py-4 flex flex-col gap-1">
              <h3 className="font-serif text-[20px] font-medium text-editorial-ink">
                1. Biên soạn bản nháp AI từ tài liệu chính thức
              </h3>
              <p className="text-[15px] leading-6 text-editorial-secondary">
                AI tổng hợp hướng dẫn tiếng Việt trực tiếp từ trang tài liệu gốc của nhà cung cấp và lập bảng ánh xạ cho mọi thông số, giới hạn, câu lệnh và đường dẫn menu kèm trích dẫn nguyên văn.
              </p>
            </li>
            <li className="py-4 flex flex-col gap-1">
              <h3 className="font-serif text-[20px] font-medium text-editorial-ink">
                2. Kiểm tra trích dẫn tự động &amp; rà soát AI chéo hãng
              </h3>
              <p className="text-[15px] leading-6 text-editorial-secondary">
                Hệ thống tự động tải từng trang nguồn gốc để so khớp nguyên văn trích dẫn (exact/normalized match). Đồng thời, một mô hình AI từ nhà cung cấp khác rà soát riêng xem tài liệu gốc có khuyến nghị <code>SHOULD NOT</code>, <code>deprecated</code> hay cảnh báo nào bị bản nháp bỏ sót hoặc mâu thuẫn hay không. Bài còn cờ lỗi chưa xử lý sẽ không được xuất bản.
              </p>
            </li>
            <li className="py-4 flex flex-col gap-1">
              <h3 className="font-serif text-[20px] font-medium text-editorial-ink">
                3. Xuất bản tạm thời (noindex) &amp; đọc soát bởi con người trước khi lập chỉ mục
              </h3>
              <p className="text-[15px] leading-6 text-editorial-secondary">
                Bài viết đạt kiểm tra tự động sẽ hiển thị ở chế độ <code>noindex</code>. Biên tập viên đọc soát lại độ rõ ràng và tự kiểm tra trực tiếp 3 luận điểm quan trọng nhất trên trang nguồn gốc trước khi chuyển bài sang trạng thái cho phép lập chỉ mục (<code>index</code>).
              </p>
            </li>
            <li className="py-4 flex flex-col gap-1">
              <h3 className="font-serif text-[20px] font-medium text-editorial-ink">
                4. Rà soát lại ngay khi độc giả báo lỗi
              </h3>
              <p className="text-[15px] leading-6 text-editorial-secondary">
                Khi có độc giả gửi phản hồi <em>Báo nội dung sai hoặc đã cũ</em> ở mục Thảo luận, bài viết lập tức quay về trạng thái <code>noindex</code> cho đến khi Ban biên tập kiểm tra, cập nhật và phê duyệt lại.
              </p>
            </li>
          </ol>
          <p className="text-[15px] leading-6 text-editorial-secondary">
            Xem đầy đủ chuẩn mực biên tập, giới hạn phạm vi và quy tắc duyệt bình luận tại{" "}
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
