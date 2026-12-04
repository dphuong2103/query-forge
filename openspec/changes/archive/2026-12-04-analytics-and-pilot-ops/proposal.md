# Proposal

## Why

To run the 90-day Vietnamese pilot cleanly, the operator needs per-cluster performance visibility combining Google Search Console, affiliate tracking, and internal unit-economics data under the exact Day 60 (leading-indicators-only `SCALE`/`WATCH`) and Day 90 (`SCALE`/`WATCH`/`KILL`) rules, plus operational dashboards to monitor/retry River jobs, track AI/SERP costs, and tune guardrails safely.

## What Changes

- Add PostgreSQL schema (`migrations/00005_analytics_ops.sql`) for `article_daily_metrics` storing GSC impressions/clicks/position/indexation and affiliate clicks/conversions/revenue per article per day with explicit data provenance.
- Implement `internal/analytics` computing per-cluster rollups with eligible-article age filtering (`>= 21 days` at Day 60, `>= 30 days` at Day 90), Day 60 leading-indicator-only `SCALE`/`WATCH` evaluation (forbidding `KILL` before Day 90), Day 90 `SCALE`/`WATCH`/`KILL` evaluation, River job inspection & safe retry endpoints, and AI/SERP spend rollups.
- Build the remaining QueryForge Studio operational screens:
  - `/admin/clusters` ("Hiệu quả theo cụm" implementing all Stitch audit fixes: Day 60 vs Day 90 views, indexation %, impressions/article, WoW growth %, `% Top 10`, affiliate CTR, review min/article, cost/article, `[GSC]` + `[Affiliate]` source badges, GSC sampling caveat).
  - `/admin/jobs` ("Hàng đợi Jobs" inspecting River jobs with safe retry).
  - `/admin/costs` ("AI & Chi phí" tracking spend, tokens, budgets, and prompt versions).
  - `/admin/settings` ("Cấu hình" editing site guardrails including `auto_publish`, `daily_publish_cap`, hub depth, and budgets).

## Capabilities

### New Capabilities
- `cluster-pilot-analytics`: Per-cluster GSC, affiliate, and operational unit-economics aggregation with eligible-article age filters, Day 60 leading-indicator-only `SCALE`/`WATCH` decisions, Day 90 `SCALE`/`WATCH`/`KILL` decisions, and honest data-source attribution.
- `ops-monitoring-and-config`: River job queue visibility and safe retry controls, AI/SERP token and USD spend monitoring against daily budgets, and live administrative configuration of editorial guardrails.

### Modified Capabilities
<!-- None -->

## Impact

- **Database:** Adds `migrations/00005_analytics_ops.sql` and `sql/queries/analytics.sql`.
- **Backend:** Adds `internal/analytics` wired into `internal/httpserver` and `cmd/api`.
- **Frontend:** Completes `/admin/clusters`, `/admin/jobs`, `/admin/costs`, and `/admin/settings` so every sidebar link in QueryForge Studio is live and functional.
