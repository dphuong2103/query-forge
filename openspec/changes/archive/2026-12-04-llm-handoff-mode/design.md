# Design: LLM Handoff Mode (Zero-API-Key Default)

## Architecture Overview

```text
  Pipeline Step Triggered (query_mapping | scoring_classifiers | research | draft | qa)
                  │
                  ▼
     Read site_settings.llm_step_modes_json[step]
         ┌────────┴────────┐
         │                 │
   "handoff" (DEFAULT)   "api" (OPTIONAL, OFF by default)
         │                 │
         ▼                 ▼
  Fetch official docs   Require provider API key + daily/per-job USD cap
  via SafeFetcher       Call Anthropic / OpenAI / Gemini HTTP API
  (SSRF-protected)         │
         │                 ▼
         ▼              Persist directly (same tables)
  Create llm_handoff_jobs + llm_handoff_job_items
  Render self-contained Markdown Prompt Pack (with embedded job_id)
         │
         ▼
  Human opens /admin/handoff (grouped by step, batch up to 20 items)
    -> "Copy prompt pack" or "Download .md"
    -> Pastes into their own Claude / ChatGPT / Gemini / Claude Code / Codex
    -> Pastes output back into Admin -> POST /api/admin/handoff/jobs/{id}/import
         │
         ▼
  Strict Server-Side Validator
    1. Format check (JSON for query_mapping/scoring_classifiers/research/qa;
                     YAML front-matter + Markdown + Claims-to-Sources table for draft)
    2. Exact job_id match
    3. Citation allowlist: every cited URL must exist in job's allowed_source_urls
    4. Deterministic QA (for draft)
         │
    ┌────┴─────┐
  Invalid    Valid
    │          │
    ▼          ▼
  HTTP 422   Persist to topics / seo_analyses / research_reports / articles / qa_reviews
  Clear err  Preserve [AI Est] provenance on scoring estimates
             Route drafts to normal human fact-check review queue
```

## Data Model Changes (`migrations/00007_llm_handoff_mode.sql`)

1. **`site_settings.llm_step_modes_json`** (`JSONB NOT NULL DEFAULT '{"query_mapping":"handoff","scoring_classifiers":"handoff","research":"handoff","draft":"handoff","qa":"handoff"}'::jsonb`):
   - Per-step mode configuration (`handoff` | `api`). Every step defaults to `handoff`.
2. **`prompt_versions.stage`** CHECK updated to `('query_mapping', 'scoring_classifiers', 'research', 'draft', 'qa')`.
3. **`qa_reviews.reviewer_type`** CHECK updated to `('automated', 'human', 'handoff_ai')`.
4. **`llm_handoff_jobs`** table:
   - `id UUID PRIMARY KEY`
   - `site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE`
   - `step TEXT NOT NULL CHECK (step IN ('query_mapping', 'scoring_classifiers', 'research', 'draft', 'qa'))`
   - `status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'imported', 'failed', 'cancelled'))`
   - `item_count INTEGER NOT NULL DEFAULT 1`
   - `prompt_pack_markdown TEXT NOT NULL`
   - `expected_format TEXT NOT NULL CHECK (expected_format IN ('json', 'markdown_frontmatter'))`
   - `allowed_source_urls TEXT[] NOT NULL DEFAULT '{}'`
   - `context_json JSONB NOT NULL DEFAULT '{}'::jsonb`
   - `pasted_output TEXT NOT NULL DEFAULT ''`
   - `validation_errors_json JSONB NOT NULL DEFAULT '[]'::jsonb`
   - `created_by UUID REFERENCES admin_users(id) ON DELETE SET NULL`
   - `imported_by UUID REFERENCES admin_users(id) ON DELETE SET NULL`
   - `imported_at TIMESTAMPTZ`
   - `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`
   - `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`
5. **`llm_handoff_job_items`** table:
   - `id UUID PRIMARY KEY`
   - `job_id UUID NOT NULL REFERENCES llm_handoff_jobs(id) ON DELETE CASCADE`
   - `entity_type TEXT NOT NULL CHECK (entity_type IN ('topic', 'article'))`
   - `entity_id UUID NOT NULL`
   - `item_order INTEGER NOT NULL DEFAULT 0`
   - `UNIQUE (job_id, entity_type, entity_id)`

## Fixed Output Formats Required on Paste

### A. `query_mapping` (JSON, supports batch up to 20 topics)
```json
{
  "job_id": "<uuid>",
  "items": [
    {
      "topic_id": "<uuid>",
      "canonical_query_vi": "sửa lỗi spf google workspace bị vào spam",
      "search_intent": "troubleshooting",
      "cluster_slug": "email-workspace"
    }
  ]
}
```

### B. `scoring_classifiers` (JSON, supports batch up to 20 topics; explicitly `[AI Est]`)
```json
{
  "job_id": "<uuid>",
  "items": [
    {
      "topic_id": "<uuid>",
      "ai_overview_risk_score": 12,
      "value_add_score": 13,
      "monetization_score": 8,
      "reviewer_effort_penalty": 2,
      "monetization_note": "Google Workspace / Zoho Mail affiliate",
      "rationale": "Cần cấu hình DNS nhiều bước, ít bị AI Overview nuốt trọn."
    }
  ]
}
```

### C. `research` (JSON, single topic; every `source_url` MUST be in `allowed_source_urls`)
```json
{
  "job_id": "<uuid>",
  "topic_id": "<uuid>",
  "summary": "...",
  "claims": [
    { "claim": "...", "source_url": "https://support.google.com/..." }
  ],
  "conflicts": ["..."]
}
```

### D. `draft` (Markdown with YAML front-matter + `## Claims-to-Sources` table; every URL MUST be in `allowed_source_urls`)
```markdown
---
job_id: <uuid>
topic_id: <uuid>
slug: sua-loi-spf-google-workspace
title: Cách sửa lỗi SPF Google Workspace...
meta_title: ...
meta_description: ...
direct_answer: ...
scope_limitations: ...
tags: [spf, dkim, google-workspace]
---

## 1. Kiểm tra bản ghi TXT hiện tại
...

## Claims-to-Sources
| Claim | Source URL |
|---|---|
| Mỗi tên miền chỉ được có tối đa 1 bản ghi SPF TXT | https://support.google.com/a/answer/33786 |
```

### E. `qa` (JSON, single article)
```json
{
  "job_id": "<uuid>",
  "article_id": "<uuid>",
  "passed": true,
  "quality_score": 92,
  "findings": [],
  "revision_request": ""
}
```

## Non-Automation Guardrail
No code path spawns consumer chat CLIs, reads browser cookies/tokens, or scrapes chat web UIs. `"handoff"` mode strictly stops at persisting and serving the Prompt Pack for human copy/download, and only advances when a human pastes the output into `/api/admin/handoff/jobs/{id}/import`.
