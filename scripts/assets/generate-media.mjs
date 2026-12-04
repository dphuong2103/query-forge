import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { Resvg } from "@resvg/resvg-js";
import sharp from "sharp";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(__dirname, "../..");
const FONTS_DIR = path.join(__dirname, "fonts");
const OUT_DIR = path.join(ROOT, "web/public/media");

fs.mkdirSync(OUT_DIR, { recursive: true });

const FONT_FILES = [
  path.join(FONTS_DIR, "Newsreader-Medium.ttf"),
  path.join(FONTS_DIR, "Inter-Regular.ttf"),
  path.join(FONTS_DIR, "Inter-Medium.ttf"),
  path.join(FONTS_DIR, "Inter-SemiBold.ttf"),
  path.join(FONTS_DIR, "JetBrainsMono-Regular.ttf"),
  path.join(FONTS_DIR, "JetBrainsMono-Medium.ttf"),
];

function renderSvg(svg) {
  const resvg = new Resvg(svg, {
    font: {
      fontFiles: FONT_FILES,
      loadSystemFonts: false,
      defaultFontFamily: "Inter",
    },
  });
  return resvg.render().asPng();
}

// 1. Minimalist Hairline Flow Diagram: Email -> SPF -> DKIM -> DMARC -> Inbox (1280x280)
const flowSvg = `<svg xmlns="http://www.w3.org/2000/svg" width="1280" height="280" viewBox="0 0 1280 280">
  <rect width="1280" height="280" fill="#FBFAF7"/>
  <rect x="0.5" y="0.5" width="1279" height="279" fill="none" stroke="#E6E3DC" stroke-width="1"/>

  <text x="48" y="48" font-family="Inter" font-size="14" font-weight="600" letter-spacing="1.4" fill="#5C5C5C">SƠ ĐỒ XÁC THỰC EMAIL</text>
  <line x1="48" y1="64" x2="1232" y2="64" stroke="#E6E3DC" stroke-width="1"/>

  <!-- Box 1: Email gửi đi -->
  <rect x="48" y="106" width="196" height="96" fill="#FBFAF7" stroke="#141414" stroke-width="1.2"/>
  <text x="146" y="148" text-anchor="middle" font-family="Inter" font-size="18" font-weight="600" fill="#141414">Email gửi đi</text>
  <text x="146" y="176" text-anchor="middle" font-family="JetBrains Mono" font-size="14" fill="#5C5C5C">tenmien.vn</text>

  <!-- Arrow 1 -->
  <line x1="244" y1="154" x2="292" y2="154" stroke="#141414" stroke-width="1.2"/>
  <polyline points="284,147 293,154 284,161" fill="none" stroke="#141414" stroke-width="1.2"/>

  <!-- Box 2: SPF -->
  <rect x="296" y="106" width="184" height="96" fill="#FBFAF7" stroke="#141414" stroke-width="1.2"/>
  <text x="388" y="148" text-anchor="middle" font-family="Inter" font-size="18" font-weight="600" fill="#141414">SPF</text>
  <text x="388" y="176" text-anchor="middle" font-family="Inter" font-size="14" fill="#5C5C5C">Kiểm tra IP máy chủ</text>

  <!-- Arrow 2 -->
  <line x1="480" y1="154" x2="528" y2="154" stroke="#141414" stroke-width="1.2"/>
  <polyline points="520,147 529,154 520,161" fill="none" stroke="#141414" stroke-width="1.2"/>

  <!-- Box 3: DKIM -->
  <rect x="532" y="106" width="184" height="96" fill="#FBFAF7" stroke="#141414" stroke-width="1.2"/>
  <text x="624" y="148" text-anchor="middle" font-family="Inter" font-size="18" font-weight="600" fill="#141414">DKIM</text>
  <text x="624" y="176" text-anchor="middle" font-family="Inter" font-size="14" fill="#5C5C5C">Chữ ký RSA 2048-bit</text>

  <!-- Arrow 3 -->
  <line x1="716" y1="154" x2="764" y2="154" stroke="#B33A1F" stroke-width="1.5"/>
  <polyline points="756,147 765,154 756,161" fill="none" stroke="#B33A1F" stroke-width="1.5"/>

  <!-- Box 4: DMARC (brick-red highlight) -->
  <rect x="768" y="104" width="212" height="100" fill="#FBFAF7" stroke="#B33A1F" stroke-width="2"/>
  <text x="874" y="146" text-anchor="middle" font-family="Inter" font-size="18" font-weight="600" fill="#B33A1F">DMARC</text>
  <text x="874" y="174" text-anchor="middle" font-family="JetBrains Mono" font-size="13" fill="#B33A1F">p=none → quarantine</text>

  <!-- Arrow 4 -->
  <line x1="980" y1="154" x2="1028" y2="154" stroke="#141414" stroke-width="1.2"/>
  <polyline points="1020,147 1029,154 1020,161" fill="none" stroke="#141414" stroke-width="1.2"/>

  <!-- Box 5: Hộp thư đến -->
  <rect x="1032" y="106" width="200" height="96" fill="#FBFAF7" stroke="#141414" stroke-width="1.2"/>
  <text x="1132" y="148" text-anchor="middle" font-family="Inter" font-size="18" font-weight="600" fill="#141414">Hộp thư đến</text>
  <text x="1132" y="176" text-anchor="middle" font-family="JetBrains Mono" font-size="14" fill="#5C5C5C">SPF / DKIM / DMARC PASS</text>

  <text x="48" y="250" font-family="Inter" font-size="14" fill="#5C5C5C">Bước DMARC quy định cách máy chủ nhận xử lý thư khi SPF hoặc DKIM không đạt.</text>
</svg>`;

