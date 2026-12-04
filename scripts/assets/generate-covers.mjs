import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { execFileSync } from "node:child_process";
import { Resvg } from "@resvg/resvg-js";
import sharp from "sharp";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(__dirname, "../..");
const FONTS_DIR = path.join(__dirname, "fonts");
const OUT_DIR = path.join(ROOT, "web/public/covers");

fs.mkdirSync(OUT_DIR, { recursive: true });

const FONT_FILES = [
  path.join(FONTS_DIR, "Newsreader-Medium.ttf"),
  path.join(FONTS_DIR, "Newsreader-SemiBold.ttf"),
  path.join(FONTS_DIR, "Inter-Regular.ttf"),
  path.join(FONTS_DIR, "Inter-Medium.ttf"),
  path.join(FONTS_DIR, "Inter-SemiBold.ttf"),
  path.join(FONTS_DIR, "JetBrainsMono-Regular.ttf"),
  path.join(FONTS_DIR, "JetBrainsMono-Medium.ttf"),
];

// Extract raw outlined paths from logo.svg so every cover embeds crisp vector wordmark without <text> issues
const logoSvgRaw = fs.readFileSync(path.join(ROOT, "web/public/brand/logo.svg"), "utf8");
const logoVbMatch = logoSvgRaw.match(/viewBox="([^"]+)"/);
const logoPaths = [...logoSvgRaw.matchAll(/<path d="([^"]+)" fill="([^"]+)"\/>/g)].map((m) => ({
  d: m[1],
  fill: m[2],
}));
const logoViewBox = logoVbMatch ? logoVbMatch[1] : "0 0 200 40";

function escXml(str) {
  return String(str || "")
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&apos;");
}

function wrapText(text, maxCharsPerLine, maxLines = 3) {
  const words = String(text || "").trim().split(/\s+/).filter(Boolean);
  const lines = [];
  let current = "";

  for (const word of words) {
    const candidate = current ? `${current} ${word}` : word;
    if (candidate.length <= maxCharsPerLine || !current) {
      current = candidate;
    } else {
      lines.push(current);
      current = word;
      if (lines.length === maxLines - 1) {
        // Put remaining words on last line, truncating gently if very long
        break;
      }
    }
  }
  if (lines.length < maxLines && current) {
    // Reconstruct remainder if we broke early
    const consumedWords = lines.join(" ").split(/\s+/).filter(Boolean).length;
    const remainder = words.slice(consumedWords).join(" ");
    if (remainder.length > maxCharsPerLine + 8) {
      lines.push(remainder.slice(0, maxCharsPerLine + 5).trimEnd() + "…");
    } else {
      lines.push(remainder);
    }
  }
  return lines;
}

