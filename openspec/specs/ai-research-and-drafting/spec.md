# ai-research-and-drafting Specification

## Purpose

Defines safe external research fetching, persisted structured research reports, provider-agnostic AI execution with budget caps, and grounded Vietnamese article generation.

## Requirements

### Requirement: SSRF-safe external source fetching with untrusted-data isolation
Outbound HTTP fetches during research SHALL block non-HTTP(S) schemes and private, loopback, link-local, and cloud-metadata IP addresses at connection time, limit response size, and wrap extracted text inside explicit untrusted-data boundaries to prevent prompt injection.

#### Scenario: Loopback or private IP URL is blocked
- **WHEN** the research fetcher is asked to fetch `http://127.0.0.1:8080/secret` or `http://169.254.169.254/latest/meta-data`
- **THEN** the fetcher rejects the URL with an SSRF security error without establishing a network connection

### Requirement: Persisted research reports with claim-to-source mappings before drafting
Before generating an article draft, the system SHALL execute research for an approved topic, persist a structured research report containing verified source URLs, access timestamps, claim-to-source mappings, and unresolved conflicts, and reuse the persisted report when retrying drafting so research API spend is not repeated.

#### Scenario: Research refuses unapproved topic
- **WHEN** an administrator requests research for a topic whose status is not `approved`
- **THEN** the API rejects the request with HTTP `409`

#### Scenario: Retrying draft reuses persisted research report
- **WHEN** an article draft is regenerated for a topic that already has a completed research report
- **THEN** drafting reads the existing persisted research report without re-running external research or charging new research spend

### Requirement: Provider-agnostic AI execution with prompt versioning and strict budget caps
The system SHALL route AI calls through a provider abstraction supporting configurable models per stage and versioned prompts, log token usage and USD cost per call, and refuse new AI calls when daily site AI spend or per-job AI spend reaches configured limits.

#### Scenario: Daily AI budget cap blocks additional generation
- **WHEN** recorded AI spend for the current UTC day equals or exceeds `site_settings.daily_ai_budget_usd`
- **THEN** the research or drafting stage fails cleanly with a budget-exceeded error and does not invoke the AI provider

### Requirement: Grounded Vietnamese article generation with mandatory structural sections
Generated Vietnamese drafts SHALL include SEO title, slug, meta title, meta description, a concise direct answer (`Trả lời nhanh`), an explicit Scope & Limitations note (`Phạm vi & Giới hạn`), structured Markdown steps, FAQs when helpful, and verifiable references referencing only URLs present in the persisted research report.

#### Scenario: Generated draft cites only verified research sources
- **WHEN** an article draft is generated from a persisted research report
- **THEN** every reference URL in the draft belongs to the research report's verified sources and the draft includes non-empty direct-answer and scope-limitations fields

### Requirement: Multi-provider stage routing and prompt version management
The AI provider layer SHALL support OpenAI, Anthropic, Gemini, and offline grounded mock adapters, routing each stage (`research`, `draft`, `qa`) using the active `prompt_versions` record (`model_provider`, `model_name`, `system_prompt`), and SHALL allow authenticated administrators to create and activate new prompt versions via `POST /api/admin/prompts`.

#### Scenario: Creating a new prompt version activates it for that stage
- **WHEN** an authenticated administrator posts a new prompt version for stage `draft` with `model_provider` and `model_name` to `POST /api/admin/prompts`
- **THEN** the system assigns the next sequential version number, marks previous versions for that stage inactive, activates the new version, and returns HTTP `201`

#### Scenario: Draft generation suggests internal links from same-cluster published articles
- **WHEN** an article is drafted for a cluster that already has published articles
- **THEN** the draft populates `internal_links_json` with relevant published articles from the same cluster without fabricating unpublished URLs

### Requirement: Flexible LLM execution modes (CLI runner, manual handoff, and optional direct API)
The LLM layer SHALL support three modes without requiring paid API keys: (1) an in-admin CLI runner invoking allowlisted CLIs (`codex`, `claude`, `gemini`, `opencode`, `copilot`, `aider`, or validated custom binaries via direct argv without shell interpolation) authenticated in `CLI_HOME`; (2) manual Handoff Prompt Packs; and (3) optional direct provider API keys. When `auto_run_cli` is enabled, Research, Draft, and QA SHALL auto-start the authenticated default CLI.

