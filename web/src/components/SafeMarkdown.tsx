import React from "react";
import CodeBlock from "./CodeBlock";

export interface TocHeading {
  id: string;
  stepNumber: string;
  text: string;
}

function stripLeadingStepPrefix(raw: string): string {
  return raw
    .replace(/^(?:bước\s+)?0?\d+[\.\:\-\)]\s*/i, "")
    .trim();
}

export function extractHeadings(markdown: string): TocHeading[] {
  const headings: TocHeading[] = [];
  let idx = 0;
  for (const line of markdown.split("\n")) {
    const m = line.match(/^##\s+(.+)$/);
    if (m) {
      idx++;
      headings.push({
        id: `sec-${idx}`,
        stepNumber: String(idx).padStart(2, "0"),
        text: stripLeadingStepPrefix(m[1].trim()),
      });
    }
  }
  return headings;
}

function isSafeImageSrc(src: string): boolean {
  const trimmed = src.trim();
  if (
    trimmed.startsWith("/uploads/") ||
    trimmed.startsWith("/media/") ||
    trimmed.startsWith("/covers/")
  ) {
    return true;
  }
  if (trimmed.startsWith("https://")) {
    return true;
  }
  return false;
}

function parseImageSrcAndDims(rawSrc: string): {
  src: string;
  width: number;
  height: number;
} {
  const trimmed = rawSrc.trim();
  const dimMatch = trimmed.match(/#(\d{2,5})x(\d{2,5})$/);
  if (dimMatch) {
    return {
      src: trimmed.slice(0, dimMatch.index),
      width: Number.parseInt(dimMatch[1], 10),
      height: Number.parseInt(dimMatch[2], 10),
    };
  }
  const isFlow = trimmed.includes("-flow.");
  return {
    src: trimmed,
    width: 1280,
    height: isFlow ? 280 : trimmed.includes("-annotated.") ? 540 : 720,
  };
}

function renderInline(text: string): React.ReactNode[] {
  const parts = text.split(/(`[^`]+`|\*\*[^*]+\*\*|\[[^\]]+\]\(https?:\/\/[^)\s]+\))/g);
  return parts.map((part, i) => {
    if (part.startsWith("`") && part.endsWith("`") && part.length > 2) {
      return (
        <code
          key={i}
          className="font-code text-[15px] bg-editorial-code-bg px-1.5 py-0.5 text-editorial-ink"
        >
          {part.slice(1, -1)}
        </code>
      );
    }
    if (part.startsWith("**") && part.endsWith("**") && part.length > 4) {
      return (
        <strong key={i} className="font-semibold text-editorial-ink">
          {part.slice(2, -2)}
        </strong>
      );
    }
    const linkMatch = part.match(/^\[([^\]]+)\]\((https?:\/\/[^)\s]+)\)$/);
    if (linkMatch) {
      return (
        <a
          key={i}
          href={linkMatch[2]}
          target="_blank"
          rel="noopener noreferrer"
          className="text-editorial-ink underline decoration-editorial-hairline underline-offset-4 hover:text-editorial-accent hover:decoration-editorial-accent transition-colors"
        >
          {linkMatch[1]}
        </a>
      );
    }
    return <React.Fragment key={i}>{part}</React.Fragment>;
  });
}

// XSS-safe editorial Markdown-to-JSX renderer: never injects raw HTML strings.
export default function SafeMarkdown({ markdown }: { markdown: string }) {
  const lines = markdown.split("\n");
  const blocks: React.ReactNode[] = [];
  let i = 0;
  let h2Index = 0;

  while (i < lines.length) {
    const line = lines[i];

    // Fenced code blocks
    if (line.trim().startsWith("```")) {
      const lang = line.trim().slice(3).trim();
      const codeLines: string[] = [];
      i++;
      while (i < lines.length && !lines[i].trim().startsWith("```")) {
        codeLines.push(lines[i]);
        i++;
      }
      i++;
      blocks.push(
        <CodeBlock key={`code-${i}`} code={codeLines.join("\n")} language={lang} />
      );
      continue;
    }

    // Standalone image syntax: ![alt](/uploads/2026/12/x.webp#1280x720 "Optional caption")
    const imgMatch = line
      .trim()
      .match(/^!\[([^\]]*)\]\(([^)\s]+)(?:\s+"([^"]+)")?\)$/);
    if (imgMatch && isSafeImageSrc(imgMatch[2])) {
      const alt = imgMatch[1].trim() || "Hình minh họa kỹ thuật";
      const { src, width: imgWidth, height: imgHeight } = parseImageSrcAndDims(
        imgMatch[2]
      );
      const caption = imgMatch[3]?.trim() || "";
      blocks.push(
        <figure key={`img-${i}`} className="my-4 flex flex-col gap-2">
          <img
            src={src}
            alt={alt}
            width={imgWidth}
            height={imgHeight}
            loading="lazy"
            decoding="async"
            className="w-full h-auto block border border-editorial-hairline bg-editorial-paper"
          />
          {caption && (
            <figcaption className="font-sans text-[13px] leading-5 text-editorial-secondary">
              {caption}
            </figcaption>
          )}
        </figure>
      );
      i++;
      continue;
    }

    // Numbered editorial step headings (##) with large Newsreader numerals, separated by hairlines
    if (line.startsWith("## ")) {
      h2Index++;
      const stepNum = String(h2Index).padStart(2, "0");
      const headingText = stripLeadingStepPrefix(line.slice(3).trim());
      blocks.push(
        <div
          key={`h2-${i}`}
          id={`sec-${h2Index}`}
          className="scroll-mt-24 pt-8 mt-4 border-t border-editorial-hairline flex items-baseline gap-4"
        >
          <span
            aria-hidden="true"
            className="font-serif text-[32px] leading-[34px] font-medium tracking-[-0.02em] text-editorial-accent tabular-nums shrink-0"
          >
            {stepNum}
          </span>
          <h2 className="font-serif text-[26px] leading-[32px] font-medium tracking-[-0.01em] text-editorial-ink">
            {headingText}
          </h2>
        </div>
      );
      i++;
      continue;
    }

    // Subheadings (###)
    if (line.startsWith("### ")) {
      blocks.push(
        <h3
          key={`h3-${i}`}
          className="font-serif text-[21px] leading-[28px] font-medium tracking-[-0.005em] text-editorial-ink mt-4"
        >
          {line.slice(4).trim()}
        </h3>
      );
      i++;
      continue;
    }

    // Blockquotes: editorial left rule only, never boxed
    if (line.startsWith("> ")) {
      blocks.push(
        <blockquote
          key={`bq-${i}`}
          className="border-l-2 border-editorial-ink pl-5 py-1 my-2 text-[16px] leading-[1.65] text-editorial-secondary"
        >
          {renderInline(line.slice(2).trim())}
        </blockquote>
      );
      i++;
      continue;
    }

    // Unordered lists (including loose lists with blank lines between items)
    if (line.match(/^[-*]\s+/)) {
      const items: string[] = [];
      while (i < lines.length) {
        if (lines[i].match(/^[-*]\s+/)) {
          items.push(lines[i].replace(/^[-*]\s+/, "").trim());
          i++;
          continue;
        }
        if (
          lines[i].trim() === "" &&
          i + 1 < lines.length &&
          lines[i + 1].match(/^[-*]\s+/)
        ) {
          i++;
          continue;
        }
        break;
      }
      blocks.push(
        <ul
          key={`ul-${i}`}
          className="list-disc pl-6 flex flex-col gap-2 text-[18px] leading-[1.7] text-editorial-ink"
        >
          {items.map((item, idx) => (
            <li key={idx}>{renderInline(item)}</li>
          ))}
        </ul>
      );
      continue;
    }

    // Ordered lists (preserving exact numbering across blank lines & intervening code blocks)
    if (line.match(/^\d+\.\s+/)) {
      const items: Array<{ num: number; text: string }> = [];
      while (i < lines.length) {
        const m = lines[i].match(/^(\d+)\.\s+(.*)$/);
        if (m) {
          items.push({
            num: Number.parseInt(m[1], 10),
            text: m[2].trim(),
          });
          i++;
          continue;
        }
        if (
          lines[i].trim() === "" &&
          i + 1 < lines.length &&
          lines[i + 1].match(/^\d+\.\s+/)
        ) {
          i++;
          continue;
        }
        break;
      }
      const startNum = items[0]?.num || 1;
      blocks.push(
        <ol
          key={`ol-${i}`}
          start={startNum}
          className="list-decimal pl-6 flex flex-col gap-2 text-[18px] leading-[1.7] text-editorial-ink"
        >
          {items.map((item, idx) => (
            <li key={idx} value={item.num}>
              {renderInline(item.text)}
            </li>
          ))}
        </ol>
      );
      continue;
    }

    if (line.trim() === "") {
      i++;
      continue;
    }

    blocks.push(
      <p key={`p-${i}`} className="text-[18px] leading-[1.7] text-editorial-ink">
        {renderInline(line.trim())}
      </p>
    );
    i++;
  }

  return <div className="flex flex-col gap-5">{blocks}</div>;
}
