# Spec Delta

## Purpose

Defines safe, idempotent, versioned article publishing with strict daily caps, scheduling, unpublishing, and complete isolation of unpublished drafts and rejected articles.

## ADDED Requirements

### Requirement: Idempotent transactional publishing with immutable version history
Publishing an article SHALL require human-approved eligibility (`ready_to_publish`, `scheduled`, or `published`), execute atomically inside a database transaction, create an immutable `article_versions` snapshot, update the cluster's published article count, and handle duplicate publish requests carrying the same `idempotency_key` without creating duplicate versions or double-counting daily publish limits.

#### Scenario: Publishing an unapproved draft is rejected
- **WHEN** an administrator calls `POST /api/admin/articles/{id}/publish` for an article whose status is `reviewing` or `needs_revision`
- **THEN** the API responds with HTTP `409` and does not publish the article

#### Scenario: Repeated publish with identical idempotency key succeeds idempotently
- **WHEN** `POST /api/admin/articles/{id}/publish` is invoked twice with the same `idempotency_key`
- **THEN** both calls succeed with HTTP `200`, exactly one `article_versions` snapshot is created, and the cluster's `published_article_count` increases by only `1`

### Requirement: Daily publish cap enforcement and unpublishing safety
The system SHALL enforce `site_settings.daily_publish_cap` (default `5`) for newly published articles per UTC day and SHALL allow administrators to schedule or unpublish articles while keeping public read APIs strictly filtered to `status = 'published'`.

#### Scenario: Publishing beyond daily cap is blocked
- **WHEN** the number of newly published articles for the site on the current UTC day already equals `daily_publish_cap` and an administrator attempts to publish another new article
- **THEN** the API responds with HTTP `429` and leaves the article unpublished

#### Scenario: Unpublished or draft articles never appear in public endpoints
- **WHEN** an article is in `reviewing`, `ready_to_publish`, or `rejected` state, or has been unpublished via `POST /api/admin/articles/{id}/unpublish`
- **THEN** public article listing, public article detail (`404`), and sitemap endpoints exclude it completely
