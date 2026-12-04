import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { Blob, Face, Font, Buffer, shape } from "harfbuzzjs";
import { Resvg } from "@resvg/resvg-js";
import sharp from "sharp";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(__dirname, "../..");
const FONTS_DIR = path.join(__dirname, "fonts");
const OUT_DIR = path.join(ROOT, "web/public/brand");
const PUBLIC_DIR = path.join(ROOT, "web/public");

fs.mkdirSync(OUT_DIR, { recursive: true });

const COLORS = {
  paper: "#FBFAF7",
  ink: "#141414",
  accent: "#B33A1F",
};

function loadHbFont(ttfPath) {
  const bytes = new Uint8Array(fs.readFileSync(ttfPath));
  const blob = new Blob(bytes);
  const face = new Face(blob, 0);
  const font = new Font(face);
  const upem = face.upem;
  const hExt = font.hExtents();
  return { blob, face, font, upem, ascender: hExt.ascender, descender: hExt.descender };
}

/**
 * Shape text with HarfBuzz (preserving OpenType GPOS kerning & Vietnamese mark positioning)
 * and convert every glyph into SVG path data (with Y flipped from font-up to SVG-down).
 */
function shapeToOutlinedPaths(hbFont, text, opts = {}) {
  const { fontSize = 100, trackingEm = 0, extraSpaceBeforeLastPx = 0 } = opts;
  const { font, upem } = hbFont;
  const scale = fontSize / upem;
  const trackingPx = trackingEm * fontSize;

  const buf = new Buffer();
  buf.addText(text);
  buf.setLanguage("vi");
  buf.guessSegmentProperties();
  shape(font, buf);

  const items = buf.getGlyphInfosAndPositions();
  let penX = 0;
  let penY = 0;

  let minX = Infinity;
  let minY = Infinity;
  let maxX = -Infinity;
  let maxY = -Infinity;

  const glyphs = [];

  for (let i = 0; i < items.length; i++) {
    const item = items[i];
    const isLast = i === items.length - 1;
    if (isLast && extraSpaceBeforeLastPx !== 0) {
      penX += extraSpaceBeforeLastPx;
    }

    const gx = penX + item.xOffset * scale;
    const gy = penY - item.yOffset * scale;

    const cmds = font.glyphToJson(item.codepoint);
    const dParts = [];
    for (const cmd of cmds) {
      const v = cmd.values;
      switch (cmd.type) {
        case "M": {
          const x = gx + v[0] * scale;
          const y = gy - v[1] * scale;
          minX = Math.min(minX, x);
          maxX = Math.max(maxX, x);
          minY = Math.min(minY, y);
          maxY = Math.max(maxY, y);
          dParts.push(`M${fmt(x)} ${fmt(y)}`);
          break;
        }
        case "L": {
          const x = gx + v[0] * scale;
          const y = gy - v[1] * scale;
          minX = Math.min(minX, x);
          maxX = Math.max(maxX, x);
          minY = Math.min(minY, y);
          maxY = Math.max(maxY, y);
          dParts.push(`L${fmt(x)} ${fmt(y)}`);
          break;
        }
        case "Q": {
          const cx = gx + v[0] * scale;
          const cy = gy - v[1] * scale;
          const x = gx + v[2] * scale;
          const y = gy - v[3] * scale;
          minX = Math.min(minX, cx, x);
          maxX = Math.max(maxX, cx, x);
          minY = Math.min(minY, cy, y);
          maxY = Math.max(maxY, cy, y);
          dParts.push(`Q${fmt(cx)} ${fmt(cy)} ${fmt(x)} ${fmt(y)}`);
          break;
        }
        case "C": {
          const c1x = gx + v[0] * scale;
          const c1y = gy - v[1] * scale;
          const c2x = gx + v[2] * scale;
          const c2y = gy - v[3] * scale;
          const x = gx + v[4] * scale;
          const y = gy - v[5] * scale;
          minX = Math.min(minX, c1x, c2x, x);
          maxX = Math.max(maxX, c1x, c2x, x);
          minY = Math.min(minY, c1y, c2y, y);
          maxY = Math.max(maxY, c1y, c2y, y);
          dParts.push(`C${fmt(c1x)} ${fmt(c1y)} ${fmt(c2x)} ${fmt(c2y)} ${fmt(x)} ${fmt(y)}`);
          break;
        }
        case "Z": {
          dParts.push("Z");
          break;
        }
      }
    }

    // Use exact glyph extents from HarfBuzz for accurate bounding box
    const ext = font.glyphExtents(item.codepoint);
    if (ext && ext.width !== 0 && ext.height !== 0) {
      const bx1 = gx + ext.xBearing * scale;
      const bx2 = bx1 + ext.width * scale;
      const by1 = gy - ext.yBearing * scale;
      const by2 = by1 - ext.height * scale; // ext.height is negative in font-up coords
      minX = Math.min(minX, bx1, bx2);
      maxX = Math.max(maxX, bx1, bx2);
      minY = Math.min(minY, by1, by2);
      maxY = Math.max(maxY, by1, by2);
    }

    glyphs.push({
      name: font.glyphName(item.codepoint),
      cluster: item.cluster,
      d: dParts.join(""),
    });

    penX += item.xAdvance * scale + (isLast ? 0 : trackingPx);
    penY -= item.yAdvance * scale;
  }

  return {
    glyphs,
    bbox: { minX, minY, maxX, maxY, width: maxX - minX, height: maxY - minY },
    advanceWidth: penX,
  };
}

