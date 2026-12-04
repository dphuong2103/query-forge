"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";

interface EditorialReplyItem {
  id: string;
  author_name: string;
  body: string;
  created_at: string;
}

interface AdminCommentItem {
  id: string;
  article_id: string;
  comment_type: "question" | "error_report";
  author_name: string;
  author_email: string;
  body: string;
  status: "pending" | "approved" | "rejected" | "spam";
  updated_article: boolean;
  linked_topic_id: string | null;
  linked_error_report_id: string | null;
  linked_topic_status: string;
  linked_error_report_status: string;
  article_title: string;
  article_slug: string;
  cluster_slug: string;
  cluster_name: string;
  created_at: string;
  replies: EditorialReplyItem[];
}

export default function CommentsModerationClient() {
  const [comments, setComments] = useState<AdminCommentItem[]>([]);
  const [statusFilter, setStatusFilter] = useState<string>("pending");
  const [typeFilter, setTypeFilter] = useState<string>("all");
  const [loading, setLoading] = useState(true);
  const [message, setMessage] = useState("");
  const [replyDrafts, setReplyDrafts] = useState<Record<string, string>>({});
  const [replyMarkUpdated, setReplyMarkUpdated] = useState<
    Record<string, boolean>
  >({});

  const loadComments = useCallback(async () => {
    setLoading(true);
    try {
      const qs = new URLSearchParams();
      if (statusFilter) qs.set("status", statusFilter);
      if (typeFilter) qs.set("type", typeFilter);
      const res = await fetch(`/api/admin/comments?${qs.toString()}`, {
        cache: "no-store",
      });
      if (res.ok) {
        const data = (await res.json()) as { comments?: AdminCommentItem[] };
        setComments(data.comments || []);
      }
    } finally {
      setLoading(false);
    }
  }, [statusFilter, typeFilter]);

  useEffect(() => {
    void loadComments();
  }, [loadComments]);

  async function moderate(
    id: string,
    patch: { status?: string; updated_article?: boolean }
  ) {
    setMessage("");
    const res = await fetch(`/api/admin/comments/${id}`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(patch),
    });
    if (res.ok) {
      setMessage("Đã cập nhật trạng thái bình luận.");
      await loadComments();
    } else {
      const data = (await res.json().catch(() => ({}))) as { error?: string };
      setMessage(data.error || "Không thể cập nhật bình luận.");
    }
  }

  async function sendReply(id: string) {
    const body = (replyDrafts[id] || "").trim();
    if (body.length < 4) {
      setMessage("Nội dung trả lời cần tối thiểu 4 ký tự.");
      return;
    }
    setMessage("");
    const res = await fetch(`/api/admin/comments/${id}/reply`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        body,
        mark_updated_article: Boolean(replyMarkUpdated[id]),
      }),
    });
    if (res.ok) {
      setReplyDrafts((prev) => ({ ...prev, [id]: "" }));
      setMessage("Đã đăng phản hồi 'Hỏi Đúng Chỗ trả lời' và duyệt bình luận.");
      await loadComments();
    } else {
      const data = (await res.json().catch(() => ({}))) as { error?: string };
      setMessage(data.error || "Không thể gửi phản hồi.");
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-wrap items-end justify-between gap-4 border-b border-light-admin-border pb-4">
        <div>
          <h1 className="font-serif text-2xl font-medium text-light-admin-on-surface">
            Duyệt bình luận &amp; Phản hồi độc giả
          </h1>
          <p className="text-sm text-light-admin-on-surface-variant mt-1">
            Bình luận mặc định ở trạng thái chờ duyệt. &ldquo;Hỏi thêm&rdquo; tự động tạo mục trong hàng đợi câu hỏi (source = comment); &ldquo;Báo nội dung sai&rdquo; đẩy vào hàng đợi kiểm chứng bài viết.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2 text-xs">
          {(["pending", "approved", "rejected", "spam", "all"] as const).map(
            (st) => (
              <button
                key={st}
                type="button"
                onClick={() => setStatusFilter(st)}
                className={`px-3 py-1.5 border font-medium ${
                  statusFilter === st
                    ? "border-editorial-ink bg-editorial-ink text-editorial-paper"
                    : "border-light-admin-border bg-white text-light-admin-on-surface-variant hover:text-light-admin-on-surface"
                }`}
              >
                {st === "pending"
                  ? "Chờ duyệt"
                  : st === "approved"
                  ? "Đã duyệt"
                  : st === "rejected"
                  ? "Từ chối"
                  : st === "spam"
                  ? "Spam"
                  : "Tất cả"}
              </button>
            )
          )}

          <select
            aria-label="Lọc theo loại bình luận"
            value={typeFilter}
            onChange={(e) => setTypeFilter(e.target.value)}
            className="px-2.5 py-1.5 border border-light-admin-border bg-white text-xs text-light-admin-on-surface"
          >
            <option value="all">Mọi loại</option>
            <option value="question">Hỏi thêm</option>
            <option value="error_report">Báo nội dung sai</option>
          </select>
        </div>
      </header>

      {message && (
        <div className="px-4 py-2.5 border border-light-admin-border bg-white text-sm text-light-admin-on-surface">
          {message}
        </div>
      )}

      {loading ? (
        <p className="text-sm text-light-admin-on-surface-variant">
          Đang tải danh sách bình luận...
        </p>
      ) : comments.length === 0 ? (
        <div className="border border-light-admin-border bg-white p-6 text-sm text-light-admin-on-surface-variant">
          Không có bình luận nào trong bộ lọc hiện tại.
        </div>
      ) : (
        <div className="flex flex-col divide-y divide-light-admin-border border border-light-admin-border bg-white">
          {comments.map((c) => (
            <div key={c.id} className="p-5 flex flex-col gap-4">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="flex flex-col gap-1">
                  <div className="flex flex-wrap items-center gap-2 text-xs">
                    <span className="font-semibold text-sm text-light-admin-on-surface">
                      {c.author_name}
                    </span>
                    {c.author_email && (
                      <span className="font-code text-light-admin-on-surface-variant">
                        ({c.author_email} — ẩn công khai)
                      </span>
                    )}
                    <span className="text-light-admin-on-surface-variant">·</span>
                    <span className="font-medium text-editorial-accent">
                      {c.comment_type === "error_report"
                        ? "Báo nội dung sai hoặc đã cũ"
                        : "Hỏi thêm"}
                    </span>
                    <span className="text-light-admin-on-surface-variant">·</span>
                    <span className="font-code uppercase text-[11px]">
                      {c.status}
                    </span>
                    {c.updated_article && (
                      <>
                        <span className="text-light-admin-on-surface-variant">
                          ·
                        </span>
                        <span className="text-success font-medium">
                          Đã cập nhật vào bài
                        </span>
                      </>
                    )}
                  </div>

                  <div className="text-xs text-light-admin-on-surface-variant flex flex-wrap items-center gap-3">
                    <Link
                      href={`/${c.cluster_slug}/${c.article_slug}`}
                      target="_blank"
                      className="underline hover:text-editorial-accent"
                    >
                      Bài: {c.article_title}
                    </Link>
                    {c.linked_topic_id && (
                      <Link
                        href="/admin/topics"
                        className="text-editorial-accent hover:underline"
                      >
                        → Hàng đợi câu hỏi (source=comment · {c.linked_topic_status || "discovered"})
                      </Link>
                    )}
                    {c.linked_error_report_id && (
                      <Link
                        href="/admin/articles"
                        className="text-editorial-accent hover:underline"
                      >
                        → Hàng đợi kiểm chứng ({c.linked_error_report_status || "open"})
                      </Link>
                    )}
                  </div>
                </div>

                <span className="font-code text-xs text-light-admin-on-surface-variant">
                  {new Date(c.created_at).toLocaleString("vi-VN")}
                </span>
              </div>

              <p className="text-sm leading-6 text-light-admin-on-surface whitespace-pre-line">
                {c.body}
              </p>

              {c.replies && c.replies.length > 0 && (
                <div className="pl-4 border-l-2 border-editorial-accent flex flex-col gap-2">
                  {c.replies.map((rep) => (
                    <div key={rep.id} className="text-sm">
                      <span className="text-[11px] uppercase tracking-wider font-semibold text-editorial-accent">
                        Hỏi Đúng Chỗ trả lời
                      </span>{" "}
                      <span className="text-xs text-light-admin-on-surface-variant">
                        ({new Date(rep.created_at).toLocaleDateString("vi-VN")})
                      </span>
                      <p className="text-light-admin-on-surface-variant mt-0.5 whitespace-pre-line">
                        {rep.body}
                      </p>
                    </div>
                  ))}
                </div>
              )}

              {/* Moderation Action Bar */}
              <div className="flex flex-wrap items-center gap-2 pt-2 border-t border-light-admin-border text-xs">
                {c.status !== "approved" && (
                  <button
                    type="button"
                    onClick={() => moderate(c.id, { status: "approved" })}
                    className="px-3 py-1.5 bg-editorial-ink text-editorial-paper font-medium hover:opacity-90"
                  >
                    Duyệt hiển thị
                  </button>
                )}
                {c.status !== "rejected" && (
                  <button
                    type="button"
                    onClick={() => moderate(c.id, { status: "rejected" })}
                    className="px-3 py-1.5 border border-light-admin-border text-light-admin-on-surface hover:border-editorial-ink"
                  >
                    Từ chối
                  </button>
                )}
                {c.status !== "spam" && (
                  <button
                    type="button"
                    onClick={() => moderate(c.id, { status: "spam" })}
                    className="px-3 py-1.5 border border-light-admin-border text-danger hover:border-danger"
                  >
                    Spam
                  </button>
                )}
                <button
                  type="button"
                  onClick={() =>
                    moderate(c.id, { updated_article: !c.updated_article })
                  }
                  className="px-3 py-1.5 border border-light-admin-border text-light-admin-on-surface hover:border-editorial-accent"
                >
                  {c.updated_article
                    ? "Bỏ nhãn 'Đã cập nhật vào bài'"
                    : "Gắn nhãn 'Đã cập nhật vào bài'"}
                </button>
              </div>

              {/* Editorial Reply Box */}
              <div className="flex flex-col gap-2 pt-2">
                <textarea
                  rows={2}
                  value={replyDrafts[c.id] || ""}
                  onChange={(e) =>
                    setReplyDrafts((prev) => ({
                      ...prev,
                      [c.id]: e.target.value,
                    }))
                  }
                  placeholder="Viết phản hồi chính thức dưới tên 'Hỏi Đúng Chỗ trả lời'..."
                  className="w-full border border-light-admin-border px-3 py-2 text-sm focus:border-editorial-ink focus:outline-none"
                />
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <label className="inline-flex items-center gap-2 text-xs text-light-admin-on-surface-variant">
                    <input
                      type="checkbox"
                      checked={Boolean(replyMarkUpdated[c.id])}
                      onChange={(e) =>
                        setReplyMarkUpdated((prev) => ({
                          ...prev,
                          [c.id]: e.target.checked,
                        }))
                      }
                    />
                    Đồng thời gắn nhãn &ldquo;Đã cập nhật vào bài&rdquo;
                  </label>
                  <button
                    type="button"
                    onClick={() => sendReply(c.id)}
                    className="px-3.5 py-1.5 bg-editorial-accent text-editorial-paper text-xs font-medium hover:opacity-90"
                  >
                    Gửi trả lời &amp; Duyệt
                  </button>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
