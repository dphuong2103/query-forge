# Spec Delta

## ADDED Requirements

### Requirement: Periodic scheduled publishing, retention purge, and on-demand ISR revalidation
The background worker SHALL periodically publish due `scheduled` articles through the same idempotent, daily-cap-enforced publish transaction and SHALL periodically clear expired raw excerpts (`expires_at <= now()`). Successful publish and unpublish actions SHALL trigger on-demand web cache revalidation when configured.

#### Scenario: Due scheduled article is published automatically by worker while honoring daily cap
- **WHEN** an article is in `scheduled` status with `scheduled_for <= now()` and a complete human checklist, and the scheduled-publish worker runs while today's publish count is below `daily_publish_cap`
- **THEN** the worker publishes the article atomically, creates an immutable version, and updates `clusters.published_article_count`

#### Scenario: Expired YouTube raw excerpts are purged
- **WHEN** a `raw_items` record has `expires_at <= now()` and the retention-purge worker runs
- **THEN** `excerpt_sanitized` is cleared while preserving the anonymized topic reference

### Requirement: Admin triage of reader error reports
Administrators SHALL be able to list and resolve reader `"Báo lỗi nội dung"` error reports via `GET /api/admin/error-reports` and `PATCH /api/admin/error-reports/{id}`.

#### Scenario: Admin resolves a reader error report
- **WHEN** an authenticated administrator sends `PATCH /api/admin/error-reports/{id}` with `{"status":"resolved"}`
- **THEN** the error report status is updated to `resolved` and returned with HTTP `200`
