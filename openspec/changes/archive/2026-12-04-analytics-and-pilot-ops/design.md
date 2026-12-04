# Design

## Context

Completes the final 5th OpenSpec change of the QueryForge MVP roadmap, finishing all QueryForge Studio sidebar routes (`/admin/clusters`, `/admin/jobs`, `/admin/costs`, `/admin/settings`) and resolving every remaining Stitch mismatch on `Hiệu quả theo cụm`.

## Goals / Non-Goals

**Goals:**
- Implement exact Day 60 (leading indicators only, `SCALE`/`WATCH` only) and Day 90 (`SCALE`/`WATCH`/`KILL` with `consolidate/noindex`) cluster decision logic with unit + integration tests.
- Surface all required metrics from Section 5.2 (indexation %, impressions/article, WoW growth %, clicks, CTR, `% Top 20`, `% Top 10`, affiliate outbound CTR, affiliate revenue, avg human review min/article, avg AI+API cost/article) with honest `[Google Search Console]` + `[Affiliate]` provenance and GSC partial-data caveat.
- Give administrators live visibility into River jobs, API/AI costs, and guardrail settings.

**Non-Goals:**
- Live Google OAuth service-account credential flow (prepared via metrics ingestion API & schema; mocked/ingested cleanly for CI and pilot verification).

## Decisions

### 1. Schema (`migrations/00005_analytics_ops.sql`)
- `article_daily_metrics`: stores daily snapshots per `article_id` (`is_indexed`, `impressions`, `clicks`, `avg_position`, `affiliate_outbound_clicks`, `affiliate_conversions`, `affiliate_revenue_usd`, `data_source`, `synced_at`).

### 2. Decision Rules (`internal/analytics/evaluator.go`)
- Pure function `EvaluateCluster(window string, m ClusterMetrics)` tested thoroughly across Day 60 and Day 90 boundary conditions, guaranteeing `KILL` can never occur on `day60` and Day 60 never depends on `pct_top20`/`pct_top10`.

### 3. River Job Inspection (`internal/analytics/service.go`)
- Reads directly from `river_job` (`id, kind, state, attempt, max_attempts, created_at, finalized_at, errors`) and safely schedules a retry on discarded jobs via `UPDATE river_job SET state='available', max_attempts = GREATEST(max_attempts, attempt + 1), scheduled_at = now() WHERE id = $1 AND state = 'discarded'`.
