import type { Metadata } from "next";
import { fetchPublicSiteNav } from "@/lib/api";
import { getSiteUrl, SITE_NAME } from "@/lib/editorial";
import PublicLayout from "@/components/PublicLayout";

export const dynamic = "force-dynamic";

const siteUrl = getSiteUrl();
const canonical = `${siteUrl}/chinh-sach-bao-mat`;

export const metadata: Metadata = {
  title: "Chính sách bảo mật",
  description:
    "Cách Hỏi Đúng Chỗ (hoidungcho.com) thu thập tối thiểu và bảo vệ dữ liệu độc giả khi gửi bình luận hoặc liên hệ.",
  alternates: { canonical },
  openGraph: {
    type: "website",
    locale: "vi_VN",
    siteName: SITE_NAME,
    title: `Chính sách bảo mật — ${SITE_NAME}`,
    description: "Chính sách bảo mật và quyền riêng tư của Hỏi Đúng Chỗ.",
    url: canonical,
    images: [`${siteUrl}/covers/default-og.png`],
  },
  twitter: {
    card: "summary_large_image",
    title: `Chính sách bảo mật — ${SITE_NAME}`,
    description: "Chính sách bảo mật và quyền riêng tư của Hỏi Đúng Chỗ.",
    images: [`${siteUrl}/covers/default-og.png`],
  },
};

export default async function PrivacyPolicyPage() {
  const nav = await fetchPublicSiteNav();
  return (
    <PublicLayout nav={nav}>
      <main className="max-w-[680px] mx-auto px-4 sm:px-6 py-12 flex flex-col gap-6">
        <header className="border-b border-editorial-hairline pb-6 flex flex-col gap-3">
          <span className="kicker">Quyền riêng tư</span>
          <h1 className="font-serif text-[36px] sm:text-[42px] leading-[1.16] font-medium tracking-[-0.02em] text-editorial-ink">
            Chính sách bảo mật
          </h1>
        </header>

        <div className="flex flex-col gap-5 text-[18px] leading-[1.7] text-editorial-ink">
          <p>
            <strong>Hỏi Đúng Chỗ</strong> hạn chế tối đa việc thu thập dữ liệu cá nhân và không nhúng tiện ích bình luận của bên thứ ba theo dõi hành vi đọc.
          </p>
          <p>
            Khi bạn để lại bình luận hoặc báo nội dung sai trong mục Thảo luận, tên hiển thị và nội dung sẽ được lưu để kiểm duyệt. Nếu bạn cung cấp email (không bắt buộc), email chỉ dùng để thông báo khi tòa soạn phản hồi và tuyệt đối không hiển thị công khai hoặc chia sẻ với bên thứ ba.
          </p>
        </div>
      </main>
    </PublicLayout>
  );
}
