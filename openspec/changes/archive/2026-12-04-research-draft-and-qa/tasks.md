# Tasks

## 1. Schema, `sqlc`, and Prompt Version Seed

- [x] 1.1 Write `migrations/00003_research_draft_qa.sql` (`prompt_versions`, `research_reports`, `articles`, `qa_reviews`), add `sql/queries/pipeline.sql`, run `cmd/migrate up` and `sqlc generate`, and update `cmd/seed` to seed active v1 prompts (`research`, `draft`, `qa`), verifying migration up/down/up and idempotent seed pass cleanly.

## 2. SSRF-Safe Fetcher & Provider-Agnostic AI Client

- [x] 2.1 Implement `internal/ai/fetcher.go` (dial-time IP validation blocking loopback/private/link-local/metadata/CGNAT, 512 KB cap, HTML text extraction, untrusted-data framing) and verify unit tests block `127.0.0.1`, `169.254.169.254`, `10.0.0.1`, and `file://` while extracting clean text from an allowed test source.
- [x] 2.2 Implement `internal/ai/provider.go` (provider-agnostic `Client` with OpenAI, Anthropic, Gemini HTTP adapters + deterministic grounded mock provider) and verify unit tests cover structured responses and usage accounting.

## 3. Research, Drafting, Bounded QA & Human Fact-Check Pipeline

- [x] 3.1 Implement `internal/pipeline` (Research stage refusing unapproved topics and persisting claim-to-source reports, Draft stage reusing persisted research, deterministic QA checker enforcing verified citations/scope/no-fake-testing and max 2 auto-revisions, budget cap enforcement against `api_spend_logs`, human edit & mandatory 4-item checklist approval, and River jobs), verifying unit and integration tests cover unapproved-topic `409`, budget-cap blocking, fabricated-citation QA failure, 2-revision cap escalation, and incomplete-checklist `400` vs complete-checklist `ready_to_publish`.
- [x] 3.2 Wire `/api/admin/topics/{id}/research`, `/api/admin/topics/{id}/draft`, `/api/admin/research`, `/api/admin/articles`, `/api/admin/articles/{id}`, `/api/admin/articles/{id}/qa`, `/api/admin/articles/{id}/approve`, and `/api/admin/prompts` into `internal/httpserver`, `cmd/api`, and `cmd/worker`, verifying integration tests pass with `go test -race ./cmd/... ./internal/...`.

## 4. QueryForge Studio UI (`/admin/research`, `/admin/articles`, and `/admin/topics` Trigger)

- [x] 4.1 Build `/admin/research` ("Báo cáo nghiên cứu"), `/admin/articles` ("Bài viết & Duyệt" side-by-side Markdown editor, tabbed QA Findings & Claim-to-Source Citations, reviewer minutes input, and mandatory 4-item Human Fact-Check checklist gate), and wire "Bắt đầu AI Research" on `/admin/topics`, verifying `npm run typecheck && npm run lint && npm run build` succeed cleanly.
