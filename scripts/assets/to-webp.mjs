import fs from "node:fs";
import sharp from "sharp";

// Reads an image file path from argv[2], writes EXIF-stripped WebP (max width 1600px) to argv[3],
// and prints JSON metadata {"width":..., "height":..., "size":...} to stdout.
const inputPath = process.argv[2];
const outputPath = process.argv[3];

if (!inputPath || !outputPath) {
  console.error("usage: node to-webp.mjs <input> <output>");
  process.exit(1);
}

try {
  const info = await sharp(inputPath, { failOn: "truncated" })
    .rotate() // Apply EXIF orientation before stripping EXIF metadata
    .resize({ width: 1600, withoutEnlargement: true })
    .webp({ quality: 84, effort: 4 })
    .toFile(outputPath);

  const stat = fs.statSync(outputPath);
  process.stdout.write(
    JSON.stringify({
      width: info.width,
      height: info.height,
      size: stat.size,
      mime_type: "image/webp",
    })
  );
} catch (err) {
  console.error(err instanceof Error ? err.message : String(err));
  process.exit(1);
}