// 2. Annotated technical interface reference: Cloudflare DNS TXT SPF entry (1280x540)
const dnsAnnotatedSvg = `<svg xmlns="http://www.w3.org/2000/svg" width="1280" height="540" viewBox="0 0 1280 540">
  <rect width="1280" height="540" fill="#FBFAF7"/>
  <rect x="0.5" y="0.5" width="1279" height="539" fill="none" stroke="#E6E3DC" stroke-width="1"/>

  <!-- Top path bar -->
  <rect x="0" y="0" width="1280" height="56" fill="#F3F1EC"/>
  <line x1="0" y1="56" x2="1280" y2="56" stroke="#E6E3DC" stroke-width="1"/>
  <text x="40" y="34" font-family="JetBrains Mono" font-size="16" fill="#5C5C5C">DNS Management › tenmien.vn › Records › Add record</text>
  <text x="1240" y="34" text-anchor="end" font-family="JetBrains Mono" font-size="15" fill="#5C5C5C">TXT Record (SPF)</text>

  <!-- Field 1: Type -->
  <text x="48" y="114" font-family="Inter" font-size="16" font-weight="500" fill="#5C5C5C">Loại bản ghi (Type)</text>
  <rect x="48" y="130" width="240" height="62" fill="#FBFAF7" stroke="#B33A1F" stroke-width="2"/>
  <text x="72" y="168" font-family="JetBrains Mono" font-size="22" font-weight="500" fill="#141414">TXT</text>
  <circle cx="288" cy="130" r="18" fill="#B33A1F"/>
  <text x="288" y="137" text-anchor="middle" font-family="Inter" font-size="16" font-weight="600" fill="#FBFAF7">1</text>

  <!-- Field 2: Name -->
  <text x="336" y="114" font-family="Inter" font-size="16" font-weight="500" fill="#5C5C5C">Tên máy chủ (Name)</text>
  <rect x="336" y="130" width="240" height="62" fill="#FBFAF7" stroke="#B33A1F" stroke-width="2"/>
  <text x="360" y="168" font-family="JetBrains Mono" font-size="22" font-weight="500" fill="#141414">@</text>
  <circle cx="576" cy="130" r="18" fill="#B33A1F"/>
  <text x="576" y="137" text-anchor="middle" font-family="Inter" font-size="16" font-weight="600" fill="#FBFAF7">2</text>

  <!-- Field 3: TTL -->
  <text x="624" y="114" font-family="Inter" font-size="16" font-weight="500" fill="#5C5C5C">TTL</text>
  <rect x="624" y="130" width="220" height="62" fill="#FBFAF7" stroke="#E6E3DC" stroke-width="1"/>
  <text x="648" y="168" font-family="JetBrains Mono" font-size="20" fill="#5C5C5C">Auto / 3600</text>

  <!-- Field 4: Content -->
  <text x="48" y="252" font-family="Inter" font-size="16" font-weight="500" fill="#5C5C5C">Nội dung bản ghi (Content)</text>
  <rect x="48" y="268" width="1184" height="74" fill="#F3F1EC" stroke="#B33A1F" stroke-width="2"/>
  <text x="72" y="313" font-family="JetBrains Mono" font-size="24" font-weight="500" fill="#141414">v=spf1 include:_spf.google.com ~all</text>
  <circle cx="1232" cy="268" r="18" fill="#B33A1F"/>
  <text x="1232" y="275" text-anchor="middle" font-family="Inter" font-size="16" font-weight="600" fill="#FBFAF7">3</text>

  <!-- Annotations Legend -->
  <line x1="48" y1="392" x2="1232" y2="392" stroke="#E6E3DC" stroke-width="1"/>
  <text x="48" y="434" font-family="Inter" font-size="16" font-weight="600" fill="#B33A1F">(1)</text>
  <text x="84" y="434" font-family="Inter" font-size="16" fill="#141414">Chọn đúng loại TXT (không dùng bản ghi SPF cũ đã lỗi thời).</text>

  <text x="48" y="468" font-family="Inter" font-size="16" font-weight="600" fill="#B33A1F">(2)</text>
  <text x="84" y="468" font-family="Inter" font-size="16" fill="#141414">Điền @ cho tên miền gốc (root domain).</text>

  <text x="48" y="502" font-family="Inter" font-size="16" font-weight="600" fill="#B33A1F">(3)</text>
  <text x="84" y="502" font-family="Inter" font-size="16" fill="#141414">Chỉ giữ duy nhất một dòng v=spf1; nếu dùng thêm dịch vụ gửi thư, gộp include: vào cùng dòng này.</text>
</svg>`;

await sharp(renderSvg(flowSvg)).webp({ quality: 88 }).toFile(path.join(OUT_DIR, "spf-dkim-dmarc-flow.webp"));
await sharp(renderSvg(dnsAnnotatedSvg)).webp({ quality: 88 }).toFile(path.join(OUT_DIR, "cloudflare-dns-spf-annotated.webp"));

console.log("Generated static editorial diagrams/annotated media in web/public/media/");
