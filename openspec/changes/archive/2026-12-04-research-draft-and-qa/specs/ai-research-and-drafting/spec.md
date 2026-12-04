# Spec Delta

## Purpose

Defines safe external research fetching, persisted structured research reports, provider-agnostic AI execution with budget caps, and grounded Vietnamese article generation.

## ADDED Requirements

### Requirement: SSRF-safe external source fetching with untrusted-data isolation
Outbound HTTP fetches during research SHALL block non-HTTP(S) schemes and private, loopback, link-local, and cloud-metadata IP addresses at connection time, limit response size, and wrap extracted text inside explicit untrusted-data boundaries to prevent prompt injection.

#### Scenario: Loopback or private IP URL is blocked
- **WHEN** the research fetcher is asked to fetch `http://127.0.0.1:8080/secret` or `http://169.254.169.254/latest/meta-data`
- **THEN** the fetcher rejects the URL with an SSRF security error without establishing a network connection

### Requirement: Persisted research reports with claim-to-source mappings before drafting
Before generating an article draft, the system SHALL execute research for an approved topic, persist a structured research report containing verified source URLs, access timestamps, claim-to-source mappings, and unresolved conflicts, and reuse the persisted report when retrying drafting so research API spend is not repeated.

#### Scenario: Research refuses unapproved topic
- **WHEN** an administrator requests research for a topic whose status is not `approved`
- **THEN** the API rejects the request with HTTP `409`

#### Scenario: Retrying draft reuses persisted research report
- **WHEN** an article draft is regenerated for a topic that already has a completed research report
- **THEN** drafting reads the existing persisted research report without re-running external research or charging new research spend

### Requirement: Provider-agnostic AI execution with prompt versioning and strict budget caps
The system SHALL route AI calls through a provider abstraction supporting configurable models per stage and versioned prompts, log token usage and USD cost per call, and refuse new AI calls when daily site AI spend or per-job AI spend reaches configured limits.

#### Scenario: Daily AI budget cap blocks additional generation
- **WHEN** recorded AI spend for the current UTC day equals or exceeds `site_settings.daily_ai_budget_usd`
- **THEN** the research or drafting stage fails cleanly with a budget-exceeded error and does not invoke the AI provider

### Requirement: Grounded Vietnamese article generation with mandatory structural sections
Generated Vietnamese drafts SHALL include SEO title, slug, meta title, meta description, a concise direct answer (`Trả lời nhanh`), an explicit Scope & Limitations note (`Phạm vi & Giới hạn`), structured Markdown steps, FAQs when helpful, and verifiable references referencing only URLs present in the persisted research report.

#### Scenario: Generated draft cites only verified research sources
- **WHEN** an article draft is generated from a persisted research report
- **THEN** every reference URL in the draft belongs to the research report's verified sources and the draft includes non-empty direct-answer and scope-limitations fields
