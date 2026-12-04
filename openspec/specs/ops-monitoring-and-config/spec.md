# ops-monitoring-and-config Specification

## Purpose

Defines administrative operational visibility over background jobs, AI/SERP API spend and budgets, and live editorial guardrail configuration.

## Requirements

### Requirement: Background job inspection and safe retry
Administrators SHALL be able to list recent River background jobs (ID, kind, state, attempts, last error, timestamps) via `GET /api/admin/ops/jobs` and safely retry failed or discarded jobs via `POST /api/admin/ops/jobs/{id}/retry`.

#### Scenario: Admin lists recent background jobs
- **WHEN** an authenticated administrator requests `GET /api/admin/ops/jobs`
- **THEN** the API responds with HTTP `200` and returns recent River job records without exposing sensitive credentials

### Requirement: Token usage, API cost tracking, and guardrail configuration
Administrators SHALL be able to inspect daily and cumulative AI and SERP spend, token counts, active budget caps, and recent spend logs via `GET /api/admin/ops/costs`, and update site guardrails from QueryForge Studio `/admin/settings`.

#### Scenario: Admin inspects spend breakdown against configured budgets
- **WHEN** an authenticated administrator requests `GET /api/admin/ops/costs`
- **THEN** the API returns daily AI spend, daily SERP spend, configured caps, total tokens, and recent spend log entries

### Requirement: Complete editorial and operational UI workflows in QueryForge Studio
QueryForge Studio SHALL provide live Markdown preview, scheduling, version history inspection, and error-report resolution on `/admin/articles`, prompt version and model routing creation on `/admin/costs`, and manual GSC/affiliate metrics entry on `/admin/clusters`.

#### Scenario: Admin submits GSC and affiliate metrics from Studio UI
- **WHEN** an authenticated administrator submits daily metrics for a published article via `/admin/clusters`
- **THEN** the backend stores the metric row and refreshes the cluster performance table with updated Day 60 / Day 90 evaluation

### Requirement: QueryForge Studio Handoff Queue and per-step LLM mode configuration
QueryForge Studio SHALL provide a `/admin/handoff` workspace listing pending and recent handoff jobs grouped by pipeline step (`query_mapping`, `scoring_classifiers`, `research`, `draft`, `qa`), supporting batch creation, one-click Copy prompt pack, Download `.md`, and Paste result with inline validation error display. Administrators SHALL be able to toggle each step between `handoff` (default) and `api` (optional) from QueryForge Studio.

#### Scenario: Admin downloads a prompt pack as Markdown
- **WHEN** an authenticated administrator requests `GET /api/admin/handoff/jobs/{id}/download`
- **THEN** the API responds with HTTP `200`, `Content-Type: text/markdown; charset=utf-8`, `Content-Disposition: attachment`, and the self-contained prompt pack containing the embedded `job_id`

### Requirement: Always-up-to-date in-admin daily operations guide with CI drift enforcement
QueryForge Studio SHALL serve a `force-dynamic` daily guide at `/admin/guide` displaying live queue counts, site guardrails, per-step AI modes, CLI readiness, and an auto-synced screen directory driven by `web/src/lib/admin-guide-data.ts`. `npm run lint` and CI SHALL run `web/scripts/check-admin-guide.mjs` and fail if any protected `/admin` route is missing from or stale in `ADMIN_NAV_GROUPS`.

#### Scenario: Adding a new protected admin page without updating guide data fails lint
- **WHEN** a new `page.tsx` is added under `web/src/app/admin/(protected)/` without registering its route, label, and purpose in `ADMIN_NAV_GROUPS`
- **THEN** `node scripts/check-admin-guide.mjs` exits non-zero and blocks CI

### Requirement: In-admin AI CLI login and Loop & Prompt Studio without SSH
QueryForge Studio SHALL provide `/admin/cli` showing installed/authenticated status for built-in and custom CLIs, browser PTY login (`POST /api/admin/cli/providers/{id}/auth/start`) with extracted OAuth URLs, copyable Device Codes, and code-input submission without exposing a raw shell, masked token/JSON persistence in `CLI_HOME`, synced `SKILL.md` visibility, auto-run CLI settings, and live E2E Loop & Prompt configuration.

#### Scenario: Admin starts Device/OAuth login from browser without SSH
- **WHEN** an authenticated administrator clicks interactive login for an installed CLI provider at `/admin/cli`
- **THEN** the API spawns only that provider's allowlisted login command in an isolated PTY, returns extracted OAuth URLs and Device Codes via `GET /api/admin/cli/auth-sessions/{sessionId}`, and persists resulting credentials in `CLI_HOME` upon exit `0`
