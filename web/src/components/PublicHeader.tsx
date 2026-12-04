"use client";

import Link from "next/link";
import { Fragment, useEffect, useState } from "react";
import type { PublicHubItem } from "@/lib/api";

export default function PublicHeader({
  categories,
}: {
  categories: PublicHubItem[];
}) {
  const [menuOpen, setMenuOpen] = useState(false);

  useEffect(() => {
    if (!menuOpen) return;
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape") setMenuOpen(false);
    }
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    window.addEventListener("keydown", onKeyDown);
    return () => {
      document.body.style.overflow = prevOverflow;
      window.removeEventListener("keydown", onKeyDown);
    };
  }, [menuOpen]);

  return (
    <>
      <header className="sticky top-0 z-30 bg-editorial-paper border-b border-editorial-hairline">
        <div className="max-w-[1200px] mx-auto px-4 sm:px-6 lg:px-8 h-16 flex items-center justify-between gap-6">
          {/* Left: Outlined SVG Wordmark (~24px tall) */}
          <Link
            href="/"
            aria-label="Hỏi Đúng Chỗ"
            className="shrink-0 inline-flex items-center py-1"
          >
            <img
              src="/brand/logo.svg"
              alt="Hỏi Đúng Chỗ"
              width={137}
              height={24}
              className="h-6 w-auto block"
            />
          </Link>

          {/* Desktop Center Nav: 4 categories separated by "·" */}
          <nav
            aria-label="Điều hướng chuyên mục"
            className="hidden lg:flex items-center gap-3 text-[14px] leading-5 text-editorial-secondary whitespace-nowrap"
          >
            {categories.map((cat, idx) => (
              <Fragment key={cat.slug}>
                {idx > 0 && (
                  <span
                    aria-hidden="true"
                    className="text-editorial-secondary/60 select-none"
                  >
                    ·
                  </span>
                )}
                <Link
                  href={`/${cat.slug}`}
                  className="hover:text-editorial-accent transition-colors duration-150"
                >
                  {cat.name}
                </Link>
              </Fragment>
            ))}
          </nav>

          {/* Right: Search icon (desktop & mobile) + Mobile menu toggle */}
          <div className="flex items-center gap-2 shrink-0">
            <Link
              href="/tim-kiem"
              aria-label="Tìm kiếm hướng dẫn"
              className="inline-flex items-center justify-center w-10 h-10 text-editorial-ink hover:text-editorial-accent transition-colors duration-150"
            >
              <svg
                width="18"
                height="18"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.5"
                strokeLinecap="round"
                strokeLinejoin="round"
                aria-hidden="true"
              >
                <circle cx="11" cy="11" r="8" />
                <line x1="21" y1="21" x2="16.65" y2="16.65" />
              </svg>
            </Link>

            <button
              type="button"
              onClick={() => setMenuOpen(true)}
              aria-label="Mở trình đơn"
              aria-expanded={menuOpen}
              aria-controls="mobile-fullscreen-nav"
              className="lg:hidden inline-flex items-center justify-center w-10 h-10 text-editorial-ink hover:text-editorial-accent transition-colors duration-150"
            >
              <svg
                width="20"
                height="20"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.5"
                strokeLinecap="round"
                aria-hidden="true"
              >
                <line x1="3" y1="6" x2="21" y2="6" />
                <line x1="3" y1="12" x2="21" y2="12" />
                <line x1="3" y1="18" x2="21" y2="18" />
              </svg>
            </button>
          </div>
        </div>
      </header>

      {/* Mobile Full-Screen Plain Text Menu (NO card-style drawer, NO shadows) */}
      {menuOpen && (
        <div
          id="mobile-fullscreen-nav"
          role="dialog"
          aria-modal="true"
          aria-label="Trình đơn điều hướng"
          className="fixed inset-0 z-50 bg-editorial-paper text-editorial-ink flex flex-col lg:hidden overflow-y-auto"
        >
          <div className="px-4 sm:px-6 h-16 border-b border-editorial-hairline flex items-center justify-between shrink-0">
            <Link
              href="/"
              aria-label="Hỏi Đúng Chỗ"
              onClick={() => setMenuOpen(false)}
              className="inline-flex items-center"
            >
              <img
                src="/brand/logo.svg"
                alt="Hỏi Đúng Chỗ"
                width={137}
                height={24}
                className="h-6 w-auto block"
              />
            </Link>
            <button
              type="button"
              onClick={() => setMenuOpen(false)}
              aria-label="Đóng trình đơn"
              className="inline-flex items-center justify-center h-10 px-2 text-sm text-editorial-ink hover:text-editorial-accent"
            >
              Đóng
            </button>
          </div>

          <nav
            aria-label="Chuyên mục và giới thiệu"
            className="flex-1 px-4 sm:px-6 py-8 flex flex-col gap-8"
          >
            <div className="flex flex-col">
              <span className="kicker mb-3">Chuyên mục</span>
              <ul className="divide-y divide-editorial-hairline border-y border-editorial-hairline">
                {categories.map((cat) => (
                  <li key={cat.slug}>
                    <Link
                      href={`/${cat.slug}`}
                      onClick={() => setMenuOpen(false)}
                      className="block py-4 font-serif text-[24px] leading-8 font-medium text-editorial-ink hover:text-editorial-accent"
                    >
                      {cat.name}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>

            <div className="flex flex-col">
              <span className="kicker mb-3">Tòa soạn</span>
              <ul className="divide-y divide-editorial-hairline border-y border-editorial-hairline text-[16px]">
                <li>
                  <Link
                    href="/tim-kiem"
                    onClick={() => setMenuOpen(false)}
                    className="block py-3 text-editorial-ink hover:text-editorial-accent"
                  >
                    Tìm kiếm
                  </Link>
                </li>
                <li>
                  <Link
                    href="/gioi-thieu"
                    onClick={() => setMenuOpen(false)}
                    className="block py-3 text-editorial-ink hover:text-editorial-accent"
                  >
                    Giới thiệu &amp; Kiểm chứng
                  </Link>
                </li>
                <li>
                  <Link
                    href="/chinh-sach-bien-tap"
                    onClick={() => setMenuOpen(false)}
                    className="block py-3 text-editorial-ink hover:text-editorial-accent"
                  >
                    Chính sách biên tập
                  </Link>
                </li>
                <li>
                  <Link
                    href="/lien-he"
                    onClick={() => setMenuOpen(false)}
                    className="block py-3 text-editorial-ink hover:text-editorial-accent"
                  >
                    Liên hệ
                  </Link>
                </li>
              </ul>
            </div>
          </nav>
        </div>
      )}
    </>
  );
}
