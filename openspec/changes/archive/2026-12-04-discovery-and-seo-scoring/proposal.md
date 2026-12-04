# Proposal

## Why

To validate 100 Vietnamese pilot topics across the 4 target clusters without wasting external SERP/AI budget or approving YMYL/duplicate topics, QueryForge needs a pluggable, ToS-compliant discovery layer, Vietnamese query mapping, fail-closed Pass/Fail filtering, honest 0-100 SEO opportunity scoring with configurable per-cluster incumbents, and an editorial topic approval workspace.

## What Changes

- Add PostgreSQL schema (`migrations/00002_discovery_scoring.sql`) for `sources`, `raw_items`, `serp_cache`, `topics`, `seo_analyses`, and `api_spend_logs`.
- Implement a pluggable source adapter interface (`internal/discovery`) with Manual Input (P0), Stack Exchange API v2.3 (P1), DataForSEO VN Autocomplete/PAA/SERP (P1), GitHub Issues API (P2), and YouTube Data API v3 (P2, stripping PII and enforcing 30-day raw-text purge), while gating Reddit OFF (`requires_commercial_license`) and prohibiting unauthorized scrapers.
- Implement Vietnamese query mapping, deduplication (normalized query match + `< 40%` VN SERP URL Jaccard overlap), the 5 hard Pass/Fail gates (running fail-closed YMYL auto-block before spending DataForSEO SERP calls), and the 0-100 weighted priority scorer with separate `[Measured]` vs `[AI Est]` provenance, `missing_data` flags, and per-cluster configurable incumbent domains.
- Register durable River background jobs (`discovery.collect`, `discovery.analyze_topic`) with idempotency, SERP response caching, and daily SERP budget enforcement, plus deterministic mock providers for tests and local demos.
- Build QueryForge Studio `/admin/sources` and `/admin/topics` ("Chủ đề & Cơ hội SEO") incorporating every Stitch audit fix: 5-gate Pass/Fail strip, Solo Reviewer Effort bar, dual measured+AI provenance on VN SERP Gap, cluster article count badges, editable canonical VN query, merge action, and required reject reason.

## Capabilities

### New Capabilities
- `source-collection`: Pluggable, ToS-compliant question source registry, manual topic submission, incremental collection jobs with `(source_id, external_id)` idempotency, PII stripping, license metadata tracking, and commercial-license gating for restricted platforms.
- `topic-scoring-and-filtering`: Vietnamese query normalization, fail-closed 5-gate Pass/Fail filtering (YMYL auto-block before SERP spend), cached DataForSEO VN SERP checks, 0-100 weighted SEO opportunity scoring with honest `[Measured]` vs `[AI Est]` provenance and per-cluster configurable incumbents, and human topic approval/edit/merge/reject workflow.

### Modified Capabilities
<!-- None -->

## Impact

- **Database:** Adds `migrations/00002_discovery_scoring.sql` and corresponding `sqlc` queries.
- **Backend & Worker:** Adds `internal/discovery` and `internal/scoring`, River jobs wired into `cmd/worker`, and admin HTTP routes under `/api/admin/sources` and `/api/admin/topics`.
- **Frontend:** Adds `/admin/sources` and `/admin/topics` inside QueryForge Studio (`web/`).
