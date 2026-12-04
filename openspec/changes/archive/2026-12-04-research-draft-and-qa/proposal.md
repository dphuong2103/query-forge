# Proposal

## Why

Once an administrator approves a vetted topic, QueryForge must research official/primary documentation safely, draft a grounded Vietnamese guide with verifiable claim-to-source citations, verify it through deterministic + bounded automated QA checks, and enforce a mandatory human fact-check checklist before any article becomes eligible to publish.

## What Changes

- Add PostgreSQL schema (`migrations/00003_research_draft_qa.sql`) for `prompt_versions`, `research_reports`, `articles`, and `qa_reviews`, keeping topic, article, and job lifecycles separate and checkpointing research before drafting.
- Implement an SSRF-safe external source fetcher (`internal/ai/fetcher.go`) blocking private/loopback/link-local/metadata IP ranges at dial time, capping response size, stripping scripts, and isolating fetched text inside untrusted-data boundaries against prompt injection.
- Implement a provider-agnostic AI HTTP client (`internal/ai/provider.go`) supporting OpenAI, Anthropic, and Gemini plus a deterministic offline mock provider for tests/local runs, with versioned prompts, token/USD tracking in `api_spend_logs`, and strict daily + per-job AI budget caps.
- Implement the research, Vietnamese article drafting, deterministic + automated QA (capped at 2 auto-revision loops before human escalation), and human fact-check approval pipeline (`internal/pipeline`) with River background jobs (`pipeline.research`, `pipeline.draft_and_qa`) and admin APIs.
- Build QueryForge Studio `/admin/research` ("Báo cáo nghiên cứu") and `/admin/articles` ("Bài viết & Duyệt") with side-by-side citations, QA findings, Markdown editing, reviewer time tracking, and a non-bypassable human fact-check checklist gate.

## Capabilities

### New Capabilities
- `ai-research-and-drafting`: SSRF-safe official-source fetching, persisted structured research reports with claim-to-source mappings, provider-agnostic stage-routed AI execution with prompt versioning and daily/per-job budget caps, and grounded Vietnamese article generation.
- `editorial-qa-workflow`: Deterministic citation/link/structure/no-fake-testing QA checks, bounded automated revision loop (max 2 attempts before human escalation), editorial Markdown editing, and mandatory non-bypassable human fact-check checklist gating `ready_to_publish`.

### Modified Capabilities
<!-- None -->

## Impact

- **Database:** Adds `migrations/00003_research_draft_qa.sql` and `sql/queries/pipeline.sql`.
- **Backend & Worker:** Adds `internal/ai` and `internal/pipeline`, River jobs in `cmd/worker`, and admin HTTP routes under `/api/admin/research` and `/api/admin/articles`.
- **Frontend:** Adds `/admin/research` and `/admin/articles` and wires "Bắt đầu AI Research" on `/admin/topics`.
