# Proposal: LLM Handoff Mode (Zero-API-Key Default)

## Why

Requiring paid LLM API keys (Anthropic / OpenAI / Gemini) to run QueryForge adds friction and recurring token costs for a solo operator or small editorial team who already use consumer chat apps (Claude, ChatGPT, Gemini) or interactive developer tools (Claude Code, Codex). Switching the LLM layer to a **handoff-first architecture** lets the entire system run with **zero LLM API keys**, while keeping optional direct API adapters available per step when explicitly enabled and funded.

## What Changes

1. **Per-step LLM execution mode (`handoff` default, `api` optional):**
   - Configure execution mode independently for all 5 LLM-assisted steps: `query_mapping`, `scoring_classifiers`, `research`, `draft`, and `qa` in `site_settings.llm_step_modes_json` (all default to `"handoff"`).
   - `"handoff"` mode never calls external LLM APIs; instead it generates a self-contained, batch-friendly Markdown **Prompt Pack** with an embedded `job_id`, schema, SSRF-safely fetched official source excerpts + URLs, article template, and QA checklist.
   - `"api"` mode is OFF by default and only executes when explicitly selected for a step and a corresponding provider API key is configured, subject to `per_job_ai_budget_usd` and `daily_ai_budget_usd`.
   - Strict policy: never automate consumer subscription chat products (no headless CLI cron invocation, no browser cookies/session tokens, no web UI scraping). Subscription use is strictly human-triggered copy/download + paste-back.
2. **Handoff Data Model & Validation Engine:**
   - Add `migrations/00007_llm_handoff_mode.sql` adding `site_settings.llm_step_modes_json`, extending `prompt_versions.stage` to include `query_mapping` and `scoring_classifiers`, extending `qa_reviews.reviewer_type` to include `handoff_ai`, and adding `llm_handoff_jobs` + `llm_handoff_job_items` tables.
   - Strict server-side validation on import: schema validation (JSON for `query_mapping`, `scoring_classifiers`, `research`, `qa`; Markdown with YAML front-matter + `## Claims-to-Sources` table for `draft`), exact `job_id` match, and source URL allowlist check (every cited URL must exist in the job's fetched/allowed official research sources). Invalid payloads are rejected with clear error details.
   - Imported scoring estimates explicitly retain `[AI Est]` provenance (`ai_est`). Imported drafts run deterministic QA and enter the normal human editorial review queue (4-item human checklist still mandatory before publishing).
   - Non-LLM integrations remain unchanged (Stack Exchange API, GitHub token, GSC, DataForSEO with daily budget cap).
3. **QueryForge Studio Handoff Queue & Controls:**
   - New `/admin/handoff` screen showing pending handoff jobs grouped by step (`query_mapping`, `scoring_classifiers`, `research`, `draft`, `qa`), batch pack creation (up to 20 topics in one `query_mapping` or `scoring_classifiers` prompt pack), **Copy prompt pack**, **Download `.md`**, and **Paste result** with validation feedback.
   - Per-step `handoff` / `api` mode switcher in `/admin/costs` (and `/admin/settings`), plus quick handoff creation triggers from `/admin/topics`, `/admin/research`, and `/admin/articles`.

## Capabilities

### Modified Capabilities
- `ai-research-and-drafting`: Add `handoff` (default) vs `api` (optional) execution modes, self-contained prompt pack generation, strict import validation (`job_id`, schema, source URL allowlist, YAML front-matter + Claims-to-Sources table for drafts), and strict anti-automation compliance for consumer subscriptions.
- `topic-scoring-and-filtering`: Support batch handoff prompt packs (up to N topics per pack) for `query_mapping` and `scoring_classifiers`, preserving `[AI Est]` provenance on imported estimates.
- `editorial-qa-workflow`: Route validated handoff drafts through deterministic QA into the standard human fact-check queue, and support handoff QA review imports (`reviewer_type = 'handoff_ai'`).
- `ops-monitoring-and-config`: Persist per-step LLM mode settings (`llm_step_modes_json`), expose Handoff Queue management in QueryForge Studio (`/admin/handoff`), and enforce that `api` mode requires explicit opt-in + configured provider key.
