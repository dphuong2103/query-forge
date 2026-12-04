import Link from "next/link";
import { cookies } from "next/headers";
import { INTERNAL_API_URL, type SiteWithSettings } from "@/lib/api";
import {
  ADMIN_NAV_GROUPS,
  ARTICLE_VERIFICATION_CHECKLIST,
  PIPELINE_STEP_LABELS,
} from "@/lib/admin-guide-data";

export const dynamic = "force-dynamic";

interface GuideSnapshot {
  site: SiteWithSettings | null;
  pendingComments: number;
  openErrorReports: number;
  topicsAwaitingApproval: number;
  approvedTopics: number;
  articlesAwaitingReview: number;
  readyToPublishArticles: number;
  scheduledArticles: number;
  publishedArticles: number;
  failedJobs: number;
  pendingHandoffJobs: number;
  stepModes: Record<string, "handoff" | "api">;
  pendingByStep: Record<string, number>;
  authenticatedCLIs: string[];
  installedCLIs: number;
}

async function loadLiveSnapshot(): Promise<GuideSnapshot> {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

  const headers = { Cookie: cookieHeader };

  const [
    sitesRes,
    commentsRes,
    reportsRes,
    topicsRes,
    articlesRes,
    jobsRes,
    handoffRes,
    cliRes,
  ] = await Promise.all([
    fetch(`${INTERNAL_API_URL}/api/admin/sites`, {
      headers,
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/comments?status=pending`, {
      headers,
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/error-reports`, {
      headers,
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/topics`, {
      headers,
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/articles`, {
      headers,
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/ops/jobs`, {
      headers,
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/handoff/jobs`, {
      headers,
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/cli/providers`, {
      headers,
      cache: "no-store",
    }).catch(() => null),
  ]);

  const site =
    sitesRes && sitesRes.ok
      ? (((await sitesRes.json()) as { sites?: SiteWithSettings[] }).sites ||
          [])[0] || null
      : null;

  const pendingComments =
    commentsRes && commentsRes.ok
      ? (((await commentsRes.json()) as { comments?: unknown[] }).comments ||
          []
        ).length
      : 0;

  const reports =
    reportsRes && reportsRes.ok
      ? ((await reportsRes.json()) as {
          reports?: Array<{ status: string }>;
        }).reports || []
      : [];
  const openErrorReports = reports.filter((r) => r.status === "open").length;

  const topics =
    topicsRes && topicsRes.ok
      ? ((await topicsRes.json()) as {
          topics?: Array<{ status: string }>;
        }).topics || []
      : [];
  const topicsAwaitingApproval = topics.filter(
    (t) => t.status === "collected" || t.status === "analyzed"
  ).length;
  const approvedTopics = topics.filter((t) => t.status === "approved").length;

  const articles =
    articlesRes && articlesRes.ok
      ? ((await articlesRes.json()) as {
          articles?: Array<{ status: string }>;
        }).articles || []
      : [];
  const articlesAwaitingReview = articles.filter(
    (a) =>
      a.status === "draft" ||
      a.status === "qa_failed" ||
      a.status === "in_review"
  ).length;
  const readyToPublishArticles = articles.filter(
    (a) => a.status === "ready_to_publish"
  ).length;
  const scheduledArticles = articles.filter(
    (a) => a.status === "scheduled"
  ).length;
  const publishedArticles = articles.filter(
    (a) => a.status === "published"
  ).length;

  const opsJobs =
    jobsRes && jobsRes.ok
      ? ((await jobsRes.json()) as {
          jobs?: Array<{ state: string }>;
        }).jobs || []
      : [];
  const failedJobs = opsJobs.filter(
    (j) => j.state === "discarded" || j.state === "retryable"
  ).length;

  const handoffData =
    handoffRes && handoffRes.ok
      ? ((await handoffRes.json()) as {
          pending_by_step?: Record<string, number>;
          step_modes?: Record<string, "handoff" | "api">;
        })
      : {};
  const pendingByStep = handoffData.pending_by_step || {};
  const pendingHandoffJobs = Object.values(pendingByStep).reduce(
    (sum, n) => sum + (Number(n) || 0),
    0
  );
  const stepModes = handoffData.step_modes || {
    query_mapping: "handoff",
    scoring_classifiers: "handoff",
    research: "handoff",
    draft: "handoff",
    qa: "handoff",
  };

  const cliProviders =
    cliRes && cliRes.ok
      ? ((await cliRes.json()) as {
          providers?: Array<{
            display_name: string;
            installed: boolean;
            authenticated: boolean;
          }>;
        }).providers || []
      : [];
  const authenticatedCLIs = cliProviders
    .filter((p) => p.installed && p.authenticated)
    .map((p) => p.display_name);
  const installedCLIs = cliProviders.filter((p) => p.installed).length;

  return {
    site,
    pendingComments,
    openErrorReports,
    topicsAwaitingApproval,
    approvedTopics,
    articlesAwaitingReview,
    readyToPublishArticles,
    scheduledArticles,
    publishedArticles,
    failedJobs,
    pendingHandoffJobs,
    stepModes,
    pendingByStep,
    authenticatedCLIs,
    installedCLIs,
  };
}

export default async function AdminGuidePage() {
  const s = await loadLiveSnapshot();
  const hasHandoffStep = Object.values(s.stepModes).some(
    (m) => m === "handoff"
  );
  const refreshedAt = new Date().toLocaleString("vi-VN", {
    timeZone: "Asia/Ho_Chi_Minh",
  });

  const actionQueue: Array<{
    label: string;
    count: number;
    href: string;
    cta: string;
    tone: "urgent" | "attention" | "info";
  }> = [
    {
      label: "Bình luận chờ duyệt",
      count: s.pendingComments,
      href: "/admin/comments",
      cta: "Mở Bình luận & Duyệt",
      tone: "attention",
    },
    {
      label: "Báo lỗi độc giả đang mở",
      count: s.openErrorReports,
      href: "/admin/articles",
      cta: "Xem mục Báo lỗi",
      tone: "urgent",
    },
    {
      label: "Bài nháp cần kiểm chứng",
      count: s.articlesAwaitingReview,
      href: "/admin/articles",
      cta: "Biên tập & Duyệt",
      tone: "attention",
    },
    {
      label: "Bài sẵn sàng xuất bản",
      count: s.readyToPublishArticles,
      href: "/admin/articles",
      cta: "Đăng hoặc hẹn giờ",
      tone: "info",
    },
    {
      label: "Chủ đề chờ duyệt",
      count: s.topicsAwaitingApproval,
      href: "/admin/topics",
      cta: "Mở Chủ đề & SEO",
      tone: "info",
    },
    {
      label: "Job nền lỗi / cần chạy lại",
      count: s.failedJobs,
      href: "/admin/jobs",
      cta: "Kiểm tra Hàng đợi Jobs",
      tone: "urgent",
    },
  ];

  return (
    <>
      <header className="bg-light-surface-card border-b border-light-admin-border px-gutter-lg h-16 flex items-center justify-between gap-gutter-md">
        <div>
          <h1 className="font-headline text-xl font-semibold">
            Hướng dẫn vận hành hằng ngày
          </h1>
          <p className="text-xs text-light-admin-on-surface-variant">
            Đồng bộ trực tiếp với cấu hình, chế độ AI và hàng đợi thực tế · Cập
            nhật lúc <span className="font-code">{refreshedAt}</span>
          </p>
        </div>
        <Link
          href="/admin/guide"
          className="px-3 py-1.5 rounded border border-light-admin-border text-xs font-medium hover:border-primary"
        >
          Làm mới số liệu
        </Link>
      </header>

      <main className="flex-1 p-gutter-lg flex flex-col gap-gutter-lg max-w-5xl">
        {/* 1. Live Today Queue */}
        <section className="flex flex-col gap-3">
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <h2 className="font-headline text-base font-semibold">
              1. Việc cần xử lý ngay hôm nay (dữ liệu trực tiếp)
            </h2>
            <span className="text-xs text-light-admin-on-surface-variant">
              Đang xuất bản công khai:{" "}
              <strong className="font-code text-light-admin-on-surface">
                {s.publishedArticles}
              </strong>{" "}
              bài · Đang hẹn giờ:{" "}
              <strong className="font-code text-light-admin-on-surface">
                {s.scheduledArticles}
              </strong>{" "}
              bài
            </span>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-gutter-md">
            {actionQueue.map((item) => {
              const badgeClass =
                item.count === 0
                  ? "bg-success-container text-on-success-container"
                  : item.tone === "urgent"
                    ? "bg-danger-container text-on-danger-container"
                    : item.tone === "attention"
                      ? "bg-amber-container text-on-amber-container"
                      : "bg-primary-container text-on-primary-container";

              return (
                <Link
                  key={item.label}
                  href={item.href}
                  className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col justify-between gap-3 hover:border-primary transition-colors"
                >
                  <div className="flex items-start justify-between gap-2">
                    <span className="text-xs font-medium text-light-admin-on-surface-variant">
                      {item.label}
                    </span>
                    <span
                      className={`px-2 py-0.5 rounded-full font-code text-xs font-semibold tabular-nums ${badgeClass}`}
                    >
                      {item.count}
                    </span>
                  </div>
                  <div className="flex items-center justify-between text-xs">
                    <span className="text-light-admin-on-surface-variant">
                      {item.count === 0 ? "Không có tồn đọng" : "Cần kiểm tra"}
                    </span>
                    <span className="font-medium text-primary">
                      {item.cta} →
                    </span>
                  </div>
                </Link>
              );
            })}
          </div>
        </section>

        {/* 2. Live Runtime Config & AI Execution Mode */}
        <section className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-4">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-light-admin-border pb-3">
            <div>
              <h2 className="font-headline text-base font-semibold">
                2. Trạng thái hệ thống &amp; chế độ AI hiện hành
              </h2>
              <p className="text-xs text-light-admin-on-surface-variant">
                Số liệu đọc trực tiếp từ Cấu hình và Handoff — thay đổi cấu hình
                sẽ tự động phản ánh tại đây.
              </p>
            </div>
            <div className="flex items-center gap-2 text-xs">
              <Link
                href="/admin/cli"
                className="px-2.5 py-1 rounded border border-light-admin-border hover:border-primary font-medium"
              >
                AI CLI ({s.authenticatedCLIs.length}/{s.installedCLIs} sẵn sàng)
              </Link>
              <Link
                href="/admin/settings"
                className="px-2.5 py-1 rounded border border-light-admin-border hover:border-primary font-medium"
              >
                Mở Cấu hình
              </Link>
              {hasHandoffStep && (
                <Link
                  href="/admin/handoff"
                  className="px-2.5 py-1 rounded bg-primary-container text-on-primary-container border border-primary-border font-medium"
                >
                  Handoff LLM ({s.pendingHandoffJobs} chờ)
                </Link>
              )}
            </div>
          </div>

          {s.site && (
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3 text-xs">
              <div className="rounded border border-light-admin-border bg-light-admin-surface p-3 flex flex-col gap-1">
                <span className="text-light-admin-on-surface-variant">
                  Tự động xuất bản
                </span>
                <strong className="font-code text-sm">
                  {s.site.auto_publish ? "BẬT (Auto)" : "TẮT (Duyệt tay)"}
                </strong>
              </div>
              <div className="rounded border border-light-admin-border bg-light-admin-surface p-3 flex flex-col gap-1">
                <span className="text-light-admin-on-surface-variant">
                  Giới hạn đăng / ngày
                </span>
                <strong className="font-code text-sm tabular-nums">
                  Tối đa {s.site.daily_publish_cap} bài (mục tiêu{" "}
                  {s.site.target_daily_cadence_min}–
                  {s.site.target_daily_cadence_max})
                </strong>
              </div>
              <div className="rounded border border-light-admin-border bg-light-admin-surface p-3 flex flex-col gap-1">
                <span className="text-light-admin-on-surface-variant">
                  Ngưỡng mở chuyên mục
                </span>
                <strong className="font-code text-sm tabular-nums">
                  ≥ {s.site.hub_min_published_articles} bài đã đăng
                </strong>
              </div>
              <div className="rounded border border-light-admin-border bg-light-admin-surface p-3 flex flex-col gap-1">
                <span className="text-light-admin-on-surface-variant">
                  Hạn mức AI / SERP ngày
                </span>
                <strong className="font-code text-sm tabular-nums">
                  ${s.site.daily_ai_budget_usd.toFixed(2)} / $
                  {s.site.daily_serp_budget_usd.toFixed(2)}
                </strong>
              </div>
            </div>
          )}

          <div className="flex flex-col gap-2">
            <div className="text-xs font-semibold">
              Chế độ thực thi từng bước Pipeline AI
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-2 text-xs">
              {Object.entries(PIPELINE_STEP_LABELS).map(([stepKey, meta]) => {
                const mode = s.stepModes[stepKey] || "handoff";
                const pending = s.pendingByStep[stepKey] || 0;
                return (
                  <div
                    key={stepKey}
                    className="rounded border border-light-admin-border p-2.5 flex flex-col gap-1"
                  >
                    <div className="font-medium">{meta.title}</div>
                    <div className="flex items-center justify-between gap-1">
                      <span
                        className={`px-1.5 py-0.5 rounded font-code text-[10px] font-semibold ${
                          mode === "api"
                            ? "bg-success-container text-on-success-container"
                            : "bg-amber-container text-on-amber-container"
                        }`}
                      >
                        {mode === "api" ? "AI API" : "Handoff LLM"}
                      </span>
                      {pending > 0 && (
                        <span className="font-code text-[11px] text-light-admin-on-surface-variant">
                          {pending} chờ
                        </span>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        </section>

        {/* 3. Daily Workflow */}
        <section className="flex flex-col gap-3">
          <h2 className="font-headline text-base font-semibold">
            3. Nhịp vận hành hằng ngày (4 bước chuẩn)
          </h2>

          <div className="grid grid-cols-1 md:grid-cols-2 gap-gutter-md text-xs leading-relaxed">
            {/* Step 1 */}
            <article className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-2.5">
              <div className="flex items-center justify-between gap-2">
                <span className="font-semibold text-sm">
                  Bước 1 · Kiểm tra đầu ngày
                </span>
                <span className="font-code text-[11px] text-light-admin-on-surface-variant">
                  ~5 phút
                </span>
              </div>
              <ol className="list-decimal pl-4 flex flex-col gap-1.5 text-light-admin-on-surface-variant">
                <li>
                  Mở{" "}
                  <Link href="/admin" className="text-primary font-medium hover:underline">
                    Tổng quan
                  </Link>{" "}
                  đảm bảo trạng thái{" "}
                  <strong className="text-light-admin-on-surface">
                    API &amp; DB: Sẵn sàng
                  </strong>
                  .
                </li>
                <li>
                  Kiểm tra{" "}
                  <Link href="/admin/jobs" className="text-primary font-medium hover:underline">
                    Hàng đợi Jobs
                  </Link>
                  : nếu có job ở trạng thái{" "}
                  <code className="font-code">retryable</code> hoặc{" "}
                  <code className="font-code">discarded</code>, nhấn chạy lại.
                </li>
                <li>
                  Xem nhanh{" "}
                  <Link href="/admin/costs" className="text-primary font-medium hover:underline">
                    AI &amp; Chi phí
                  </Link>{" "}
                  nếu đang bật bước chạy bằng AI API.
                </li>
              </ol>
            </article>

            {/* Step 2 */}
            <article className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-2.5">
              <div className="flex items-center justify-between gap-2">
                <span className="font-semibold text-sm">
                  Bước 2 · Duyệt bình luận &amp; xử lý báo lỗi
                </span>
                <span className="font-code text-[11px] text-light-admin-on-surface-variant">
                  ~5–10 phút
                </span>
              </div>
              <ol className="list-decimal pl-4 flex flex-col gap-1.5 text-light-admin-on-surface-variant">
                <li>
                  Vào{" "}
                  <Link href="/admin/comments" className="text-primary font-medium hover:underline">
                    Bình luận &amp; Duyệt
                  </Link>
                  : nhấn{" "}
                  <strong className="text-light-admin-on-surface">
                    Duyệt hiển thị
                  </strong>{" "}
                  cho câu hỏi/góp ý hợp lệ hoặc{" "}
                  <strong className="text-light-admin-on-surface">
                    Từ chối
                  </strong>{" "}
                  với spam. Phản hồi dạng <em>Hỏi thêm</em> tự động đẩy câu hỏi
                  vào hàng đợi chủ đề.
                </li>
                <li>
                  Kéo xuống mục{" "}
                  <strong className="text-light-admin-on-surface">
                    Báo lỗi từ độc giả
                  </strong>{" "}
                  ở cuối{" "}
                  <Link href="/admin/articles" className="text-primary font-medium hover:underline">
                    Bài viết &amp; Duyệt
                  </Link>
                  : nếu bài đúng bị cũ/sai, sửa trực tiếp bài đó → nhấn{" "}
                  <strong className="text-light-admin-on-surface">
                    Cập nhật bản công khai
                  </strong>{" "}
                  → nhấn{" "}
                  <strong className="text-light-admin-on-surface">
                    Đánh dấu đã xử lý
                  </strong>
                  .
                </li>
              </ol>
            </article>

            {/* Step 3 */}
            <article className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-2.5 md:col-span-2">
              <div className="flex items-center justify-between gap-2">
                <span className="font-semibold text-sm">
                  Bước 3 · Quy trình sản xuất &amp; xuất bản bài viết
                </span>
                <span className="font-code text-[11px] text-light-admin-on-surface-variant">
                  Công việc chính
                </span>
              </div>
              <div className="grid grid-cols-1 md:grid-cols-2 gap-4 text-light-admin-on-surface-variant">
                <div className="flex flex-col gap-1.5">
                  <div className="font-semibold text-light-admin-on-surface">
                    A. Chọn chủ đề &amp; Nghiên cứu
                  </div>
                  <ol className="list-decimal pl-4 flex flex-col gap-1">
                    <li>
                      Thu thập hoặc nhập câu hỏi mới tại{" "}
                      <Link href="/admin/sources" className="text-primary font-medium hover:underline">
                        Nguồn dữ liệu
                      </Link>
                      .
                    </li>
                    <li>
                      Mở{" "}
                      <Link href="/admin/topics" className="text-primary font-medium hover:underline">
                        Chủ đề &amp; SEO
                      </Link>{" "}
                      (đang có{" "}
                      <strong className="font-code text-light-admin-on-surface">
                        {s.approvedTopics}
                      </strong>{" "}
                      chủ đề đã duyệt): kiểm tra cổng{" "}
                      <strong className="text-light-admin-on-surface">
                        Nguồn chính thức
                      </strong>
                      , nhấn{" "}
                      <strong className="text-light-admin-on-surface">
                        Duyệt
                      </strong>{" "}
                      rồi kích hoạt{" "}
                      <strong className="text-light-admin-on-surface">
                        Bắt đầu AI Research
                      </strong>
                      .
                    </li>
                    <li>
                      Vào{" "}
                      <Link href="/admin/research" className="text-primary font-medium hover:underline">
                        Báo cáo nghiên cứu
                      </Link>
                      , kiểm tra nguồn chính thức đã xác minh rồi nhấn{" "}
                      <strong className="text-light-admin-on-surface">
                        Tạo bản nháp tiếng Việt
                      </strong>
                      .
                    </li>
                    <li>
                      Nếu bước tương ứng ở chế độ{" "}
                      <strong className="text-light-admin-on-surface">
                        Handoff LLM
                      </strong>
                      , mở{" "}
                      <Link href="/admin/handoff" className="text-primary font-medium hover:underline">
                        Handoff LLM
                      </Link>{" "}
                      để sao chép/tải file <code className="font-code">.md</code>{" "}
                      và dán kết quả từ ChatGPT/Claude trở lại hệ thống.
                    </li>
                  </ol>
                </div>

                <div className="flex flex-col gap-1.5">
                  <div className="font-semibold text-light-admin-on-surface">
                    B. Biên tập, ảnh minh họa, kiểm chứng &amp; đăng bài
                  </div>
                  <ol className="list-decimal pl-4 flex flex-col gap-1">
                    <li>
                      Mở bản nháp trong{" "}
                      <Link href="/admin/articles" className="text-primary font-medium hover:underline">
                        Bài viết &amp; Duyệt
                      </Link>
                      : rà <strong className="text-light-admin-on-surface">Tiêu đề SEO</strong>,{" "}
                      <strong className="text-light-admin-on-surface">Slug</strong>,{" "}
                      <strong className="text-light-admin-on-surface">Thẻ</strong> và nội dung
                      ở tab <strong className="text-light-admin-on-surface">Chỉnh sửa</strong> /{" "}
                      <strong className="text-light-admin-on-surface">Xem trước</strong>.
                    </li>
                    <li>
                      <strong>Chèn ảnh chụp màn hình:</strong> nhấn{" "}
                      <code className="font-code">Ctrl+V</code> /{" "}
                      <code className="font-code">Cmd+V</code>, kéo thả hoặc tải
                      lên trong khung ảnh — hệ thống tự xóa EXIF, chuyển sang
                      WebP và chèn ngay tại vị trí con trỏ.
                    </li>
                    <li>
                      Nhấn{" "}
                      <strong className="text-light-admin-on-surface">
                        Lưu &amp; chạy QA
                      </strong>{" "}
                      (hoặc{" "}
                      <strong className="text-light-admin-on-surface">
                        Tạo QA Handoff
                      </strong>
                      ), tích đủ{" "}
                      <strong className="text-light-admin-on-surface">
                        {ARTICLE_VERIFICATION_CHECKLIST.length} tiêu chí kiểm chứng
                      </strong>{" "}
                      → nhập thời gian review → nhấn{" "}
                      <strong className="text-light-admin-on-surface">
                        Xác nhận duyệt (Sẵn sàng xuất bản)
                      </strong>
                      .
                    </li>
                    <li>
                      Chọn{" "}
                      <strong className="text-light-admin-on-surface">
                        Xuất bản ngay
                      </strong>{" "}
                      hoặc{" "}
                      <strong className="text-light-admin-on-surface">
                        Hẹn giờ đăng
                      </strong>{" "}
                      (theo dõi tại{" "}
                      <Link href="/admin/schedule" className="text-primary font-medium hover:underline">
                        Lịch xuất bản
                      </Link>
                      ). Khi cần thu hồi bài công khai, dùng nút{" "}
                      <strong className="text-light-admin-on-surface">
                        Gỡ bài
                      </strong>
                      .
                    </li>
                  </ol>
                </div>
              </div>
            </article>

            {/* Step 4 */}
            <article className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-2.5">
              <div className="flex items-center justify-between gap-2">
                <span className="font-semibold text-sm">
                  Bước 4 · Rà soát định kỳ hằng tuần
                </span>
                <span className="font-code text-[11px] text-light-admin-on-surface-variant">
                  ~5–10 phút
                </span>
              </div>
              <ul className="list-disc pl-4 flex flex-col gap-1.5 text-light-admin-on-surface-variant">
                <li>
                  Xem{" "}
                  <Link href="/admin/clusters" className="text-primary font-medium hover:underline">
                    Hiệu quả theo cụm
                  </Link>{" "}
                  để ưu tiên chủ đề cho nhóm đang tăng trưởng hoặc chưa đủ ngưỡng{" "}
                  <strong className="font-code text-light-admin-on-surface">
                    {s.site?.hub_min_published_articles ?? 5}
                  </strong>{" "}
                  bài mở chuyên mục công khai.
                </li>
                <li>
                  Rà{" "}
                  <Link href="/admin/settings" className="text-primary font-medium hover:underline">
                    Cấu hình
                  </Link>{" "}
                  để bảo đảm Hard Cap ngày và ngân sách AI/SERP phù hợp nhịp xuất
                  bản.
                </li>
              </ul>
            </article>

            {/* Mandatory Checklist (auto-synced with ArticlesClient) */}
            <article className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-2.5">
              <div className="flex items-center justify-between gap-2">
                <span className="font-semibold text-sm">
                  Tiêu chí kiểm chứng bắt buộc trước khi đăng
                </span>
                <span className="font-code text-[11px] text-light-admin-on-surface-variant">
                  {ARTICLE_VERIFICATION_CHECKLIST.length} mục
                </span>
              </div>
              <ul className="flex flex-col gap-1.5 text-light-admin-on-surface-variant">
                {ARTICLE_VERIFICATION_CHECKLIST.map((item, idx) => (
                  <li key={item.key} className="flex items-start gap-2">
                    <span className="font-code text-[11px] font-semibold text-primary shrink-0">
                      0{idx + 1}.
                    </span>
                    <span>{item.label}</span>
                  </li>
                ))}
              </ul>
              <p className="text-[11px] text-light-admin-on-surface-variant border-t border-light-admin-border pt-2">
                Lưu ý bảo mật ảnh chụp: luôn che email cá nhân, API key, mã đơn
                hàng hoặc thông tin tài khoản trước khi dán ảnh vào trình biên
                tập. Khi giao diện công cụ thay đổi, hãy sửa bài cũ và nhấn{" "}
                <strong className="text-light-admin-on-surface">
                  Cập nhật bản công khai
                </strong>{" "}
                thay vì tạo bài trùng slug.
              </p>
            </article>
          </div>
        </section>

        {/* 4. Auto-Synced Screen Directory */}
        <section className="bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
          <div className="px-gutter-md py-gutter-sm border-b border-light-admin-border flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="font-headline text-base font-semibold">
                4. Bản đồ màn hình QueryForge Studio
              </h2>
              <p className="text-xs text-light-admin-on-surface-variant">
                Tự động đồng bộ từ cấu trúc điều hướng quản trị — mọi màn hình
                mới đều được kiểm tra bắt buộc khi build/CI.
              </p>
            </div>
          </div>

          <div className="divide-y divide-light-admin-border">
            {ADMIN_NAV_GROUPS.map((group) => (
              <div key={group.label} className="p-gutter-md flex flex-col gap-2">
                <div className="text-[11px] font-semibold uppercase tracking-wider text-light-admin-on-surface-variant">
                  {group.label}
                </div>
                <div className="grid grid-cols-1 md:grid-cols-2 gap-2.5">
                  {group.items.map((item) => (
                    <Link
                      key={item.href}
                      href={item.href}
                      className="rounded border border-light-admin-border bg-light-admin-surface/50 px-3 py-2 hover:border-primary transition-colors flex flex-col gap-0.5"
                    >
                      <div className="flex items-center justify-between gap-2 text-xs">
                        <span className="font-semibold text-light-admin-on-surface">
                          {item.label}
                        </span>
                        <span className="font-code text-[11px] text-primary">
                          {item.href}
                        </span>
                      </div>
                      <p className="text-xs text-light-admin-on-surface-variant leading-snug">
                        {item.purpose}
                      </p>
                    </Link>
                  ))}
                </div>
              </div>
            ))}
          </div>
        </section>
      </main>
    </>
  );
}
