# Spec Delta

## Purpose

Defines administrative operational visibility over background jobs, AI/SERP API spend and budgets, and live editorial guardrail configuration.

## ADDED Requirements

### Requirement: Background job inspection and safe retry
Administrators SHALL be able to list recent River background jobs (ID, kind, state, attempts, last error, timestamps) via `GET /api/admin/ops/jobs` and safely retry failed or discarded jobs via `POST /api/admin/ops/jobs/{id}/retry`.

#### Scenario: Admin lists recent background jobs
- **WHEN** an authenticated administrator requests `GET /api/admin/ops/jobs`
- **THEN** the API responds with HTTP `200` and returns recent River job records without exposing sensitive credentials

### Requirement: Token usage, API cost tracking, and guardrail configuration
Administrators SHALL be able to inspect daily and cumulative AI and SERP spend, token counts, active budget caps, and recent spend logs via `GET /api/admin/ops/costs`, and update site guardrails from QueryForge Studio `/admin/settings`.

#### Scenario: Admin inspects spend breakdown against configured budgets
- **WHEN** an authenticated administrator requests `GET /api/admin/ops/costs`
- **THEN** the API returns daily AI spend, daily SERP spend, configured caps, total tokens, and recent spend log entries
