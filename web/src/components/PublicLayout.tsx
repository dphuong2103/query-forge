import Link from "next/link";
import type { PublicSiteNav } from "@/lib/api";
import PublicHeader from "./PublicHeader";

export default function PublicLayout({
  nav,
  children,
}: {
  nav: PublicSiteNav;
  children: React.ReactNode;
}) {
  return (
    <div className="min-h-screen flex flex-col bg-editorial-paper text-editorial-ink">
      <PublicHeader categories={nav.categories} />

      <div id="main-content" className="flex-1">
        {children}
      </div>

      <footer className="border-t border-editorial-hairline bg-editorial-paper mt-16">
        <div className="max-w-[1200px] mx-auto px-4 sm:px-6 lg:px-8 py-8 flex flex-col md:flex-row md:items-center md:justify-between gap-4 text-[14px] leading-5 text-editorial-secondary">
          <p>
            © 2026 Hỏi Đúng Chỗ (hoidungcho.com) — {nav.site.umbrella_description}.
          </p>
          <nav
            aria-label="Liên kết chân trang"
            className="flex flex-wrap items-center gap-x-6 gap-y-2"
          >
            <Link
              href="/gioi-thieu"
              className="hover:text-editorial-accent transition-colors"
            >
              Giới thiệu
            </Link>
            <Link
              href="/chinh-sach-bien-tap"
              className="hover:text-editorial-accent transition-colors"
            >
              Chính sách biên tập
            </Link>
            <Link
              href="/cong-khai-tiep-thi"
              className="hover:text-editorial-accent transition-colors"
            >
              Công khai liên kết tiếp thị
            </Link>
            <Link
              href="/chinh-sach-bao-mat"
              className="hover:text-editorial-accent transition-colors"
            >
              Bảo mật
            </Link>
            <Link
              href="/lien-he"
              className="hover:text-editorial-accent transition-colors"
            >
              Liên hệ
            </Link>
            <a
              href="/rss.xml"
              className="text-editorial-accent hover:underline"
            >
              RSS
            </a>
          </nav>
        </div>
      </footer>
    </div>
  );
}
