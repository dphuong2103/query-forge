"use client";

import Link from "next/link";

export type WorkflowStage = "topics" | "research" | "articles" | "schedule";

const STAGES: Array<{
  key: WorkflowStage;
  num: string;
  title: string;
  hint: string;
  href: string;
}> = [
  {
    key: "topics",
    num: "1",
    title: "Chọn chủ đề",
    hint: "Duyệt câu hỏi & gắn link tài liệu gốc",
    href: "/admin/topics",
  },
  {
    key: "research",
    num: "2",
    title: "Nghiên cứu nguồn",
    hint: "AI đọc tài liệu gốc & rút ra ý chính",
    href: "/admin/research",
  },
  {
    key: "articles",
    num: "3",
    title: "Viết & kiểm chứng",
    hint: "Sửa bài nháp, dán ảnh & tick 4 mục",
    href: "/admin/articles",
  },
  {
    key: "schedule",
    num: "4",
    title: "Xuất bản",
    hint: "Đăng ngay hoặc hẹn giờ lên web",
    href: "/admin/schedule",
  },
];

export default function WorkflowGuideStrip({
  current,
}: {
  current?: WorkflowStage;
}) {
  return (
    <nav
      aria-label="Quy trình xuất bản 4 bước"
      className="grid grid-cols-2 lg:grid-cols-4 gap-2 text-xs"
    >
      {STAGES.map((st) => {
        const active = current === st.key;
        return (
          <Link
            key={st.key}
            href={st.href}
            className={`rounded-lg border px-3 py-2 flex items-start gap-2.5 transition-colors ${
              active
                ? "border-primary bg-primary-container text-on-primary-container"
                : "border-light-admin-border bg-light-surface-card hover:border-primary"
            }`}
          >
            <span
              className={`w-5 h-5 rounded-full inline-flex items-center justify-center font-code text-[11px] font-bold shrink-0 mt-0.5 ${
                active
                  ? "bg-primary text-on-primary"
                  : "bg-light-admin-surface text-light-admin-on-surface-variant border border-light-admin-border"
              }`}
            >
              {st.num}
            </span>
            <div className="min-w-0">
              <div className="font-semibold leading-tight">{st.title}</div>
              <div className="text-[11px] text-light-admin-on-surface-variant leading-snug mt-0.5">
                {st.hint}
              </div>
            </div>
          </Link>
        );
      })}
    </nav>
  );
}
