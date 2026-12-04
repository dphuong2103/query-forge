# Design

## Context

Builds on Changes 1–3 (`articles`, `clusters`, `site_settings`, `web/`). Completes the publishing transaction and the full public "Lời Giải" Vietnamese editorial site while closing every remaining Stitch public-blog audit finding.

## Goals / Non-Goals

**Goals:**
- Atomic, idempotent publishing with immutable `article_versions` and `clusters.published_article_count` sync.
- Zero XSS surface: render Markdown cleanly into React elements without `dangerouslySetInnerHTML` for body content (JSON-LD serialized safely escaping `<`).
- Complete technical SEO (`sitemap.ts`, `robots.ts`, `rss.xml`, canonical URLs, Open Graph, `noindex` on `< 5` hubs and `/tim-kiem`, clean `404`).

**Non-Goals:**
- Google Search Console sync and Day 60/90 cluster analytics dashboards (Change 5: `analytics-and-pilot-ops`).

## Decisions

### 1. Schema (`migrations/00004_publishing.sql`)
- `article_versions`: immutable snapshot per publish (`UNIQUE(article_id, version_number)`).
- `publish_events`: `idempotency_key TEXT NOT NULL UNIQUE`, `article_id`, `site_id`, `action`, `created_at` — enforces idempotent retries and accurate UTC-day publish counting.
- `error_reports`: `id`, `site_id`, `article_id`, `reporter_note`, `status` (`open | resolved`), `created_at`.

### 2. Safe Markdown Renderer (`web/src/components/SafeMarkdown.tsx`)
- Parses `##`/`###` headings, bullet/numbered lists, fenced code blocks (with copy button), inline backtick code chips, bold text, and blockquotes directly into safe React JSX nodes—zero raw HTML injection, zero XSS risk even if an editor pastes `<script>` tags.

### 3. Public Technical SEO & Trust Pages
- `web/src/app/sitemap.ts`: queries `/api/public/sitemap` dynamically (`force-dynamic`) and returns only canonical published articles, hubs with `>= hub_min_published_articles`, and core trust pages.
- `web/src/app/robots.ts`: disallows `/admin` and `/api`, points to `/sitemap.xml`.
- `web/src/app/rss.xml/route.ts`: serves valid RSS 2.0 XML for published articles.
- Trust pages (`/gioi-thieu`, `/chinh-sach-bien-tap`, `/cong-khai-tiep-thi`, `/chinh-sach-bao-mat`, `/lien-he`) clearly state the editorial methodology (official docs + mandatory human fact-check + no fake product testing + affiliate disclosure).
