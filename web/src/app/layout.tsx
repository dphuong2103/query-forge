import type { Metadata } from "next";
import { Inter, JetBrains_Mono, Newsreader } from "next/font/google";
import "./globals.css";

const newsreader = Newsreader({
  subsets: ["latin", "vietnamese"],
  weight: ["500"],
  variable: "--font-newsreader",
  display: "swap",
});

const inter = Inter({
  subsets: ["latin", "vietnamese"],
  weight: ["400", "500", "600"],
  variable: "--font-inter",
  display: "swap",
});

const jetbrainsMono = JetBrains_Mono({
  subsets: ["latin", "vietnamese"],
  weight: ["400", "500"],
  variable: "--font-jetbrains-mono",
  display: "swap",
});

const siteUrl = (
  process.env.NEXT_PUBLIC_SITE_URL || "https://hoidungcho.com"
).replace(/\/$/, "");

export const metadata: Metadata = {
  metadataBase: new URL(siteUrl),
  title: {
    default: "Hỏi Đúng Chỗ — Câu trả lời tiếng Việt cho câu hỏi thật",
    template: "%s — Hỏi Đúng Chỗ",
  },
  description:
    "Hướng dẫn thực tế bằng tiếng Việt về công cụ số cho người kinh doanh online và doanh nghiệp nhỏ, đối chiếu trực tiếp từ tài liệu chính thức.",
  alternates: {
    canonical: siteUrl,
  },
  robots: {
    index: true,
    follow: true,
    googleBot: {
      index: true,
      follow: true,
      "max-image-preview": "large",
    },
  },
  icons: {
    icon: [
      { url: "/brand/favicon.ico", sizes: "16x16 32x32" },
      { url: "/brand/favicon.svg", type: "image/svg+xml" },
      { url: "/brand/icon-192.png", sizes: "192x192", type: "image/png" },
      { url: "/brand/icon-512.png", sizes: "512x512", type: "image/png" },
    ],
    apple: [
      { url: "/brand/apple-touch-icon.png", sizes: "180x180", type: "image/png" },
    ],
  },
  openGraph: {
    type: "website",
    locale: "vi_VN",
    siteName: "Hỏi Đúng Chỗ",
    title: "Hỏi Đúng Chỗ — Câu trả lời tiếng Việt cho câu hỏi thật",
    description:
      "Hướng dẫn thực tế bằng tiếng Việt về công cụ số cho người kinh doanh online và doanh nghiệp nhỏ, đối chiếu trực tiếp từ tài liệu chính thức.",
    url: siteUrl,
    images: [
      {
        url: `${siteUrl}/covers/default-og.png`,
        width: 1200,
        height: 630,
        alt: "Hỏi Đúng Chỗ — Hướng dẫn thực tế có dẫn chứng nguồn chính thức",
      },
    ],
  },
  twitter: {
    card: "summary_large_image",
    title: "Hỏi Đúng Chỗ — Câu trả lời tiếng Việt cho câu hỏi thật",
    description:
      "Hướng dẫn thực tế bằng tiếng Việt về công cụ số cho người kinh doanh online và doanh nghiệp nhỏ, đối chiếu trực tiếp từ tài liệu chính thức.",
    images: [`${siteUrl}/covers/default-og.png`],
  },
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  const organizationJsonLd = {
    "@context": "https://schema.org",
    "@type": "Organization",
    name: "Hỏi Đúng Chỗ",
    url: siteUrl,
    logo: {
      "@type": "ImageObject",
      url: `${siteUrl}/brand/logo@2x.png`,
      width: 546,
      height: 96,
    },
  };

  return (
    <html
      lang="vi"
      className={`${newsreader.variable} ${inter.variable} ${jetbrainsMono.variable}`}
    >
      <body className="bg-editorial-paper text-editorial-ink font-sans antialiased min-h-screen flex flex-col">
        <script
          type="application/ld+json"
          dangerouslySetInnerHTML={{
            __html: JSON.stringify(organizationJsonLd).replace(/</g, "\\u003c"),
          }}
        />
        <a
          href="#main-content"
          className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:bg-editorial-ink focus:text-editorial-paper focus:px-4 focus:py-2 focus:text-sm"
        >
          Chuyển đến nội dung chính
        </a>
        {children}
      </body>
    </html>
  );
}
