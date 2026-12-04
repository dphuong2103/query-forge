# Design

## Context

Closes the remaining polish and operational gaps across the 5 already-archived MVP changes so every feature in `ai-content-engine-prompt.md` and the Stitch designs is complete, verified, and ready for hands-on testing.

## Decisions

1. **Multi-Provider AI Router (`internal/ai/provider.go`):**
   - Add `AnthropicProvider` (`https://api.anthropic.com/v1/messages`, `x-api-key`, `anthropic-version: 2023-06-01`) and `GeminiProvider` (`https://generativelanguage.googleapis.com/v1beta/models/{model}:generateContent`).
   - Add `ProviderRouter.ForStage(providerName, modelName)` returning the requested live adapter if its env API key is set, otherwise transparently falling back to `MockGroundedProvider` so local dev and tests never fail when keys are omitted.
2. **River Periodic Jobs (`cmd/worker`):**
   - Register `PeriodicJobs` in River client config:
     - `publishing.process_scheduled` every 1 minute (queries due `scheduled` articles and invokes `publishing.Service.PublishArticle`).
     - `discovery.purge_expired_raw` every 1 hour (clears `excerpt_sanitized` on `raw_items` where `expires_at <= now()`).
3. **On-Demand ISR Revalidation:**
   - `web/src/app/api/revalidate/route.ts` validates `X-Revalidate-Secret` against `ISR_REVALIDATE_SECRET` and calls `revalidatePath` on `/`, `/[cluster]`, `/[cluster]/[slug]`, `/sitemap.xml`, and `/rss.xml`.
   - `internal/publishing` fires a best-effort non-blocking HTTP POST to `WEB_REVALIDATE_URL` (when set) after commit.
4. **Tags & Safe Code Copy:**
   - `migrations/00006_tags_and_polish.sql` adds `tags TEXT[] NOT NULL DEFAULT '{}'` to `articles` with a GIN index.
   - `CodeBlock.tsx` provides a lightweight client component with `"Sao chép"` / `"Đã chép"` clipboard confirmation used inside `SafeMarkdown.tsx`.
5. **Studio UX Completeness:**
   - `/admin/articles`: Edit vs Preview tabs, schedule datetime picker, version history drawer, internal links list, and open reader error reports panel with Resolve button.
   - `/admin/costs`: Form to create & activate new prompt versions with provider/model selection.
   - `/admin/clusters`: Compact form to record/update GSC & affiliate daily metrics per published article.