function clusterGeometry(clusterSlug, x, y, scale = 1) {
  switch (clusterSlug) {
    case "email-workspace":
      return `<g transform="translate(${x} ${y}) scale(${scale})">
        <circle cx="56" cy="24" r="46" stroke="#141414" stroke-opacity="0.18" stroke-width="1" fill="none"/>
        <circle cx="56" cy="24" r="30" stroke="#141414" stroke-opacity="0.22" stroke-width="1" fill="none"/>
        <circle cx="56" cy="24" r="14" stroke="#B33A1F" stroke-width="1.5" fill="none"/>
        <circle cx="56" cy="24" r="3" fill="#B33A1F"/>
      </g>`;
    case "ban-hang-quoc-te":
      return `<g transform="translate(${x} ${y}) scale(${scale})">
        <circle cx="48" cy="36" r="34" stroke="#141414" stroke-opacity="0.22" stroke-width="1" fill="none"/>
        <ellipse cx="48" cy="36" rx="16" ry="34" stroke="#141414" stroke-opacity="0.22" stroke-width="1" fill="none"/>
        <line x1="14" y1="36" x2="82" y2="36" stroke="#B33A1F" stroke-width="1.5"/>
        <line x1="22" y1="20" x2="74" y2="20" stroke="#141414" stroke-opacity="0.16" stroke-width="1"/>
        <line x1="22" y1="52" x2="74" y2="52" stroke="#141414" stroke-opacity="0.16" stroke-width="1"/>
      </g>`;
    case "tu-dong-hoa":
      return `<g transform="translate(${x} ${y}) scale(${scale})">
        <rect x="10" y="10" width="24" height="24" stroke="#141414" stroke-opacity="0.26" stroke-width="1" fill="none"/>
        <rect x="52" y="44" width="24" height="24" stroke="#B33A1F" stroke-width="1.5" fill="none"/>
        <path d="M34 22 H64 V44" stroke="#141414" stroke-opacity="0.32" stroke-width="1" fill="none"/>
        <circle cx="64" cy="22" r="2.5" fill="#B33A1F"/>
      </g>`;
    case "wordpress-hosting":
      return `<g transform="translate(${x} ${y}) scale(${scale})">
        <rect x="12" y="12" width="66" height="14" stroke="#141414" stroke-opacity="0.24" stroke-width="1" fill="none"/>
        <rect x="12" y="32" width="66" height="14" stroke="#141414" stroke-opacity="0.24" stroke-width="1" fill="none"/>
        <rect x="12" y="52" width="66" height="14" stroke="#B33A1F" stroke-width="1.5" fill="none"/>
        <circle cx="22" cy="59" r="2.2" fill="#B33A1F"/>
      </g>`;
    default:
      return `<g transform="translate(${x} ${y}) scale(${scale})">
        <circle cx="48" cy="34" r="34" stroke="#141414" stroke-opacity="0.18" stroke-width="1" fill="none"/>
        <circle cx="48" cy="34" r="18" stroke="#B33A1F" stroke-width="1.5" fill="none"/>
      </g>`;
  }
}

function buildCoverSvg({ width, height, kicker, title, clusterSlug, compact = false }) {
  const padX = compact ? 44 : 80;
  const padY = compact ? 38 : 64;
  const titleFontSize = compact ? 34 : 58;
  const titleLineHeight = compact ? 44 : 72;
  const maxChars = compact ? 28 : 30;
  const lines = wrapText(title, maxChars, 3);

  const kickerUpper = String(kicker || "HỎI ĐÚNG CHỖ").toUpperCase();
  const titleStartY = compact
    ? (lines.length === 1 ? 190 : lines.length === 2 ? 164 : 142)
    : (lines.length === 1 ? 330 : lines.length === 2 ? 290 : 254);

  const footerRuleY = height - (compact ? 74 : 112);
  const footerBaselineY = height - (compact ? 34 : 54);
  const logoH = compact ? 18 : 26;
  const [, , vbW, vbH] = logoViewBox.split(" ").map(Number);
  const logoW = Number(((vbW / vbH) * logoH).toFixed(2));
  const logoY = footerBaselineY - logoH + (compact ? 2 : 3);

  const geoScale = compact ? 0.68 : 1.15;
  const geoX = width - padX - (compact ? 64 : 110);
  const geoY = padY - 10;

  return `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}">
  <rect width="${width}" height="${height}" fill="#FBFAF7"/>
  <rect x="0.5" y="0.5" width="${width - 1}" height="${height - 1}" fill="none" stroke="#E6E3DC" stroke-width="1"/>

  <!-- Top accent rule + category kicker -->
  <rect x="${padX}" y="${padY + (compact ? 4 : 6)}" width="${compact ? 20 : 28}" height="2" fill="#B33A1F"/>
  <text x="${padX + (compact ? 30 : 42)}" y="${padY + (compact ? 10 : 14)}" font-family="Inter" font-size="${compact ? 13 : 16}" font-weight="600" letter-spacing="1.6" fill="#B33A1F">${escXml(kickerUpper)}</text>

  <!-- Subtle cluster hairline geometry -->
  ${clusterGeometry(clusterSlug, geoX, geoY, geoScale)}

  <!-- Main Newsreader editorial title -->
  ${lines
    .map(
      (line, idx) =>
        `<text x="${padX}" y="${titleStartY + idx * titleLineHeight}" font-family="Newsreader 24pt" font-size="${titleFontSize}" font-weight="500" letter-spacing="-0.6" fill="#141414">${escXml(line)}</text>`
    )
    .join("\n  ")}

  <!-- Bottom hairline + outlined wordmark + domain -->
  <line x1="${padX}" y1="${footerRuleY}" x2="${width - padX}" y2="${footerRuleY}" stroke="#E6E3DC" stroke-width="1"/>
  <svg x="${padX}" y="${logoY}" width="${logoW}" height="${logoH}" viewBox="${logoViewBox}">
    ${logoPaths.map((p) => `<path d="${p.d}" fill="${p.fill}"/>`).join("")}
  </svg>
  <text x="${width - padX}" y="${footerBaselineY}" text-anchor="end" font-family="JetBrains Mono" font-size="${compact ? 13 : 16}" font-weight="400" fill="#5C5C5C">hoidungcho.com</text>
</svg>`;
}

