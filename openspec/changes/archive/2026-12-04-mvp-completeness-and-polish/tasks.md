# Tasks

## 1. Schema, Multi-Provider AI Router & Prompt Versioning

- [x] 1.1 Write `migrations/00006_tags_and_polish.sql` (`articles.tags text[]` + GIN index), update `sql/queries/` for tags, prompt creation/activation, due scheduled articles, expired raw excerpt purge, and error-report listing/resolution, run `cmd/migrate up` and `sqlc generate`.
- [x] 1.2 Add `AnthropicProvider`, `GeminiProvider`, and `ProviderRouter` in `internal/ai/provider.go` (tested with `httptest.Server`), wire stage-based model routing + `POST /api/admin/prompts` + same-cluster internal link suggestions in `internal/pipeline`, verifying `go test -race ./internal/ai ./internal/pipeline` pass.

## 2. Periodic Workers, ISR Revalidation & Error Report Triage

- [x] 2.1 Add River periodic workers (`publishing.process_scheduled` and `discovery.purge_expired_raw`) in `internal/publishing`, `internal/discovery`, and `cmd/worker`, add ISR revalidation webhook call + `web/src/app/api/revalidate/route.ts`, add `GET /api/admin/error-reports` and `PATCH /api/admin/error-reports/{id}` + `GET /api/public/tags/{tag}`, and verify unit/integration tests cover scheduled publish worker, YouTube 30-day purge, and error-report resolution.

## 3. Public Blog & QueryForge Studio UI Upgrades

- [x] 3.1 Add `CodeBlock.tsx` (with Copy button) inside `SafeMarkdown.tsx`, add reading time + tags display on `/[cluster]/[slug]`, and add `/the/[tag]` (`noindex, follow`).
- [x] 3.2 Upgrade `/admin/articles` (Edit/Preview tabs, Schedule picker, Version History, Internal Links, Error Reports triage), `/admin/costs` (Prompt Version & Model Routing creator), and `/admin/clusters` (GSC & Affiliate metrics entry form), verifying `npm run typecheck && npm run lint && npm run build` pass cleanly.

## 4. Docs, Full Verification & Live Server Restart

- [x] 4.1 Update `README.md` with PostgreSQL backup/restore instructions and align `openspec/config.yaml` with rootless Docker, run full `go test -race -count=1 ./cmd/... ./internal/...` + `make web-build` + live smoke checks, archive `mvp-completeness-and-polish`, and restart `api`, `worker`, and `web` on `127.0.0.1:8080` and `127.0.0.1:8000`.
