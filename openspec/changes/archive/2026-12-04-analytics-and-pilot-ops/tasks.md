# Tasks

## 1. Analytics Schema, Decision Engine & Ops APIs

- [x] 1.1 Write `migrations/00005_analytics_ops.sql` (`article_daily_metrics`), add `sql/queries/analytics.sql`, run `cmd/migrate up` and `sqlc generate`, verifying migration up/down/up succeeds cleanly.
- [x] 1.2 Implement `internal/analytics` (Day 60 leading-indicator-only `SCALE`/`WATCH` and Day 90 `SCALE`/`WATCH`/`KILL` evaluator, per-cluster rollup handler `/api/admin/analytics/clusters`, metrics ingestion `/api/admin/analytics/metrics`, River job inspector/retry `/api/admin/ops/jobs`, and cost breakdown `/api/admin/ops/costs`), wire into `internal/httpserver` and `cmd/api`, and verify unit and integration tests cover Day 60 no-KILL invariant, Day 90 KILL/SCALE rules, job listing, and cost breakdown.

## 2. QueryForge Studio Ops & Analytics UI (`/admin/clusters`, `/admin/jobs`, `/admin/costs`, `/admin/settings`)

- [x] 2.1 Build `/admin/clusters` ("Hiệu quả theo cụm" with Day 60 vs Day 90 toggle, leading-indicator Day 60 rules with no KILL, Day 90 KILL `consolidate/noindex` guidance, indexation %, impressions/article, WoW growth %, `% Top 10`, affiliate CTR, review min/article, cost/article, `[Google Search Console]` + `[Affiliate]` badges, and GSC caveat), `/admin/jobs`, `/admin/costs`, and `/admin/settings`, verifying `npm run typecheck && npm run lint && npm run build` pass cleanly.
- [x] 2.2 Run the full end-to-end verification suite (`go test -race ./cmd/... ./internal/...`, `cd web && npm run typecheck && npm run lint && npm run build`, and a complete live E2E smoke test walking through login -> manual topic -> YMYL block -> approve -> AI research -> Vietnamese draft -> human checklist approval -> idempotent publish -> public article/sitemap/RSS/report-error -> cluster analytics -> unpublish cleanup), stopping all temporary servers cleanly.
