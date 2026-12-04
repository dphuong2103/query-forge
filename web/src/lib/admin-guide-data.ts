export interface AdminNavItem {
  href: string;
  label: string;
  purpose: string;
}

export interface AdminNavGroup {
  label: string;
  items: AdminNavItem[];
}

/**
 * Single source of truth for QueryForge Studio navigation AND the in-admin
 * daily guide (/admin/guide). `scripts/check-admin-guide.mjs` verifies during
 * `npm run lint` / CI that every protected admin page is listed here so the
 * sidebar and guide can never drift out of sync.
 */
export const ADMIN_NAV_GROUPS: AdminNavGroup[] = [
  {
    label: "Pipeline",
    items: [
      {
        href: "/admin",
        label: "Tổng quan",
        purpose:
          "Kiểm tra trạng thái API/DB, giới hạn vận hành hiện tại và danh sách cụm chủ đề cùng tên miền cạnh tranh.",
      },
      {
        href: "/admin/sources",
        label: "Nguồn dữ liệu",
        purpose:
          "Chạy thu thập câu hỏi tự động từ các nguồn cấu hình hoặc nhập thủ công câu hỏi từ người dùng.",
      },
      {
        href: "/admin/topics",
        label: "Chủ đề & SEO",
        purpose:
          "Chấm điểm, gộp trùng, duyệt chủ đề đủ tiêu chuẩn nguồn chính thức và kích hoạt nghiên cứu AI.",
      },
      {
        href: "/admin/clusters",
        label: "Hiệu quả theo cụm",
        purpose:
          "Theo dõi hiệu suất từng cụm chủ đề để ưu tiên nội dung cho nhóm đang tăng trưởng hoặc còn thiếu bài.",
      },
      {
        href: "/admin/handoff",
        label: "Handoff LLM",
        purpose:
          "Chạy 1-click bằng AI CLI đã đăng nhập (tự động nhập kết quả khi xong) hoặc tải/sao chép Prompt Pack (.md) để dán kết quả thủ công.",
      },
      {
        href: "/admin/research",
        label: "Báo cáo nghiên cứu",
        purpose:
          "Đối chiếu nguồn chính thức đã xác minh của từng chủ đề và khởi tạo bản nháp tiếng Việt kèm QA.",
      },
    ],
  },
  {
    label: "Biên tập",
    items: [
      {
        href: "/admin/articles",
        label: "Bài viết & Duyệt",
        purpose:
          "Biên tập Markdown, dán/tải ảnh minh họa (tự động đổi WebP & xóa EXIF), chạy QA, hoàn thành checklist kiểm chứng, xuất bản và xử lý báo lỗi từ độc giả.",
      },
      {
        href: "/admin/comments",
        label: "Bình luận & Duyệt",
        purpose:
          "Duyệt hoặc từ chối bình luận chờ duyệt, trả lời chính thức và theo dõi các câu hỏi mới hoặc báo sai từ độc giả.",
      },
      {
        href: "/admin/schedule",
        label: "Lịch xuất bản",
        purpose:
          "Xem danh sách bài đã hẹn giờ đăng theo lịch và xuất bản sớm ngay khi cần.",
      },
    ],
  },
  {
    label: "Vận hành",
    items: [
      {
        href: "/admin/guide",
        label: "Hướng dẫn vận hành",
        purpose:
          "Sổ tay vận hành hằng ngày tự động cập nhật theo trạng thái hàng đợi, chế độ AI và cấu hình thực tế.",
      },
      {
        href: "/admin/cli",
        label: "AI CLI & Đăng nhập",
        purpose:
          "Đăng nhập Codex, Claude Code, Gemini CLI hoặc CLI tùy chỉnh trực tiếp trên trình duyệt (không cần SSH) và quản lý model/token.",
      },
      {
        href: "/admin/jobs",
        label: "Hàng đợi Jobs",
        purpose:
          "Giám sát các tác vụ nền (thu thập, nghiên cứu, viết bài, đăng bài hẹn giờ) và chạy lại khi có job lỗi.",
      },
      {
        href: "/admin/costs",
        label: "AI & Chi phí",
        purpose:
          "Theo dõi chi phí AI/SERP theo ngày và quản lý phiên bản prompt của hệ thống.",
      },
      {
        href: "/admin/settings",
        label: "Cấu hình",
        purpose:
          "Điều chỉnh chế độ tự xuất bản, giới hạn bài/ngày (Hard Cap), ngưỡng mở chuyên mục và hạn mức ngân sách.",
      },
    ],
  },
];

export type VerificationChecklistKey =
  | "sources_verified"
  | "no_fake_testing"
  | "natural_vietnamese"
  | "scope_verified";

export interface VerificationChecklistItem {
  key: VerificationChecklistKey;
  label: string;
}

/**
 * Shared mandatory editorial verification checklist used by both
 * ArticlesClient (publish gate) and the in-admin daily guide.
 */
export const ARTICLE_VERIFICATION_CHECKLIST: readonly VerificationChecklistItem[] =
  [
    {
      key: "sources_verified",
      label:
        "Đã đối chiếu các bước kỹ thuật trực tiếp với tài liệu chính thức",
    },
    {
      key: "no_fake_testing",
      label:
        "Không có tuyên bố bịa đặt trải nghiệm thử nghiệm sản phẩm vật lý",
    },
    {
      key: "natural_vietnamese",
      label: "Tiếng Việt tự nhiên, không văn phong dịch máy hoặc lan man",
    },
    {
      key: "scope_verified",
      label:
        "Đã kiểm tra rõ Phạm vi & Giới hạn và công khai liên kết tiếp thị",
    },
  ] as const;

export const PIPELINE_STEP_LABELS: Record<
  string,
  { title: string; description: string }
> = {
  query_mapping: {
    title: "Chuẩn hóa truy vấn",
    description: "Ánh xạ câu hỏi gốc sang truy vấn chuẩn tiếng Việt.",
  },
  scoring_classifiers: {
    title: "Chấm điểm & phân loại",
    description: "Đánh giá ý định tìm kiếm, độ khó và nguồn chính thức.",
  },
  research: {
    title: "Nghiên cứu nguồn chính thức",
    description: "Tổng hợp tài liệu chính hãng làm cơ sở cho bài hướng dẫn.",
  },
  draft: {
    title: "Viết bản nháp tiếng Việt",
    description: "Soạn bài viết cấu trúc rõ ràng từ báo cáo nghiên cứu.",
  },
  qa: {
    title: "Kiểm tra chất lượng (QA)",
    description: "Rà lỗi cấu trúc, trích dẫn, văn phong và phạm vi nội dung.",
  },
};
