"use client";

import { useCallback, useEffect, useRef, useState } from "react";

export interface MediaAssetItem {
  id: string;
  article_id: string | null;
  storage_backend: string;
  object_key: string;
  public_url: string;
  mime_type: string;
  byte_size: number;
  width: number;
  height: number;
  alt_text: string;
  caption: string;
  created_at: string;
}

export function buildMarkdownImageSnippet(asset: {
  public_url: string;
  width: number;
  height: number;
  alt_text?: string;
  caption?: string;
}): string {
  const alt = (asset.alt_text || "Ảnh minh họa hướng dẫn")
    .replace(/[\[\]\r\n]/g, " ")
    .trim();
  const url =
    asset.width > 0 && asset.height > 0
      ? `${asset.public_url}#${asset.width}x${asset.height}`
      : asset.public_url;
  const caption = (asset.caption || "").replace(/["\r\n]/g, "'").trim();
  return caption ? `![${alt}](${url} "${caption}")` : `![${alt}](${url})`;
}

export default function ArticleMediaPanel({
  articleId,
  onInsertMarkdown,
  pendingFile,
  onPendingFileHandled,
}: {
  articleId: string;
  onInsertMarkdown: (snippet: string) => void;
  pendingFile?: File | null;
  onPendingFileHandled?: () => void;
}) {
  const [assets, setAssets] = useState<MediaAssetItem[]>([]);
  const [backend, setBackend] = useState<string>("local");
  const [altText, setAltText] = useState("");
  const [caption, setCaption] = useState("");
  const [uploading, setUploading] = useState(false);
  const [statusMsg, setStatusMsg] = useState("");
  const [dragActive, setDragActive] = useState(false);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const loadAssets = useCallback(async () => {
    const res = await fetch(
      `/api/admin/media?article_id=${encodeURIComponent(articleId)}`,
      { cache: "no-store" }
    );
    if (res.ok) {
      const data = (await res.json()) as {
        backend?: string;
        assets?: MediaAssetItem[];
      };
      setBackend(data.backend || "local");
      setAssets(data.assets || []);
    }
  }, [articleId]);

  useEffect(() => {
    void loadAssets();
  }, [loadAssets]);

  const uploadFile = useCallback(
    async (file: File) => {
      setUploading(true);
      setStatusMsg("");
      try {
        const fd = new FormData();
        fd.append("file", file);
        fd.append("article_id", articleId);
        if (altText.trim()) fd.append("alt_text", altText.trim());
        if (caption.trim()) fd.append("caption", caption.trim());

        const res = await fetch("/api/admin/media", {
          method: "POST",
          body: fd,
        });
        const data = (await res.json().catch(() => ({}))) as {
          error?: string;
          asset?: MediaAssetItem;
          markdown?: string;
        };
        if (!res.ok || !data.asset) {
          setStatusMsg(data.error || "Không thể tải ảnh lên.");
          return;
        }
        const snippet =
          data.markdown || buildMarkdownImageSnippet(data.asset);
        onInsertMarkdown(snippet);
        setAltText("");
        setCaption("");
        setStatusMsg(
          `Đã tối ưu WebP (${data.asset.width}×${data.asset.height}, ${Math.max(
            1,
            Math.round(data.asset.byte_size / 1024)
          )} KB) và chèn tại vị trí con trỏ.`
        );
        await loadAssets();
      } catch {
        setStatusMsg("Lỗi kết nối khi tải ảnh lên.");
      } finally {
        setUploading(false);
        if (fileInputRef.current) fileInputRef.current.value = "";
      }
    },
    [altText, articleId, caption, loadAssets, onInsertMarkdown]
  );

  // Handle clipboard-pasted images forwarded from the Markdown textarea
  useEffect(() => {
    if (!pendingFile) return;
    void uploadFile(pendingFile).finally(() => {
      onPendingFileHandled?.();
    });
  }, [pendingFile, uploadFile, onPendingFileHandled]);

  async function deleteAsset(id: string) {
    setStatusMsg("");
    const res = await fetch(`/api/admin/media/${id}`, { method: "DELETE" });
    if (res.ok) {
      setStatusMsg("Đã xóa tệp ảnh khỏi bộ lưu trữ.");
      await loadAssets();
    }
  }

  return (
    <div
      onDragOver={(e) => {
        e.preventDefault();
        setDragActive(true);
      }}
      onDragLeave={() => setDragActive(false)}
      onDrop={(e) => {
        e.preventDefault();
        setDragActive(false);
        const file = e.dataTransfer.files?.[0];
        if (file && file.type.startsWith("image/")) {
          void uploadFile(file);
        }
      }}
      className={`border p-3 flex flex-col gap-2.5 text-xs ${
        dragActive
          ? "border-editorial-accent bg-primary-container"
          : "border-light-admin-border bg-light-admin-surface"
      }`}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <span className="font-semibold text-light-admin-on-surface">
            Chèn ảnh vào bất kỳ vị trí nào trong bài
          </span>
          <span className="font-code text-[11px] text-light-admin-on-surface-variant">
            storage: {backend === "s3" ? "S3 / Cloudflare R2" : "local (/uploads)"}
          </span>
        </div>
        <span className="text-[11px] text-light-admin-on-surface-variant">
          Tự chuyển WebP + xóa EXIF · Kéo thả hoặc dán Ctrl+V trực tiếp vào ô Markdown
        </span>
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-12 gap-2 items-center">
        <input
          type="text"
          value={altText}
          onChange={(e) => setAltText(e.target.value)}
          placeholder="Mô tả ảnh (alt tiếng Việt)..."
          className="sm:col-span-4 border border-light-admin-border bg-white px-2.5 py-1.5 text-xs"
        />
        <input
          type="text"
          value={caption}
          onChange={(e) => setCaption(e.target.value)}
          placeholder="Chú thích dưới ảnh (tùy chọn)..."
          className="sm:col-span-5 border border-light-admin-border bg-white px-2.5 py-1.5 text-xs"
        />
        <div className="sm:col-span-3 flex items-center justify-end">
          <input
            ref={fileInputRef}
            type="file"
            accept="image/png,image/jpeg,image/webp"
            className="hidden"
            onChange={(e) => {
              const file = e.target.files?.[0];
              if (file) void uploadFile(file);
            }}
          />
          <button
            type="button"
            disabled={uploading}
            onClick={() => fileInputRef.current?.click()}
            className="w-full px-3 py-1.5 bg-editorial-ink text-editorial-paper font-medium hover:opacity-90 disabled:opacity-50"
          >
            {uploading ? "Đang tải WebP..." : "+ Tải ảnh & Chèn"}
          </button>
        </div>
      </div>

      {statusMsg && (
        <p className="text-[11px] text-editorial-accent font-medium">
          {statusMsg}
        </p>
      )}

      {assets.length > 0 && (
        <div className="pt-2 border-t border-light-admin-border flex flex-col gap-1.5">
          <span className="text-[11px] font-medium text-light-admin-on-surface-variant">
            Ảnh đã đính kèm trong bài ({assets.length})
          </span>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
            {assets.map((asset) => (
              <div
                key={asset.id}
                className="border border-light-admin-border bg-white p-2 flex items-center gap-2.5"
              >
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src={asset.public_url}
                  alt={asset.alt_text || "Ảnh đính kèm"}
                  width={64}
                  height={40}
                  className="w-16 h-10 object-cover border border-light-admin-border shrink-0 bg-editorial-paper"
                />
                <div className="min-w-0 flex-1 flex flex-col gap-0.5">
                  <span className="truncate font-medium text-light-admin-on-surface">
                    {asset.alt_text || asset.object_key}
                  </span>
                  <span className="font-code text-[10px] text-light-admin-on-surface-variant">
                    {asset.width}×{asset.height} ·{" "}
                    {Math.max(1, Math.round(asset.byte_size / 1024))} KB
                  </span>
                  <div className="flex items-center gap-2 pt-0.5">
                    <button
                      type="button"
                      onClick={() =>
                        onInsertMarkdown(buildMarkdownImageSnippet(asset))
                      }
                      className="text-[11px] text-editorial-accent hover:underline font-medium"
                    >
                      Chèn tại con trỏ
                    </button>
                    <button
                      type="button"
                      onClick={() => deleteAsset(asset.id)}
                      className="text-[11px] text-light-admin-on-surface-variant hover:text-danger"
                    >
                      Xóa
                    </button>
                  </div>
                </div>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