function fmt(n) {
  return Number(n.toFixed(2)).toString();
}

function buildWordmarkSvg(shaped, textColor, dotColor) {
  const padX = 2;
  const padY = 4;
  const vbX = shaped.bbox.minX - padX;
  const vbY = shaped.bbox.minY - padY;
  const vbW = shaped.bbox.width + padX * 2;
  const vbH = shaped.bbox.height + padY * 2;

  const textPaths = shaped.glyphs
    .slice(0, -1)
    .map((g) => g.d)
    .filter(Boolean)
    .join(" ");
  const dotPath = shaped.glyphs[shaped.glyphs.length - 1].d;

  const targetH = 24;
  const targetW = Number(((vbW / vbH) * targetH).toFixed(2));

  return [
    `<svg xmlns="http://www.w3.org/2000/svg" width="${targetW}" height="${targetH}" viewBox="${fmt(vbX)} ${fmt(vbY)} ${fmt(vbW)} ${fmt(vbH)}" fill="none" role="img" aria-label="Hỏi Đúng Chỗ">`,
    `  <path d="${textPaths}" fill="${textColor}"/>`,
    `  <path d="${dotPath}" fill="${dotColor}"/>`,
    `</svg>`,
    "",
  ].join("\n");
}

function buildFaviconSvg(hbFont, opts = {}) {
  const {
    viewBoxSize = 64,
    fillRatio = 0.66,
    extraSpaceBeforeDotPx = 0, // in viewBox units
    bg = COLORS.paper,
    textColor = COLORS.ink,
    dotColor = COLORS.accent,
  } = opts;

  // Measure at fontSize=100 first, then scale cleanly into viewBoxSize
  const probe = shapeToOutlinedPaths(hbFont, "h.", {
    fontSize: 100,
    trackingEm: -0.01,
    extraSpaceBeforeLastPx: 0,
  });

  const targetMaxDim = viewBoxSize * fillRatio;
  const scaleFactor = Math.min(
    targetMaxDim / probe.bbox.height,
    (viewBoxSize * 0.78) / probe.bbox.width
  );
  const fontSize = 100 * scaleFactor;

  const shaped = shapeToOutlinedPaths(hbFont, "h.", {
    fontSize,
    trackingEm: -0.01,
    extraSpaceBeforeLastPx: extraSpaceBeforeDotPx,
  });

  const tx = (viewBoxSize - shaped.bbox.width) / 2 - shaped.bbox.minX;
  const ty = (viewBoxSize - shaped.bbox.height) / 2 - shaped.bbox.minY;

  const hPath = shaped.glyphs[0].d;
  const dotPath = shaped.glyphs[1].d;

  return [
    `<svg xmlns="http://www.w3.org/2000/svg" width="${viewBoxSize}" height="${viewBoxSize}" viewBox="0 0 ${viewBoxSize} ${viewBoxSize}" fill="none" role="img" aria-label="Hỏi Đúng Chỗ">`,
    `  <rect width="${viewBoxSize}" height="${viewBoxSize}" fill="${bg}"/>`,
    `  <g transform="translate(${fmt(tx)} ${fmt(ty)})">`,
    `    <path d="${hPath}" fill="${textColor}"/>`,
    `    <path d="${dotPath}" fill="${dotColor}"/>`,
    `  </g>`,
    `</svg>`,
    "",
  ].join("\n");
}

