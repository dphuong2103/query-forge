# Design

## Context

Builds directly on `foundation-platform` (`sites`, `site_settings`, `clusters`, `admin_auth`, River worker, Next.js Studio shell). Implements Pipeline Steps 1–5 from the revised operational blueprint and resolves every Stitch UI audit finding on `QueryForge Studio — Chủ đề & Cơ hội SEO`.

## Goals / Non-Goals

**Goals:**
- Clean pluggable `SourceAdapter` interface so external APIs (Stack Exchange, GitHub, DataForSEO, YouTube) work with real credentials when configured and deterministic mocks in tests/local dev without paid API calls.
- Fail-closed YMYL blocking at Step 2 before calling DataForSEO.
- Exact 6-factor 0-100 scoring model persisted with structured JSON evidence, measured vs AI provenance, confidence, and `missing_data`.
- Full `/admin/sources` and `/admin/topics` QueryForge Studio UI matching Stitch layout + all audit fixes.

**Non-Goals:**
- AI research fetching, article drafting, and QA loop (Change 3: `research-draft-and-qa`).
- Publishing and public blog article rendering (Change 4: `publishing-and-public-blog`).

## Decisions

### 1. Schema (`migrations/00002_discovery_scoring.sql`)
- `sources`: `id`, `site_id`, `platform` (`manual | dataforseo_vn | stackexchange | github | youtube | reddit`), `name`, `is_enabled`, `requires_commercial_license`, `commercial_license_confirmed`, `license_note`, `config_json` (`jsonb`), `rate_limit_rpm`, `last_collected_at`, `created_at`, `updated_at`.
- `raw_items`: `id`, `site_id`, `source_id`, `external_id`, `source_url`, `title`, `excerpt_sanitized`, `language`, `engagement_json` (`jsonb`), `license_tag`, `expires_at` (`timestamptz`, set to `+30d` for YouTube), `collected_at`, `UNIQUE(source_id, external_id)`.
- `serp_cache`: `id`, `site_id`, `canonical_query`, `location_code` (`2704`), `language_code` (`vi`), `results_json` (`jsonb`), `has_ai_overview` (`bool`), `monthly_volume` (`int`, nullable), `in_autocomplete` (`bool`), `in_paa` (`bool`), `provider`, `fetched_at`, `expires_at`, `UNIQUE(site_id, canonical_query, location_code, language_code)`.
- `topics`: `id`, `site_id`, `cluster_id` (FK -> `clusters`), `primary_raw_item_id` (nullable FK -> `raw_items`), `merged_into_topic_id` (nullable FK -> `topics`), `original_question`, `canonical_query_vi`, `normalized_query_key`, `search_intent` (`troubleshooting | configuration | how_to | comparison`), `status` (`discovered | analyzed | approved | rejected | merged`), `reject_reason`, `monetization_note`, `monetization_override_score` (`int`, nullable), `approved_by`, `approved_at`, `created_at`, `updated_at`.
- `topic_sources`: `topic_id`, `raw_item_id`, `PRIMARY KEY(topic_id, raw_item_id)` — preserves supporting source links across merges.
- `seo_analyses`: `id`, `topic_id` (unique), `gates_passed` (`bool`), `gates_json` (`jsonb` storing all 5 gate pass/fail results + reasons), `total_score` (`int`), `confidence` (`high | medium | low`), `routing_bucket` (`priority_approval | cluster_backlog | auto_reject`), `breakdown_json` (`jsonb` with all 6 factors, measured/AI split, provenance labels), `missing_data` (`text[]`), `serp_snapshot_json` (`jsonb`, up to Top 10 results with matched incumbent/EN/stale tags), `official_source_url`, `serp_cost_usd` (`double precision`), `analyzed_at`.
- `api_spend_logs`: `id`, `site_id`, `category` (`serp | ai`), `provider`, `operation`, `cost_usd`, `tokens_in`, `tokens_out`, `ref_id`, `created_at` — used for daily SERP budget enforcement now and AI budget enforcement in Change 3.

### 2. Fail-Closed Gate & Scoring Pipeline (`internal/scoring`)
1. Normalize VN query (`normalized_query_key`) + infer intent + classify YMYL (deterministic VN+EN keyword/entity rules covering tax/thuế, medical/bệnh/thuốc, legal/luật/hợp đồng, investing/chứng khoán/crypto/vay vốn, visa/nhập cư).
2. If YMYL fails -> immediately persist `seo_analyses` with `gates_passed=false`, `total_score=0`, `serp_cost_usd=0`, mark topic `rejected` with reason `"YMYL auto-block"`, **skip DataForSEO SERP lookup completely**.
3. Otherwise check `serp_cache`; on cache miss, check `api_spend_logs` daily sum vs `site_settings.daily_serp_budget_usd` before invoking `SERPProvider` (DataForSEO HTTP client when `DATAFORSEO_LOGIN`/`DATAFORSEO_PASSWORD` are set, or deterministic local heuristic/mock provider clearly labeled `demo_mock` when unconfigured so local testing works safely).
4. Evaluate remaining 4 gates (official doc URL match, no hands-on testing intent, `< 40%` VN top-10 SERP URL Jaccard overlap against other non-rejected topics in same site, multi-step depth) and compute the exact 6-factor 0-100 score using `cluster.incumbent_domains`.

### 3. Studio UI (`/admin/sources` & `/admin/topics`)
- `/admin/sources`: Manage adapters (toggle active, show Reddit commercial-license block), trigger collection, submit manual question + optional URL + cluster (immediately runs or enqueues analysis).
- `/admin/topics`: Matches Stitch's split workspace (65% table / 35% inspector) + pipeline funnel strip + all audit fixes: 5-gate Pass/Fail badge strip, all 6 score bars (including Solo Reviewer Effort) with accurate dual `[Đo lường: DataForSEO]` + `[Ước tính AI]` provenance, Top 10 VN SERP snapshot, cluster article count badge, inline edit for canonical VN query / cluster / monetization, `Gộp cụm` merge dialog, and required reason modal/input on `Từ chối`.

## Risks / Trade-offs

- **External API keys absent in dev/CI** -> Mitigation: Clearly labeled `mock` fallback provider for tests and offline demos; real DataForSEO, Stack Exchange, GitHub, and YouTube HTTP clients activate automatically when env credentials are provided and are unit-tested with `httptest.Server`.
- **VN search volume frequently missing for long-tail queries** -> Mitigation: Explicitly cap demand at `12/20`, record `volume_missing`, cap confidence at `medium`, and never synthesize fake volumes.