function renderSvgToPng(svg) {
  const resvg = new Resvg(svg, {
    font: {
      fontFiles: FONT_FILES,
      loadSystemFonts: false,
      defaultFontFamily: "Inter",
    },
  });
  return resvg.render().asPng();
}

async function generateCoverSet(item) {
  const { slug, title, cluster_name, cluster_slug } = item;

  // 1. 1200x630 OG & Discover (>=1200px wide)
  const ogSvg = buildCoverSvg({
    width: 1200,
    height: 630,
    kicker: cluster_name,
    title,
    clusterSlug: cluster_slug,
    compact: false,
  });
  const ogPng = renderSvgToPng(ogSvg);
  await sharp(ogPng).png({ compressionLevel: 9 }).toFile(path.join(OUT_DIR, `${slug}-og.png`));
  await sharp(ogPng).webp({ quality: 88 }).toFile(path.join(OUT_DIR, `${slug}.webp`));

  // 2. 640x360 compact 16:9 thumbnail for homepage curated items
  const smSvg = buildCoverSvg({
    width: 640,
    height: 360,
    kicker: cluster_name,
    title,
    clusterSlug: cluster_slug,
    compact: true,
  });
  const smPng = renderSvgToPng(smSvg);
  await sharp(smPng).webp({ quality: 86 }).toFile(path.join(OUT_DIR, `${slug}-sm.webp`));
}

function loadPublishedArticlesFromDB() {
  try {
    const out = execFileSync(
      "docker",
      [
        "exec",
        "query-forge-db",
        "psql",
        "-U",
        "queryforge",
        "-d",
        "queryforge",
        "-t",
        "-A",
        "-c",
        `SELECT COALESCE(json_agg(row_to_json(t)), '[]'::json) FROM (
           SELECT a.slug, a.title, c.slug AS cluster_slug, c.name AS cluster_name
           FROM articles a
           JOIN clusters c ON c.id = a.cluster_id
           WHERE a.status = 'published'
           ORDER BY a.published_at DESC NULLS LAST
         ) t;`,
      ],
      { encoding: "utf8" }
    ).trim();
    return JSON.parse(out || "[]");
  } catch (err) {
    console.warn("Could not query DB for published articles, generating default cover only:", err.message);
    return [];
  }
}

const articles = loadPublishedArticlesFromDB();
const items = [
  {
    slug: "default",
    title: "Câu trả lời tiếng Việt cho câu hỏi thật — đối chiếu nguồn chính thức",
    cluster_slug: "email-workspace",
    cluster_name: "Hỏi Đúng Chỗ",
  },
  ...articles,
];

for (const item of items) {
  await generateCoverSet(item);
  console.log(`Generated covers for ${item.slug} (${item.cluster_slug})`);
}

console.log(`Total cover sets generated: ${items.length}`);
