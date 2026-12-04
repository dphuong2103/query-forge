"use client";

import React, { useEffect, useRef, useState } from "react";
import Link from "next/link";

export interface PublicEditorialReply {
  id: string;
  author_name: string;
  body: string;
  created_at: string;
}

export interface PublicArticleComment {
  id: string;
  article_id: string;
  comment_type: "question" | "error_report";
  author_name: string;
  body: string;
  updated_article: boolean;
  created_at: string;
  replies: PublicEditorialReply[];
}

function formatDateVN(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const dd = String(d.getDate()).padStart(2, "0");
  const mm = String(d.getMonth() + 1).padStart(2, "0");
  const yyyy = d.getFullYear();
  return `${dd}/${mm}/${yyyy}`;
}

/**
 * Safely render comment text while converting http(s) URLs to rel="ugc nofollow" links.
 */
function renderCommentBody(text: string): React.ReactNode[] {
  const parts = text.split(/(https?:\/\/[^\s<>"']+)/g);
  return parts.map((part, idx) => {
    if (/^https?:\/\//.test(part)) {
      return (
        <a
          key={idx}
          href={part}
          target="_blank"
          rel="ugc nofollow noopener noreferrer"
          className="text-editorial-ink underline decoration-editorial-hairline underline-offset-4 hover:text-editorial-accent break-all"
        >
          {part}
        </a>
      );
    }
    return <React.Fragment key={idx}>{part}</React.Fragment>;
  });
}

export default function DiscussionSection({
  articleId,
  initialComments,
}: {
  articleId: string;
  initialComments: PublicArticleComment[];
}) {
  const [commentType, setCommentType] = useState<"question" | "error_report">(
    "question"
  );
  const [body, setBody] = useState("");
  const [authorName, setAuthorName] = useState("");
  const [authorEmail, setAuthorEmail] = useState("");
  const [website, setWebsite] = useState(""); // Honeypot
  const [turnstileToken, setTurnstileToken] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [feedback, setFeedback] = useState<{
    kind: "success" | "error";
    text: string;
  } | null>(null);

  const turnstileSiteKey = process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY || "";
  const turnstileRef = useRef<HTMLDivElement | null>(null);

  // Listen to hash changes so clicking "Báo lỗi" in the top meta line selects error_report
  useEffect(() => {
    function syncHashMode() {
      if (window.location.hash === "#sec-comments-error") {
        setCommentType("error_report");
        const el = document.getElementById("sec-comments");
        if (el) el.scrollIntoView({ behavior: "smooth" });
      }
    }
    syncHashMode();
    window.addEventListener("hashchange", syncHashMode);
    return () => window.removeEventListener("hashchange", syncHashMode);
  }, []);

  // Optional Cloudflare Turnstile widget loader when NEXT_PUBLIC_TURNSTILE_SITE_KEY is configured
  useEffect(() => {
    if (!turnstileSiteKey || !turnstileRef.current) return;
    const container = turnstileRef.current;

    function renderWidget() {
      const w = window as unknown as {
        turnstile?: {
          render: (
            el: HTMLElement,
            opts: { sitekey: string; callback: (token: string) => void }
          ) => void;
        };
      };
      if (w.turnstile && container.childElementCount === 0) {
        w.turnstile.render(container, {
          sitekey: turnstileSiteKey,
          callback: (token: string) => setTurnstileToken(token),
        });
      }
    }

    const existing = document.querySelector(
      'script[src*="challenges.cloudflare.com/turnstile"]'
    );
    if (existing) {
      renderWidget();
      return;
    }

    const script = document.createElement("script");
    script.src =
      "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";
    script.async = true;
    script.defer = true;
    script.onload = renderWidget;
    document.head.appendChild(script);
  }, [turnstileSiteKey]);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setFeedback(null);
    setSubmitting(true);
    try {
      const res = await fetch(`/api/public/articles/${articleId}/comments`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          comment_type: commentType,
          author_name: authorName,
          author_email: authorEmail,
          body,
          website,
          turnstile_token: turnstileToken,
        }),
      });
      const data = (await res.json().catch(() => ({}))) as {
        error?: string;
        message?: string;
      };
      if (!res.ok) {
        setFeedback({
          kind: "error",
          text: data.error || "Không thể gửi bình luận. Vui lòng thử lại.",
        });
      } else {
        setFeedback({
          kind: "success",
          text:
            data.message ||
            "Chúng tôi đã nhận được bình luận của bạn. Bình luận sẽ hiển thị sau khi được duyệt.",
        });
        setBody("");
        setAuthorName("");
        setAuthorEmail("");
        setTurnstileToken("");
      }
    } catch {
      setFeedback({
        kind: "error",
        text: "Lỗi kết nối mạng. Vui lòng thử lại sau.",
      });
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <section
      id="sec-comments"
      aria-labelledby="discussion-heading"
      className="scroll-mt-24 pt-10 border-t border-editorial-hairline flex flex-col gap-6"
    >
      <div id="sec-comments-error" className="flex flex-col gap-2">
        <span className="kicker">Thảo luận</span>
        <h2
          id="discussion-heading"
          className="font-serif text-[26px] leading-[32px] font-medium tracking-[-0.01em] text-editorial-ink"
        >
          Bạn vẫn gặp lỗi? Hỏi tiếp ở đây
        </h2>
        <p className="text-[14px] leading-5 text-editorial-secondary">
          Bình luận được duyệt trước khi hiển thị.
        </p>
      </div>

      {/* Reader Comment Form (no login required) */}
      <form
        onSubmit={handleSubmit}
        className="flex flex-col gap-4 pb-8 border-b border-editorial-hairline"
      >
        <fieldset className="flex flex-wrap items-center gap-2">
          <legend className="sr-only">Loại bình luận</legend>
          <button
            type="button"
            onClick={() => setCommentType("question")}
            aria-pressed={commentType === "question"}
            className={`px-3.5 py-2 border text-[13px] font-medium transition-colors ${
              commentType === "question"
                ? "border-editorial-ink bg-editorial-ink text-editorial-paper"
                : "border-editorial-hairline bg-editorial-paper text-editorial-secondary hover:text-editorial-ink hover:border-editorial-ink"
            }`}
          >
            Hỏi thêm
          </button>
          <button
            type="button"
            onClick={() => setCommentType("error_report")}
            aria-pressed={commentType === "error_report"}
            className={`px-3.5 py-2 border text-[13px] font-medium transition-colors ${
              commentType === "error_report"
                ? "border-editorial-ink bg-editorial-ink text-editorial-paper"
                : "border-editorial-hairline bg-editorial-paper text-editorial-secondary hover:text-editorial-ink hover:border-editorial-ink"
            }`}
          >
            Báo nội dung sai hoặc đã cũ
          </button>
        </fieldset>

        {/* Honeypot anti-spam field */}
        <div className="hidden" aria-hidden="true">
          <label htmlFor="comment-website">Website</label>
          <input
            id="comment-website"
            name="website"
            type="text"
            tabIndex={-1}
            autoComplete="off"
            value={website}
            onChange={(e) => setWebsite(e.target.value)}
          />
        </div>

        <div className="flex flex-col gap-1.5">
          <label
            htmlFor="comment-body"
            className="text-[13px] font-medium text-editorial-ink"
          >
            {commentType === "question"
              ? "Câu hỏi hoặc tình huống bạn đang gặp *"
              : "Phần hướng dẫn nào chưa đúng hoặc đã thay đổi? *"}
          </label>
          <textarea
            id="comment-body"
            required
            minLength={8}
            maxLength={2000}
            rows={4}
            value={body}
            onChange={(e) => setBody(e.target.value)}
            placeholder={
              commentType === "question"
                ? "Bạn làm đến bước nào và thấy thông báo lỗi gì?"
                : "Ví dụ: Tên mục ở bước 3 trên Google Admin Console đã thay đổi..."
            }
            className="w-full bg-editorial-paper border border-editorial-hairline px-3.5 py-2.5 text-[15px] leading-6 text-editorial-ink placeholder:text-editorial-secondary focus:border-editorial-ink focus:outline-none"
          />
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="comment-name"
              className="text-[13px] font-medium text-editorial-ink"
            >
              Tên của bạn *
            </label>
            <input
              id="comment-name"
              type="text"
              required
              minLength={2}
              maxLength={80}
              value={authorName}
              onChange={(e) => setAuthorName(e.target.value)}
              placeholder="Ví dụ: Anh Tuấn"
              className="w-full bg-editorial-paper border border-editorial-hairline px-3 py-2 text-[14px] text-editorial-ink placeholder:text-editorial-secondary focus:border-editorial-ink focus:outline-none"
            />
          </div>

          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="comment-email"
              className="text-[13px] font-medium text-editorial-ink"
            >
              Email (không bắt buộc)
            </label>
            <input
              id="comment-email"
              type="email"
              maxLength={160}
              value={authorEmail}
              onChange={(e) => setAuthorEmail(e.target.value)}
              placeholder="email@tenmien.vn"
              className="w-full bg-editorial-paper border border-editorial-hairline px-3 py-2 text-[14px] text-editorial-ink placeholder:text-editorial-secondary focus:border-editorial-ink focus:outline-none"
            />
            <span className="text-[12px] text-editorial-secondary">
              Email chỉ dùng để báo khi có phản hồi và được giữ riêng tư.
            </span>
          </div>
        </div>

        {turnstileSiteKey && <div ref={turnstileRef} className="pt-1" />}

        <div className="flex flex-wrap items-center gap-4 pt-1">
          <button
            type="submit"
            disabled={submitting}
            className="bg-editorial-accent text-editorial-paper px-5 py-2.5 text-[14px] font-medium hover:opacity-90 disabled:opacity-50 transition-opacity"
          >
            {submitting ? "Đang gửi..." : "Gửi bình luận"}
          </button>
          <Link
            href="/chinh-sach-bien-tap"
            className="text-[13px] text-editorial-secondary underline decoration-editorial-hairline underline-offset-4 hover:text-editorial-ink"
          >
            Quy định duyệt bình luận
          </Link>
        </div>

        {feedback && (
          <p
            role="status"
            className={`text-[14px] leading-6 pt-1 ${
              feedback.kind === "success"
                ? "text-editorial-ink font-medium"
                : "text-editorial-accent"
            }`}
          >
            {feedback.text}
          </p>
        )}
      </form>

      {/* Approved Comments List */}
      {initialComments.length === 0 ? (
        <p className="text-[15px] leading-6 text-editorial-secondary">
          Chưa có bình luận nào. Nếu bạn làm theo hướng dẫn mà vẫn gặp lỗi, hãy để lại câu hỏi ở trên.
        </p>
      ) : (
        <div className="flex flex-col divide-y divide-editorial-hairline">
          {initialComments.map((c) => (
            <div key={c.id} className="py-6 first:pt-0 flex flex-col gap-4">
              <div className="flex flex-col gap-2">
                <div className="flex flex-wrap items-baseline justify-between gap-2">
                  <div className="flex flex-wrap items-baseline gap-2">
                    <span className="text-[15px] font-semibold text-editorial-ink">
                      {c.author_name}
                    </span>
                    {c.updated_article && (
                      <span className="text-[13px] text-editorial-accent">
                        · Đã cập nhật vào bài
                      </span>
                    )}
                  </div>
                  <time
                    dateTime={c.created_at}
                    className="text-[13px] text-editorial-secondary tabular-nums"
                  >
                    {formatDateVN(c.created_at)}
                  </time>
                </div>
                <p className="text-[16px] leading-[1.65] text-editorial-ink whitespace-pre-line">
                  {renderCommentBody(c.body)}
                </p>
              </div>

              {c.replies &&
                c.replies.map((reply) => (
                  <div
                    key={reply.id}
                    className="pl-4 sm:pl-6 border-l border-editorial-accent flex flex-col gap-1.5"
                  >
                    <div className="flex items-baseline justify-between gap-2">
                      <span className="kicker">Hỏi Đúng Chỗ trả lời</span>
                      <time
                        dateTime={reply.created_at}
                        className="text-[13px] text-editorial-secondary tabular-nums"
                      >
                        {formatDateVN(reply.created_at)}
                      </time>
                    </div>
                    <p className="text-[16px] leading-[1.65] text-editorial-secondary whitespace-pre-line">
                      {renderCommentBody(reply.body)}
                    </p>
                  </div>
                ))}
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
