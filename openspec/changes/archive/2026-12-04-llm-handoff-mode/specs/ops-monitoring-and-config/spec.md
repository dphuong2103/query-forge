# Spec Delta

## ADDED Requirements

### Requirement: QueryForge Studio Handoff Queue and per-step LLM mode configuration
QueryForge Studio SHALL provide a `/admin/handoff` workspace listing pending and recent handoff jobs grouped by pipeline step (`query_mapping`, `scoring_classifiers`, `research`, `draft`, `qa`), supporting batch creation, one-click **Copy prompt pack**, **Download `.md`**, and **Paste result** with inline validation error display. Administrators SHALL be able to toggle each step between `handoff` (default) and `api` (optional) from QueryForge Studio.

#### Scenario: Admin downloads a prompt pack as Markdown
- **WHEN** an authenticated administrator requests `GET /api/admin/handoff/jobs/{id}/download`
- **THEN** the API responds with HTTP `200`, `Content-Type: text/markdown; charset=utf-8`, `Content-Disposition: attachment`, and the self-contained prompt pack containing the embedded `job_id`
