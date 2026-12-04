import fs from "node:fs";
import path from "node:path";

export const SITE_NAME = "Hỏi Đúng Chỗ";
export const SITE_DOMAIN = "hoidungcho.com";

export function getSiteUrl(): string {
  return (process.env.NEXT_PUBLIC_SITE_URL || "https://hoidungcho.com").replace(
    /\/$/,
    ""
  );
}

/**
 * Format an ISO timestamp or YYYY-MM-DD string consistently as dd/mm/yyyy in UTC/VN-safe form.
 */
export function formatDateVN(input: string | null | undefined): string {
  if (!input) return "";
  const d = new Date(input);
  if (Number.isNaN(d.getTime())) return input;
  const dd = String(d.getDate()).padStart(2, "0");
  const mm = String(d.getMonth() + 1).padStart(2, "0");
  const yyyy = d.getFullYear();
  return `${dd}/${mm}/${yyyy}`;
}

/**
 * Resolve static typographic cover paths for a given article slug,
 * falling back to /covers/default.* if the specific slug file hasn't been generated yet.
 */
export function resolveCoverAssets(slug: string): {
  webp: string;
  smWebp: string;
  ogPng: string;
} {
  const safeSlug = (slug || "").replace(/[^a-z0-9-]/gi, "");
  const publicCoversDir = path.join(process.cwd(), "public", "covers");
  const webpExists =
    safeSlug && fs.existsSync(path.join(publicCoversDir, `${safeSlug}.webp`));
  const smExists =
    safeSlug &&
    fs.existsSync(path.join(publicCoversDir, `${safeSlug}-sm.webp`));
  const ogExists =
    safeSlug &&
    fs.existsSync(path.join(publicCoversDir, `${safeSlug}-og.png`));

  return {
    webp: webpExists ? `/covers/${safeSlug}.webp` : "/covers/default.webp",
    smWebp: smExists ? `/covers/${safeSlug}-sm.webp` : "/covers/default-sm.webp",
    ogPng: ogExists ? `/covers/${safeSlug}-og.png` : "/covers/default-og.png",
  };
}