#### Scenario: System operates without any LLM API key configured
- **WHEN** `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, and `GEMINI_API_KEY` are all unset and an administrator triggers research or drafting for an approved topic in default `handoff` mode
- **THEN** the system creates a pending `llm_handoff_jobs` record containing a complete Markdown Prompt Pack with embedded `job_id`, and automatically starts the authenticated default CLI if `auto_run_cli` is enabled (or leaves the job ready for manual copy/paste if no CLI is authenticated)

#### Scenario: API mode fails cleanly when provider key is missing
- **WHEN** a step is switched to `"api"` mode for a provider whose API key is not configured
- **THEN** the system refuses the API execution with an actionable configuration error rather than crashing

### Requirement: Autonomous live web research skill, official source verification, and synced SKILL.md files
The system SHALL sync reusable `SKILL.md` files (`technical-research`, `vi-editorial-draft`) into `$CLI_HOME/.{codex,claude,gemini}/skills/` and enable live web search on supported CLIs. During `research` import, the system SHALL accept AI-discovered primary official URLs, reject invalid/SSRF URLs and forum/social domains (`reddit.com`, `quora.com`, `facebook.com`, `medium.com`, `youtube.com`, etc.), enrich sources via `SafeFetcher`, and enforce them as the draft citation allowlist.

#### Scenario: AI-discovered official sources pass while forum/social URLs are rejected
- **WHEN** a `research` result cites `https://datatracker.ietf.org/doc/html/rfc7208` and `https://support.google.com/a/answer/10684623` in `sources` and `claims`
- **THEN** validation succeeds, both sources are persisted into `research_reports.sources_json`, and a separate submission citing `https://www.reddit.com/...` is rejected with a validation error

### Requirement: Structured insufficient-data escalation protocol
Research, Draft, QA, and Revision prompts SHALL instruct the LLM never to fabricate facts when official sources or context are insufficient, and instead return `"status": "insufficient_data"` (or `"blocked"`) with `"reason"` and `"suggested_action"`. Validators SHALL surface `NeedsAttentionError`, mark the CLI or E2E run `needs_attention`, and display an amber alert in the admin UI.

#### Scenario: AI returns insufficient_data during research or drafting
- **WHEN** an LLM returns JSON containing `"status": "insufficient_data"`, `"reason"`, and `"suggested_action"`
- **THEN** validation returns `NeedsAttentionError`, halts any active E2E pipeline cleanly at `needs_attention`, records the reason, and surfaces an amber alert to the administrator

### Requirement: Configurable 1-click E2E pipeline and in-article AI revision loop
Administrators SHALL be able to configure E2E stage toggles, auto-revise retries, and editable stage prompts (`research_prompt`, `draft_prompt`, `qa_prompt`, `revision_prompt`) via `GET/PATCH /api/admin/cli/loop-config`, and launch a 1-click E2E run via `POST /api/admin/topics/{id}/run-e2e` chaining Approve → Research → Draft → QA (→ optional Auto-Revise) while enforcing YMYL safety and halting cleanly on `insufficient_data`.

#### Scenario: Administrator triggers 1-click E2E loop for a discovered topic
- **WHEN** an administrator clicks E2E run on a non-YMYL `discovered` topic while `auto_approve_topic`, `run_research`, `run_draft`, and `run_qa` are enabled
- **THEN** the system creates an `e2e_runs` record, sequentially approves the topic, runs live web research, drafts the Vietnamese article, runs QA, persists live stage progress/logs, and links directly to `/admin/articles?article={id}` upon completion

### Requirement: Strict import validation for handoff prompt pack results
`POST /api/admin/handoff/jobs/{id}/import` SHALL validate the fixed output format (JSON for `query_mapping`, `scoring_classifiers`, `research`, `qa`; YAML front-matter + Markdown + `## Claims-to-Sources` table for `draft`), exact `job_id` match, and source URL allowlist, rejecting invalid payloads with HTTP `422`.

#### Scenario: Draft handoff import rejects mismatched job_id or fabricated URL
- **WHEN** an administrator submits a draft Markdown result whose front-matter `job_id` does not match the job or whose `## Claims-to-Sources` table cites a URL not present in the job's research sources
- **THEN** the API returns HTTP `422` listing the exact validation errors and leaves the handoff job `pending`

#### Scenario: Valid draft handoff import creates article in human review queue
- **WHEN** an administrator submits a valid draft Markdown document with matching `job_id`, required front-matter fields, and a `## Claims-to-Sources` table citing only verified research source URLs
- **THEN** the system runs deterministic QA, creates or updates the article in `reviewing` (or `needs_revision` if deterministic QA flags issues), marks the handoff job `imported`, and routes the article into the normal human fact-check queue
