---
name: technical-research
description: Autonomous live web research methodology for Hỏi Đúng Chỗ. Finds 2–5 primary official documentation sources, extracts verifiable technical claims with exact numbers/syntax/error codes, and escalates via status=insufficient_data when authoritative sources are lacking.
---

# Technical Research Skill (Hỏi Đúng Chỗ)

## Purpose
Produce strictly grounded, verifiable technical research reports in Vietnamese for QueryForge Studio (`step = research`), using live web search to locate primary vendor documentation and official specifications.

## Mandatory Research Rules
1. **Primary Official Sources Only (2–5 URLs):**
   - Prefer vendor help centers, official developer docs, and RFC standards (`support.google.com`, `learn.microsoft.com`, `developers.cloudflare.com`, `datatracker.ietf.org`, `docs.stripe.com`, `payoneer.custhelp.com`, `wordpress.org/documentation`, `docs.n8n.io`, etc.).
   - Never cite social media, UGC forums, or low-authority blogs (`reddit.com`, `quora.com`, `facebook.com`, `tiktok.com`, `x.com`, `twitter.com`, `medium.com`, `pinterest.com`, `youtube.com`).
2. **Concrete Verifiable Claims (4–8 claims):**
   - Include exact limits (character/byte/lookup/rate caps), real DNS/CLI/config syntax, exact UI navigation labels, real error codes, and concrete resolution steps.
   - Every claim must map to a real URL returned in `sources`.
   - Never invent hands-on physical hardware testing claims.
3. **Version & Plan Caveats (`conflicts`):**
   - Record differences between free vs. paid tiers (e.g., personal Gmail vs. Google Workspace), software versions, or Vietnam-specific banking/verification nuances when documented.
4. **Honest Escalation (`status: "insufficient_data"` or `"blocked"`):**
   - If live web search does not yield enough authoritative official documentation to answer the topic accurately, do **not** guess or pad with generic advice.
   - Return `"status": "insufficient_data"` (or `"blocked"`), explain clearly what is missing in `"reason"`, and provide an actionable next step in `"suggested_action"`.
5. **Strict Output Format:**
   - Do not modify local files or run shell commands. Return only the requested valid JSON payload matching `job_id` and `topic_id`.
