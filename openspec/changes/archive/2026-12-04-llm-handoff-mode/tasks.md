# Tasks

## 1. Schema, SQLC & Step Mode Config

- [x] 1.1 Write `migrations/00007_llm_handoff_mode.sql` (`site_settings.llm_step_modes_json`, extended `prompt_versions.stage` & `qa_reviews.reviewer_type`, `llm_handoff_jobs` & `llm_handoff_job_items`), update `sql/queries/sites.sql`, `sql/queries/pipeline.sql`, and add `sql/queries/handoff.sql`, run `cmd/migrate up` and `sqlc generate`.
- [x] 1.2 Update `internal/site` settings API to read/update `llm_step_modes_json` (validating steps & `handoff|api` modes, defaulting all 5 steps to `handoff`), and update `internal/ai/providers_extra.go` + `internal/pipeline/service.go` so `api` mode requires explicit opt-in + configured provider key while `handoff` is the default.

## 2. Handoff Prompt Pack Generator, Strict Validator & Admin APIs

- [x] 2.1 Implement `internal/handoff` package: Markdown prompt pack builders for all 5 steps (`query_mapping`, `scoring_classifiers`, `research`, `draft`, `qa`) supporting batch size up to 20 for `query_mapping` and `scoring_classifiers`, SSRF-safe official source excerpt fetching for `research`, YAML front-matter + `## Claims-to-Sources` Markdown parser/validator for `draft`, JSON validators for the other 4 steps, strict `job_id` + `allowed_source_urls` enforcement, `[AI Est]` provenance preservation on scoring imports, and deterministic QA routing for imported drafts.
- [x] 2.2 Wire handoff HTTP handlers in `internal/httpserver/server.go`: `GET /api/admin/handoff/jobs`, `POST /api/admin/handoff/jobs` (single or batch), `GET /api/admin/handoff/jobs/{id}`, `GET /api/admin/handoff/jobs/{id}/download`, `POST /api/admin/handoff/jobs/{id}/import`, `POST /api/admin/handoff/jobs/{id}/cancel`, and update `HandleRunResearch` / `HandleRunDraft` to respect per-step `handoff` vs `api` mode (creating a handoff job automatically when step mode is `handoff`).
- [x] 2.3 Write unit + integration tests in `internal/handoff/service_test.go` covering zero-API-key operation, batch `query_mapping` & `scoring_classifiers` with `[AI Est]` preservation, `research` & `draft` YAML+Claims-to-Sources import, HTTP `422` rejection on wrong `job_id` / fabricated URL / bad schema, and `qa` handoff import keeping the 4-item human checklist mandatory.

## 3. QueryForge Studio Handoff UX & Docs

- [x] 3.1 Add `/admin/handoff` page (`web/src/app/admin/(protected)/handoff/page.tsx` + `web/src/components/HandoffClient.tsx`) and sidebar link in `StudioSidebar.tsx`: pending queue grouped by step, batch creator (up to 20 items), Copy Prompt Pack button, Download `.md` button, Paste Result box with fixed-format hint and inline validation errors, and explicit non-automation compliance banner.
- [x] 3.2 Add per-step `handoff` / `api` mode toggles in `/admin/costs` (and `/admin/settings`), add quick `"Tạo Prompt Pack (Handoff)"` buttons on `/admin/topics`, `/admin/research`, and `/admin/articles`, update `ai-content-engine-prompt.md` + `README.md` + `.env.example`, run full Go + Next.js verification, sync & archive `llm-handoff-mode`, and restart live servers.
