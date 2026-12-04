import type { Config } from "tailwindcss";

const config: Config = {
  content: ["./src/**/*.{js,ts,jsx,tsx,mdx}"],
  theme: {
    extend: {
      colors: {
        // Editorial Design System — Hỏi Đúng Chỗ
        "editorial-paper": "#FBFAF7",
        "editorial-ink": "#141414",
        "editorial-secondary": "#5C5C5C",
        "editorial-hairline": "#E6E3DC",
        "editorial-accent": "#B33A1F",
        "editorial-code-bg": "#F3F1EC",

        // Admin Studio semantic tokens (QueryForge Studio)
        primary: "#B33A1F",
        "on-primary": "#FBFAF7",
        "primary-container": "#FAF1EE",
        "on-primary-container": "#8F2D17",
        "primary-border": "#E8C5BC",
        amber: "#B45309",
        "on-amber": "#141414",
        "amber-container": "#FEF3C7",
        "on-amber-container": "#92400E",
        success: "#15803D",
        "on-success": "#FFFFFF",
        "success-container": "#DCFCE7",
        "on-success-container": "#166534",
        danger: "#B91C1C",
        "on-danger": "#FFFFFF",
        "danger-container": "#FEE2E2",
        "on-danger-container": "#991B1B",
        "light-surface": "#FBFAF7",
        "light-surface-card": "#FFFFFF",
        "light-surface-muted": "#F3F1EC",
        "light-border": "#E6E3DC",
        "light-on-surface": "#141414",
        "light-on-surface-variant": "#5C5C5C",
        "light-admin-surface": "#F8FAFC",
        "light-admin-border": "#E2E8F0",
        "light-admin-on-surface": "#0F172A",
        "light-admin-on-surface-variant": "#475569",
      },
      spacing: {
        "gutter-xs": "4px",
        "gutter-sm": "8px",
        "gutter-md": "16px",
        "gutter-lg": "24px",
        "gutter-xl": "32px",
        section: "48px",
        "page-margin": "24px",
      },
      fontFamily: {
        serif: ["var(--font-newsreader)", "Georgia", "serif"],
        sans: ["var(--font-inter)", "system-ui", "sans-serif"],
        display: ["var(--font-newsreader)", "Georgia", "serif"],
        headline: ["var(--font-newsreader)", "Georgia", "serif"],
        title: ["var(--font-inter)", "system-ui", "sans-serif"],
        body: ["var(--font-inter)", "system-ui", "sans-serif"],
        label: ["var(--font-inter)", "system-ui", "sans-serif"],
        code: ["var(--font-jetbrains-mono)", "ui-monospace", "monospace"],
      },
    },
  },
  plugins: [],
};

export default config;
