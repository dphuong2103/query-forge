---
name: vi-editorial-draft
description: Vietnamese technical editorial writing skill for Hỏi Đúng Chỗ. Turns verified official research reports into natural, direct, step-by-step Vietnamese guides with strict Claims-to-Sources grounding.
---

# Vietnamese Editorial Drafting Skill (Hỏi Đúng Chỗ)

## Purpose
Transform a verified Research Report into a clear, natural Vietnamese technical guide (`step = draft`) for readers on `hoidungcho.com`.

## Mandatory Writing Rules
1. **Apply the installed `vietnamizer` skill (`enterprise-technical` / `technical-guide`):**
   - Neutral, precise, action-oriented Vietnamese prose — zero translationese (avoid passive-voice calques, heavy nominalization, assistant filler lead-ins, and unnecessary mid-sentence dashes/colons).
   - State conditions before actions; keep one clear action per step; freeze code, commands, YAML front-matter, schema keys, and URLs byte-for-byte.
   - Keep standard technical terms and vendor UI labels in English when Vietnamese practitioners use them (`SPF`, `DKIM`, `DMARC`, `TXT record`, `DNS lookup`, `Webhook`, `API key`).
2. **Direct Answer First (`direct_answer`):**
   - Summarize the concrete solution in 2–4 crisp sentences before diving into step-by-step instructions.
3. **Strict Source Grounding (`## Claims-to-Sources` Claim Map):**
   - For EVERY factual claim (numbers, limits, menu paths, deadlines, commands, DNS records/mechanisms), output a row in the 3-column Markdown table `## Claims-to-Sources`: `| Claim | Source URL | Supporting Quote |`.
   - `Supporting Quote` MUST be copied **verbatim word-for-word** from the official source page (in its original language, NOT paraphrased or translated) so our automated verifier can match it on the fetched source page.
   - Respect official `SHOULD NOT` / `MUST NOT` / `deprecated` / `not recommended` warnings in the source documents; never present deprecated mechanisms as normal recommended options.
   - Never fabricate URLs, quotes, or physical testing claims.
4. **Honest Escalation (`status: "insufficient_data"`):**
   - If the supplied research report is too thin or missing key steps required for a trustworthy guide, do **not** invent missing facts. Return the JSON escalation block with `"status": "insufficient_data"`, `"reason"`, and `"suggested_action"`.
5. **Strict Output Format:**
   - Do not modify local files or run shell commands. Return only the YAML front-matter + Markdown body + `## Claims-to-Sources` table (or the JSON escalation block if data is insufficient).