function renderSvgToPng(svgString, targetWidth, targetHeight) {
  const resvg = new Resvg(svgString, {
    fitTo: targetWidth
      ? { mode: "width", value: targetWidth }
      : { mode: "height", value: targetHeight },
    font: { loadSystemFonts: false },
  });
  return resvg.render().asPng();
}

/**
 * Build a valid multi-frame ICO binary containing PNG-encoded 16x16 and 32x32 images.
 */
function buildIcoFromPngs(entries) {
  const count = entries.length;
  const headerSize = 6;
  const dirEntrySize = 16;
  const header = globalThis.Buffer.alloc(headerSize + dirEntrySize * count);

  header.writeUInt16LE(0, 0); // reserved
  header.writeUInt16LE(1, 2); // type: 1 = ICO
  header.writeUInt16LE(count, 4);

  let offset = header.length;
  for (let i = 0; i < count; i++) {
    const { size, png } = entries[i];
    const base = headerSize + i * dirEntrySize;
    header.writeUInt8(size >= 256 ? 0 : size, base + 0);
    header.writeUInt8(size >= 256 ? 0 : size, base + 1);
    header.writeUInt8(0, base + 2); // color palette
    header.writeUInt8(0, base + 3); // reserved
    header.writeUInt16LE(1, base + 4); // planes
    header.writeUInt16LE(32, base + 6); // bpp
    header.writeUInt32LE(png.length, base + 8);
    header.writeUInt32LE(offset, base + 12);
    offset += png.length;
  }

  return globalThis.Buffer.concat([header, ...entries.map((e) => e.png)]);
}

// 1. Load static Newsreader OFL fonts
const newsMedium = loadHbFont(path.join(FONTS_DIR, "Newsreader-Medium.ttf"));
const newsSemiBold = loadHbFont(path.join(FONTS_DIR, "Newsreader-SemiBold.ttf"));

// 2. Shape wordmark "Hỏi Đúng Chỗ." in Newsreader Medium, tracking -0.01em
const wordmarkShaped = shapeToOutlinedPaths(newsMedium, "Hỏi Đúng Chỗ.", {
  fontSize: 100,
  trackingEm: -0.01,
});

console.log(
  "Wordmark glyphs:",
  wordmarkShaped.glyphs.map((g) => g.name).join(", ")
);

const logoLightSvg = buildWordmarkSvg(wordmarkShaped, COLORS.ink, COLORS.accent);
const logoDarkSvg = buildWordmarkSvg(wordmarkShaped, COLORS.paper, COLORS.accent);

// Verify ZERO <text> tags in SVGs
if (logoLightSvg.includes("<text") || logoDarkSvg.includes("<text")) {
  throw new Error("SVG must not contain <text> elements!");
}

fs.writeFileSync(path.join(OUT_DIR, "logo.svg"), logoLightSvg, "utf8");
fs.writeFileSync(path.join(OUT_DIR, "logo-dark.svg"), logoDarkSvg, "utf8");

// Export logo.png (@1x height=48px -> ~276x48) & logo@2x.png (@2x height=96px -> ~552x96)
const logo1xPng = renderSvgToPng(logoLightSvg, null, 48);
const logo2xPng = renderSvgToPng(logoLightSvg, null, 96);
fs.writeFileSync(path.join(OUT_DIR, "logo.png"), logo1xPng);
fs.writeFileSync(path.join(OUT_DIR, "logo@2x.png"), logo2xPng);

// 3. Build outlined "h." favicons
// Standard favicon (Medium) for SVG, 32, 180, 192, 512
const faviconSvg = buildFaviconSvg(newsMedium, {
  viewBoxSize: 64,
  fillRatio: 0.64,
  extraSpaceBeforeDotPx: 0.4,
});
// 16px favicon: SemiBold with ~1px more space before the dot (at 16px scale -> 1.0px in 16x16 viewBox)
const favicon16Svg = buildFaviconSvg(newsSemiBold, {
  viewBoxSize: 16,
  fillRatio: 0.68,
  extraSpaceBeforeDotPx: 1.0,
});

if (faviconSvg.includes("<text") || favicon16Svg.includes("<text")) {
  throw new Error("Favicon SVG must not contain <text> elements!");
}

fs.writeFileSync(path.join(OUT_DIR, "favicon.svg"), faviconSvg, "utf8");

