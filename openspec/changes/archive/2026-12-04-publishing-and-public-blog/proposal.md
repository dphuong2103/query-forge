# Proposal

## Why

Approved articles need a safe, idempotent, versioned publishing transaction with strict daily cadence caps (`<= 5/day`, `auto_publish = false`) and a fast, trustworthy Vietnamese public blog ("Lời Giải") implementing all E-E-A-T trust elements, technical SEO standards, and Stitch audit fixes without ever exposing drafts or thin hubs.

## What Changes

- Add PostgreSQL schema (`migrations/00004_publishing.sql`) for immutable `article_versions`, `publish_events` (idempotency keys), and reader `error_reports` ("Báo lỗi nội dung").
- Implement `internal/publishing` with transactional idempotent publishing, scheduling, unpublishing, atomic `clusters.published_article_count` synchronization, hard daily publish cap enforcement (`site_settings.daily_publish_cap`), and public read-only APIs that strictly filter `status = 'published'`.
- Build the complete "Lời Giải" public Next.js site (`web/`): Homepage, Article Detail (`/[cluster]/[slug]` with Direct Answer, explicit Scope & Limitations, safe Markdown rendering, Affiliate Disclosure, verifiable References, linked Reviewer bio to `/gioi-thieu` & `/chinh-sach-bien-tap`, immutable version history, JSON-LD `Article` + `BreadcrumbList`, and inline `"Báo lỗi nội dung"` form), Hub pages (`/[cluster]`, `noindex` until `>= 5` published articles), Search (`/tim-kiem`, `noindex`), all 5 trust pages (`/gioi-thieu`, `/chinh-sach-bien-tap`, `/cong-khai-tiep-thi`, `/chinh-sach-bao-mat`, `/lien-he`), canonical `sitemap.xml`, `robots.txt`, and `/rss.xml`.
- Add Publish / Schedule / Unpublish controls to `/admin/articles` and build `/admin/schedule` ("Lịch xuất bản") in QueryForge Studio.

## Capabilities

### New Capabilities
- `safe-publishing`: Idempotent transactional article publishing, immutable version snapshots, daily publish cap enforcement, scheduling, unpublishing, and strict draft/rejected isolation.
- `public-editorial-blog`: Fast Vietnamese SSR editorial website with E-E-A-T trust elements (Scope & Limitations, verifiable References, linked Reviewer bio, Report-Error intake, monetization disclosure), `>= 5` article hub-indexation gating, and canonical technical SEO (`sitemap.xml`, `robots.txt`, RSS, JSON-LD, 404).

### Modified Capabilities
<!-- None -->

## Impact

- **Database:** Adds `migrations/00004_publishing.sql` and `sql/queries/publishing.sql`.
- **Backend:** Adds `internal/publishing` wired into `internal/httpserver` and `cmd/api`.
- **Frontend:** Completes public routes under `web/src/app/` and adds `/admin/schedule` + publish controls on `/admin/articles`.
