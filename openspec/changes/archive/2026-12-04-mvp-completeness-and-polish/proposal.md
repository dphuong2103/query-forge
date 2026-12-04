# Proposal

## Why

The core 5-stage MVP is running end-to-end, but several remaining requirements from the full MVP specification still need completion before the system is truly production-ready for the 90-day pilot: Anthropic & Gemini provider adapters with per-stage model routing and prompt creation UI, automated River periodic workers (scheduled publishing, YouTube 30-day raw-text purge), Next.js on-demand ISR revalidation, public tag pages & copyable code blocks & reading time, admin live article preview / scheduling / version history / error-report triage / metrics ingestion UI, and PostgreSQL backup/operations documentation.

## What Changes

- Extend `internal/ai/provider.go` with Anthropic Messages API and Google Gemini API HTTP adapters plus a `Router` that resolves per-stage `model_provider` and `model_name` from active `prompt_versions` (falling back to the grounded mock when provider API keys are unset), and add `POST /api/admin/prompts` so administrators can create and activate new prompt versions per stage.
- Add River periodic background workers in `cmd/worker`: scheduled article publisher (publishing due `scheduled` articles while honoring `daily_publish_cap` and complete human checklists) and YouTube 30-day raw-excerpt purge (`expires_at <= now()`).
- Add Next.js on-demand ISR revalidation endpoint (`/api/revalidate`, secret-authenticated) triggered from `internal/publishing` on publish/unpublish, plus internal-link suggestions from same-cluster published articles during drafting.
- Add article tags support (`migrations/00006_tags_and_polish.sql`), public tag pages (`/the/[tag]`, `noindex` when thin), copyable code blocks (`CodeBlock.tsx`), and estimated reading time on public articles.
- Upgrade QueryForge Studio UI:
  - `/admin/articles`: live rendered Preview tab (`SafeMarkdown`), Schedule date/time picker, immutable Version History viewer, internal link suggestions, and open Reader Error Reports triage (`PATCH /api/admin/error-reports/{id}`).
  - `/admin/costs`: Prompt Version & AI Model Routing editor (`mock` / `openai` / `anthropic` / `gemini`).
  - `/admin/clusters`: manual GSC & Affiliate daily metrics entry form wired to `POST /api/admin/analytics/metrics` so operators can record real numbers and inspect Day 60 / Day 90 decisions live.
- Add PostgreSQL backup/restore guidance in `README.md` and align `openspec/config.yaml` with rootless Docker.

## Capabilities

### New Capabilities
<!-- None -->

### Modified Capabilities
- `ai-research-and-drafting`: Add Anthropic and Gemini provider adapters, per-stage provider/model routing from active `prompt_versions`, prompt version creation/activation API, and same-cluster internal link suggestions.
- `safe-publishing`: Add River periodic scheduled-article publishing worker, YouTube 30-day expired-excerpt purge worker, Next.js on-demand ISR revalidation webhook, and admin error-report triage API.
- `public-editorial-blog`: Add copyable code blocks, reading time metadata, and tag listing pages (`/the/[tag]`).
- `ops-monitoring-and-config`: Add admin UIs for prompt/model management, live article preview/scheduling/version history, error-report resolution, and GSC/affiliate metrics entry.

## Impact

- **Database:** Adds `migrations/00006_tags_and_polish.sql` (`articles.tags text[]`).
- **Backend & Worker:** Extends `internal/ai`, `internal/pipeline`, `internal/publishing`, `internal/analytics`, `internal/httpserver`, and `cmd/worker`.
- **Frontend:** Adds `/the/[tag]`, `/api/revalidate`, `CodeBlock.tsx`, and upgrades `/admin/articles`, `/admin/costs`, and `/admin/clusters`.
