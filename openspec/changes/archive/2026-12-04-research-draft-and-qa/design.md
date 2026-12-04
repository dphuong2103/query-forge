# Design

## Context

Builds on `foundation-platform` and `discovery-and-seo-scoring`. Implements Pipeline Steps 6–7 (AI Research, Vietnamese Article Drafting, Deterministic + Automated QA capped at 2 auto-revisions, and Human Fact-Check Editorial Review) plus the missing Stitch admin screen (`Bài viết & Duyệt` with mandatory fact-check checklist) and `Báo cáo nghiên cứu`.

## Goals / Non-Goals

**Goals:**
- Separate persisted stages: `research_reports` -> `articles` -> `qa_reviews` so retries never waste upstream API budget.
- Hard SSRF defenses on outbound fetches and untrusted-data framing for fetched HTML/text.
- Clean AI provider interface supporting OpenAI, Anthropic, and Gemini when keys are configured, plus a grounded deterministic local mock for zero-cost CI and offline dev.
- Enforce `max_auto_revisions = 2` and non-bypassable 4-item human fact-check checklist.

**Non-Goals:**
- Publishing transactions, `article_versions`, sitemap/RSS, and public article rendering (Change 4: `publishing-and-public-blog`).
- GSC sync and Day 60/90 cluster analytics (Change 5: `analytics-and-pilot-ops`).

## Decisions

### 1. Schema (`migrations/00003_research_draft_qa.sql`)
- `prompt_versions`: versioned prompts per `(site_id, stage, version)` with active flag and model config (`provider`, `model_name`). Seeded with v1 Vietnamese prompts for `research`, `draft`, and `qa`.
- `research_reports`: 1:1 with `topics`, stores `sources_json`, `claims_json`, `conflicts_json`, `summary`, `status`, token/cost metrics.
- `articles`: 1:1 with `topics`, separate status enum (`generating | reviewing | needs_revision | ready_to_publish | scheduled | published | rejected | failed`), `slug` unique per site, `direct_answer`, `scope_limitations`, `body_markdown`, `faq_json`, `references_json`, `affiliate_tools_json`, `internal_links_json`, `revision_count`, `human_checklist_json`, `reviewer_id`, `reviewer_minutes`, `reviewed_at`, `scheduled_for`, `published_at`.
- `qa_reviews`: append-only review log per `(article_id, revision_number)` storing deterministic check results, quality score (0-100), structured findings, and revision request.

### 2. SSRF-Safe Fetcher (`internal/ai/fetcher.go`)
- Validates scheme (`http`/`https` only), resolves DNS inside a custom `net.Dialer.Control` / `DialContext`, rejects any IP matching loopback, private, link-local, unspecified, multicast, or CGNAT (`100.64.0.0/10`), disables unsafe redirects to private IPs, limits body to 512 KB, strips `<script>`/`<style>`/HTML tags, and wraps extracted text in `<UNTRUSTED_SOURCE url="...">...</UNTRUSTED_SOURCE>`.

### 3. Deterministic QA & Human Checklist Gate
- Deterministic checks in `internal/pipeline/qa.go`:
  1. Every reference URL in `article.references_json` MUST exist in `research_report.sources_json` (prevents fabricated citations).
  2. `direct_answer` and `scope_limitations` MUST be non-empty.
  3. Prohibited fake physical-testing claims (`"chúng tôi đã thử nghiệm trực tiếp 30 ngày"`, `"trải nghiệm cầm nắm thực tế"`, etc.) MUST NOT appear in body.
  4. Body MUST contain at least 2 `## ` headings and >= 300 characters.
- Automated revision loop stops once `revision_count >= 2`, marking article `needs_revision` for human intervention.
- Human approval endpoint requires `sources_verified && no_fake_testing && natural_vietnamese && scope_verified` before setting `status = 'ready_to_publish'`.

## Risks / Trade-offs

- **AI API keys absent in CI/dev** -> Mitigation: Deterministic grounded mock provider builds valid structured research reports and Vietnamese Markdown drafts directly from the topic and verified official URLs without external network spend; real OpenAI/Anthropic/Gemini HTTP clients activate automatically when env keys are set.
