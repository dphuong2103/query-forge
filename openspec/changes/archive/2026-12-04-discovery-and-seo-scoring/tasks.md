# Tasks

## 1. Discovery & Scoring Schema, `sqlc`, and Seed Defaults

- [x] 1.1 Write `migrations/00002_discovery_scoring.sql` (`sources`, `raw_items`, `topic_sources`, `serp_cache`, `topics`, `seo_analyses`, `api_spend_logs`), add `sql/queries/discovery.sql`, run `cmd/migrate up` and `sqlc generate`, and update `cmd/seed` to idempotently seed default source rows (Manual, DataForSEO VN, Stack Exchange API, GitHub API, YouTube API, and Reddit disabled with `requires_commercial_license=true`), verifying migration up/down/up and idempotent seed pass cleanly.

## 2. Pluggable Source Adapters & Collection Jobs

- [x] 2.1 Implement `internal/discovery` (`Adapter` interface + HTTP adapters for Stack Exchange API v2.3, GitHub Issues API, DataForSEO VN Autocomplete/PAA, YouTube Data API v3 with PII stripping and 30-day `expires_at`, and Reddit commercial-license guard), verifying `httptest.Server` unit tests cover each adapter, PII stripping, and Reddit license blocking.
- [x] 2.2 Implement idempotent collection ingestion, manual question submission, and River `discovery.collect` worker job, verifying integration tests confirm `(source_id, external_id)` deduplication and job execution.

## 3. Pass/Fail Gates, Cached VN SERP Check & 0-100 Scorer

- [x] 3.1 Implement `internal/scoring` (Vietnamese query normalization, fail-closed YMYL detector, 5 Pass/Fail gates including `< 40%` SERP Jaccard duplicate check, DataForSEO SERP client + 14-day Postgres cache + daily budget gate + test mock, and 6-factor 0-100 scorer using per-cluster `incumbent_domains` and `volume_missing` cap), verifying unit and integration tests cover YMYL zero-SERP-spend auto-reject, cluster-specific incumbent scoring, missing-volume capping, and cache reuse.
- [x] 3.2 Register River `discovery.analyze_topic` job and implement admin HTTP handlers (`/api/admin/sources`, `/api/admin/sources/manual`, `/api/admin/sources/{id}/collect`, `/api/admin/topics`, `/api/admin/topics/{id}`, `/api/admin/topics/{id}/analyze`, `/api/admin/topics/{id}/approve`, `/api/admin/topics/{id}/reject`, `/api/admin/topics/{id}/merge`, `/api/admin/pipeline/funnel`), verifying integration tests cover reject-without-reason `400`, YMYL approve `409`, merge source preservation, and funnel counts.

## 4. QueryForge Studio UI (`/admin/sources` & `/admin/topics`)

- [x] 4.1 Build `/admin/sources` (adapter table with Reddit commercial-license notice, manual question submission form, and collection trigger) and `/admin/topics` ("Chủ đề & Cơ hội SEO" split workspace with funnel strip, cluster article count badges, 5-gate Pass/Fail strip, all 6 score bars with dual measured/AI provenance, Top 10 VN SERP snapshot, editable VN query/cluster, merge action, and required reject reason), verifying `npm run typecheck && npm run lint && npm run build` succeed cleanly.
- [x] 4.2 Run full `go test -race ./...` and live smoke verification covering manual submission, YMYL auto-block, scoring inspection, edit, approve, merge, and reject flows.