const fav16Png = renderSvgToPng(favicon16Svg, 16, 16);
const fav32Png = renderSvgToPng(faviconSvg, 32, 32);
const apple180Png = renderSvgToPng(faviconSvg, 180, 180);
const icon192Png = renderSvgToPng(faviconSvg, 192, 192);
const icon512Png = renderSvgToPng(faviconSvg, 512, 512);

const icoBuf = buildIcoFromPngs([
  { size: 16, png: globalThis.Buffer.from(fav16Png) },
  { size: 32, png: globalThis.Buffer.from(fav32Png) },
]);

fs.writeFileSync(path.join(OUT_DIR, "favicon.ico"), icoBuf);
fs.writeFileSync(path.join(OUT_DIR, "favicon-16.png"), fav16Png);
fs.writeFileSync(path.join(OUT_DIR, "favicon-32.png"), fav32Png);
fs.writeFileSync(path.join(OUT_DIR, "apple-touch-icon.png"), apple180Png);
fs.writeFileSync(path.join(OUT_DIR, "icon-192.png"), icon192Png);
fs.writeFileSync(path.join(OUT_DIR, "icon-512.png"), icon512Png);

// Standard root-level fallback copies
fs.writeFileSync(path.join(PUBLIC_DIR, "favicon.ico"), icoBuf);
fs.writeFileSync(path.join(PUBLIC_DIR, "apple-touch-icon.png"), apple180Png);

// 4. Generate a crisp visual inspection sheet for verification (180/32/16px + wordmarks)
const logoPreviewLight = renderSvgToPng(logoLightSvg, null, 72);
const logoPreviewDark = renderSvgToPng(logoDarkSvg, null, 72);
const logo1xMeta = await sharp(logo1xPng).metadata();
const logo2xMeta = await sharp(logo2xPng).metadata();
const logoLightMeta = await sharp(logoPreviewLight).metadata();
const fav16Zoom = await sharp(fav16Png).resize(64, 64, { kernel: sharp.kernel.nearest }).png().toBuffer();
const fav32Zoom = await sharp(fav32Png).resize(64, 64, { kernel: sharp.kernel.nearest }).png().toBuffer();

const sheetSvg = `<svg xmlns="http://www.w3.org/2000/svg" width="960" height="580" viewBox="0 0 960 580">
  <rect width="960" height="580" fill="#FBFAF7"/>
  <rect x="0" y="190" width="960" height="140" fill="#141414"/>
  <line x1="40" y1="360" x2="920" y2="360" stroke="#E6E3DC" stroke-width="1"/>
  <rect x="40" y="380" width="180" height="180" fill="none" stroke="#E6E3DC" stroke-width="1"/>
  <rect x="260" y="528" width="32" height="32" fill="none" stroke="#E6E3DC" stroke-width="1"/>
  <rect x="340" y="544" width="16" height="16" fill="none" stroke="#E6E3DC" stroke-width="1"/>
  <rect x="430" y="496" width="64" height="64" fill="none" stroke="#E6E3DC" stroke-width="1"/>
  <rect x="530" y="496" width="64" height="64" fill="none" stroke="#E6E3DC" stroke-width="1"/>
</svg>`;

const previewBuf = await sharp(globalThis.Buffer.from(sheetSvg))
  .composite([
    { input: globalThis.Buffer.from(logoPreviewLight), left: 48, top: 64 },
    { input: globalThis.Buffer.from(logoPreviewDark), left: 48, top: 224 },
    { input: globalThis.Buffer.from(apple180Png), left: 40, top: 380 },
    { input: globalThis.Buffer.from(fav32Png), left: 260, top: 528 },
    { input: globalThis.Buffer.from(fav16Png), left: 340, top: 544 },
    { input: fav32Zoom, left: 430, top: 496 },
    { input: fav16Zoom, left: 530, top: 496 },
  ])
  .png()
  .toBuffer();

const scratchDir = "/home/orca/.gemini/antigravity-cli/brain/cbeb1954-e40e-40e5-b750-582cdb0fcd91/scratch";
fs.mkdirSync(scratchDir, { recursive: true });
fs.writeFileSync(path.join(scratchDir, "brand-preview.png"), previewBuf);

console.log("Generated brand assets in web/public/brand/:");
console.log(`  logo.png: ${logo1xMeta.width}x${logo1xMeta.height}, logo@2x.png: ${logo2xMeta.width}x${logo2xMeta.height}, previewLight: ${logoLightMeta.width}x${logoLightMeta.height}`);
console.log("  favicon.ico, favicon.svg, apple-touch-icon.png (180), icon-192.png, icon-512.png");
