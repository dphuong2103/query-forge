# Tasks

## 1. Publishing Schema, `sqlc`, and Safe Publishing Service

- [x] 1.1 Write `migrations/00004_publishing.sql` (`article_versions`, `publish_events`, `error_reports`), add `sql/queries/publishing.sql`, run `cmd/migrate up` and `sqlc generate`, verifying migration up/down/up succeeds cleanly.
- [x] 1.2 Implement `internal/publishing` (transactional idempotent publish, daily publish cap enforcement, schedule, unpublish, atomic cluster `published_article_count` updates, public published-only read endpoints, sitemap feed, and reader error-report endpoint), wire into `internal/httpserver` and `cmd/api`, and verify integration tests cover unapproved `409`, idempotent retry, daily cap `429`, unpublish hiding from public/sitemap, and reader error report `201`.

## 2. Public "Lời Giải" Editorial Website & Technical SEO

- [x] 2.1 Build safe React Markdown renderer (`SafeMarkdown.tsx`), updated Homepage (`/`), Article Detail (`/[cluster]/[slug]` with Direct Answer, Scope & Limitations, References, Affiliate Disclosure, linked Reviewer bio + version history, JSON-LD `Article` + `BreadcrumbList`, and inline `"Báo lỗi nội dung"` form), Cluster Hub (`/[cluster]` with `noindex` when `< 5`), Search (`/tim-kiem` with `noindex`), Trust pages (`/gioi-thieu`, `/chinh-sach-bien-tap`, `/cong-khai-tiep-thi`, `/chinh-sach-bao-mat`, `/lien-he`), `sitemap.ts`, `robots.ts`, `rss.xml`, and `not-found.tsx`.
- [x] 2.2 Add Publish / Schedule / Unpublish controls to `/admin/articles` and build `/admin/schedule` ("Lịch xuất bản") in QueryForge Studio, verifying `go test -race ./cmd/... ./internal/...` and `cd web && npm run typecheck && npm run lint && npm run build` pass cleanly.
