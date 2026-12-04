# Spec Delta

## ADDED Requirements

### Requirement: Dual-mode LLM execution with zero-API-key handoff default
The LLM layer SHALL support two execution modes configurable independently per pipeline step (`query_mapping`, `scoring_classifiers`, `research`, `draft`, `qa`):
- `"handoff"` (DEFAULT for all steps): generates a self-contained Markdown Prompt Pack containing an embedded `job_id`, instructions, exact required output schema, SSRF-safely fetched official source excerpts with URLs, article template, and QA checklist without calling any LLM API.
- `"api"` (OPTIONAL, OFF by default): invokes Anthropic, OpenAI, or Google Gemini APIs only when explicitly enabled for that step AND the provider's API key is configured, enforcing `per_job_ai_budget_usd` and `daily_ai_budget_usd`.

The system SHALL NOT automate consumer subscription chat products (no headless or scheduled invocation of personal chat CLIs, no browser cookies or session tokens, and no scraping of chat web UIs).

#### Scenario: System operates without any LLM API key configured
- **WHEN** `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, and `GEMINI_API_KEY` are all unset and an administrator triggers research or drafting for an approved topic in default `handoff` mode
- **THEN** the system creates a pending `llm_handoff_jobs` record containing a complete Markdown Prompt Pack with embedded `job_id` and fetched official source URLs/excerpts without making any outbound LLM API request

#### Scenario: API mode fails cleanly when provider key is missing
- **WHEN** a step is switched to `"api"` mode for a provider whose API key is not configured
- **THEN** the system refuses the API execution with an actionable configuration error rather than silently invoking consumer tools or crashing

### Requirement: Strict import validation for handoff prompt pack results
When an administrator pastes or submits a handoff result to `POST /api/admin/handoff/jobs/{id}/import`, the system SHALL validate:
1. Exact output format: JSON for `query_mapping`, `scoring_classifiers`, `research`, and `qa`; Markdown with YAML front-matter and a `## Claims-to-Sources` table for `draft`.
2. Exact `job_id` match against the target handoff job.
3. For `research` and `draft`, every cited URL MUST exist in the job's allowed/fetched source URL list (zero fabricated URLs).

Valid results SHALL be persisted into the corresponding pipeline tables and mark the handoff job `imported`; invalid results SHALL return HTTP `422` with clear validation error messages without mutating target records.

#### Scenario: Draft handoff import rejects mismatched job_id or fabricated URL
- **WHEN** an administrator submits a draft Markdown result whose front-matter `job_id` does not match the job or whose `## Claims-to-Sources` table cites a URL not present in the job's research sources
- **THEN** the API returns HTTP `422` listing the exact validation errors and leaves the handoff job `pending`

#### Scenario: Valid draft handoff import creates article in human review queue
- **WHEN** an administrator submits a valid draft Markdown document with matching `job_id`, required front-matter fields, and a `## Claims-to-Sources` table citing only verified research source URLs
- **THEN** the system runs deterministic QA, creates or updates the article in `reviewing` (or `needs_revision` if deterministic QA flags issues), marks the handoff job `imported`, and routes the article into the normal human fact-check queue
