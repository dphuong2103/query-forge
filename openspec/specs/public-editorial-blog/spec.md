# public-editorial-blog Specification

## Purpose

Defines the public "Hỏi Đúng Chỗ" (`hoidungcho.com`) Vietnamese editorial website, mandatory per-article E-E-A-T trust components, XSS-safe rendering, self-built moderated reader comments, typographic cover images, hub activation gating, and technical SEO outputs.

## Requirements

### Requirement: Public article page renders mandatory E-E-A-T trust components and XSS-safe content
Every published article page at `/[cluster]/[slug]` SHALL render in exact editorial order: category kicker, Newsreader H1 title, standfirst, meta line (`Cập nhật dd/mm/yyyy · Người viết: … · Người duyệt: … · Đã kiểm chứng · Báo lỗi`) where author/reviewer names link to `/gioi-thieu`, `"Đã kiểm chứng"` appears once as plain text, and `"Báo lỗi"` jumps to the comment form in error-report mode; typographic cover image (`>= 1200px` wide); `"Trả lời nhanh"`; step-by-step XSS-safe content with Newsreader numerals and copyable JetBrains Mono code blocks; `"Phạm vi & Giới hạn"`; `"Nguồn tham khảo"` with access dates; affiliate disclosure (if any); end-of-article brick-red dot after the final period; `"THẢO LUẬN"` reader discussion; and `"Bài viết liên quan"`. Public article pages SHALL NOT render an update history section (`"Lịch sử cập nhật"`) or a separate `"Báo lỗi nội dung"` widget.

#### Scenario: Published article renders all required trust elements safely
- **WHEN** a reader requests `/[cluster]/[slug]` for a published article
- **THEN** the response returns HTTP `200` with canonical metadata, `max-image-preview:large`, JSON-LD `Article` (with `dateModified` matching the displayed date) + `BreadcrumbList` (+ `FAQPage`/`HowTo` only when genuinely present), Direct Answer, Scope & Limitations, References, end-of-article red dot, and the Discussion section, with any raw `<script>` tags neutralized

### Requirement: Self-built moderated reader discussion and pipeline routing
Every published article page SHALL include a self-built `"THẢO LUẬN"` section (`"Bạn vẫn gặp lỗi? Hỏi tiếp ở đây"`, `"Bình luận được duyệt trước khi hiển thị"`) without requiring reader login or third-party comment embeds. Comments SHALL default to `pending` moderation, enforce honeypot + rate limiting + optional Cloudflare Turnstile verification, never expose optional reader emails publicly, render links with `rel="ugc nofollow"`, route `"Hỏi thêm"` submissions into the pipeline's question queue (`source = 'comment'`), and route `"Báo nội dung sai hoặc đã cũ"` submissions into the article's fact-check queue (`error_reports`). Approved editorial replies SHALL render indented with a thin left rule and `"Hỏi Đúng Chỗ trả lời"`, and resolved feedback SHALL support the plain-text `"Đã cập nhật vào bài"` label.

#### Scenario: Reader submits a follow-up question comment
- **WHEN** a reader posts a valid `"Hỏi thêm"` comment to `POST /api/public/articles/{id}/comments`
- **THEN** the system stores the comment as `pending`, creates a linked topic in the pipeline question queue with `source = 'comment'`, omits `author_email` from public responses, and returns HTTP `201`

#### Scenario: Reader reports outdated or inaccurate content via comments
- **WHEN** a reader posts a valid `"Báo nội dung sai hoặc đã cũ"` comment to `POST /api/public/articles/{id}/comments`
- **THEN** the system stores the comment as `pending`, creates a linked item in the article's fact-check queue (`error_reports`), and returns HTTP `201`

### Requirement: Canonical sitemap, robots, RSS, paginated category hubs, and hub-depth indexation gating
The public site SHALL serve `sitemap.xml`, `robots.txt`, `/rss.xml`, trust pages (`/gioi-thieu`, `/chinh-sach-bien-tap`, `/cong-khai-tiep-thi`, `/chinh-sach-bao-mat`, `/lien-he`), paginated category hubs `/[cluster]?page=N`, `/the/[tag]` (`noindex, follow`), and `/tim-kiem` (`noindex, follow`), ensuring only canonical published articles, trust pages, and hubs with `>= 5` published articles appear in `sitemap.xml`, while under-threshold hubs (`< 5`) emit `noindex, follow`.

#### Scenario: Sitemap excludes drafts, search pages, and under-threshold hubs
- **WHEN** a crawler fetches `/sitemap.xml` while a cluster has fewer than `5` published articles and one article is published
- **THEN** `/sitemap.xml` includes the published article URL and excludes draft URLs, `/tim-kiem`, and the under-threshold cluster hub URL
