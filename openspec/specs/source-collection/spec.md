# source-collection Specification

## Purpose

Defines pluggable, ToS-compliant question discovery across permitted APIs and manual admin input, enforcing idempotent collection, PII minimization, and strict license/commercial-access guardrails.

## Requirements

### Requirement: Permitted source adapter registry with restricted-source gating
The system SHALL register configurable question sources per site supporting manual admin input, DataForSEO VN autocomplete/PAA, Stack Exchange API v2.3, GitHub Issues API, and YouTube Data API v3, while keeping Reddit disabled by default until a commercial license flag is explicitly enabled and prohibiting unauthorized scraping adapters.

#### Scenario: Seeded sources reflect permitted MVP defaults
- **WHEN** an authenticated administrator requests `GET /api/admin/sources`
- **THEN** the response includes the configured adapters with their platform type, active status, rate limits, license notes, and shows Reddit disabled with a commercial-license gate

#### Scenario: Enabling Reddit without commercial license confirmation is blocked
- **WHEN** an administrator attempts to enable an automated Reddit source without setting `commercial_license_confirmed=true`
- **THEN** the API rejects the request with HTTP `400` and keeps the adapter disabled

### Requirement: Manual question submission and idempotent raw item storage
Administrators SHALL be able to submit questions, seed keywords, or reference URLs manually, and all collected items (manual or automated) SHALL be deduplicated by `(source_id, external_id)` while stripping author PII and never copying third-party answer bodies.

#### Scenario: Manual question creates raw item and candidate topic
- **WHEN** an authenticated administrator submits a question and target cluster via `POST /api/admin/sources/manual`
- **THEN** the system persists the raw item metadata and a `discovered` topic record and enqueues analysis without duplicating on repeated submission of the same external key

#### Scenario: YouTube comments drop author PII and set retention expiry
- **WHEN** the YouTube adapter ingests a question extracted from a video comment
- **THEN** author identity fields are stripped and raw excerpt retention expires within 30 days

### Requirement: Asynchronous collection jobs with provider mocks
Triggering collection for an active source SHALL enqueue a durable background job that fetches items incrementally within configured rate limits and works cleanly against mocked HTTP responses in automated tests.

#### Scenario: Admin triggers collection run
- **WHEN** an authenticated administrator posts to `POST /api/admin/sources/{id}/collect`
- **THEN** the API enqueues a durable collection job and returns HTTP `202` with the job identifier

### Requirement: HTML entity normalization during ingestion and external doc fetching
All discovery adapters (`stackexchange`, `github`, `youtube`, `dataforseo_vn`), `Service.IngestItem`, and `ai.SafeFetcher` (`ExtractPlainText`, `extractHTMLTitle`) SHALL decode HTML entities (including `&quot;`, `&amp;`, `&#39;`, `&lt;`, `&gt;`, `&nbsp;`, and double-encoded entities such as `&amp;quot;`) before persisting titles, questions, excerpts, or fetched page text.

#### Scenario: Stack Exchange HTML-encoded title is stored as clean plain text
- **WHEN** the Stack Exchange adapter ingests `"Using &quot;send as&quot; &amp; haven&#39;t fixed"`
- **THEN** the persisted `raw_items.title`, `topics.original_question`, and `topics.canonical_query_vi` store `Using "send as" & haven't fixed` without raw HTML entities
