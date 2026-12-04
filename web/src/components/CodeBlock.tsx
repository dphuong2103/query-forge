"use client";

import { useState } from "react";

export default function CodeBlock({
  code,
  language,
}: {
  code: string;
  language?: string;
}) {
  const [copied, setCopied] = useState(false);

  async function handleCopy() {
    try {
      await navigator.clipboard.writeText(code);
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    } catch {
      setCopied(false);
    }
  }

  return (
    <div className="bg-editorial-code-bg border border-editorial-hairline overflow-hidden my-2">
      <div className="flex items-center justify-between px-4 py-2 border-b border-editorial-hairline text-[12px] leading-4">
        <span className="font-code text-editorial-secondary">
          {language || "code"}
        </span>
        <button
          type="button"
          onClick={handleCopy}
          className="font-sans text-[12px] font-medium text-editorial-ink hover:text-editorial-accent transition-colors"
        >
          {copied ? "Đã sao chép" : "Sao chép"}
        </button>
      </div>
      <pre className="p-4 overflow-x-auto font-code text-[14px] leading-[22px] text-editorial-ink">
        <code>{code}</code>
      </pre>
    </div>
  );
}
