# topic-scoring-and-filtering Specification

## Purpose

Defines Vietnamese query mapping, fail-closed 5-gate Pass/Fail topic filtering, cached Vietnamese SERP inspection, 0-100 weighted SEO opportunity scoring with honest metric provenance, and human topic approval controls.

## Requirements

### Requirement: Five hard Pass/Fail gates with fail-closed YMYL blocking before SERP spend
Every candidate topic SHALL pass five mandatory gates—YMYL auto-block, official/primary source availability, no first-hand product testing required, non-duplicate search intent (`< 40%` VN SERP URL overlap), and multi-step depth—with YMYL blocking executing before any billable VN SERP API call.

#### Scenario: YMYL topic is auto-rejected before SERP check
- **WHEN** a candidate topic involves taxes, personal finance, medical diagnosis, legal advice, or visa eligibility (for example, `"Cách khai báo thuế thu nhập cá nhân khi nhận tiền từ Stripe về VN"`)
- **THEN** the YMYL gate marks the topic `rejected` with gate failure details before calling the SERP provider, incurring zero SERP spend, and disables approval in the admin API (`409` if approval is attempted)

#### Scenario: High SERP URL overlap flags duplicate intent
- **WHEN** a candidate topic's top-10 VN SERP URLs overlap by `>= 40%` with an existing active or published topic in the same site
- **THEN** the non-duplicate intent gate fails and surfaces the conflicting topic so the administrator can merge them

### Requirement: Weighted 0-100 SEO priority score with honest provenance and per-cluster incumbents
The scoring engine SHALL compute a 0-100 score across six factors—Vietnamese SERP Gap (30), Search Demand & Signal (20), Low Competition & AI Overview Survival (20), Official Source & Value-Add (15), VN Monetization Angle (10), and Solo Reviewer Effort (5)—distinguishing `[Measured]` metrics from `[AI Est]` estimates, surfacing `missing_data` flags without inventing volumes, and evaluating incumbent domains against the topic cluster's configured `incumbent_domains`.

#### Scenario: Missing Vietnamese search volume caps demand score and lowers confidence
- **WHEN** the SERP/keyword provider returns no monthly volume for a long-tail Vietnamese query
- **THEN** the demand factor is capped at `12/20`, `volume_missing` is recorded in `missing_data`, confidence is capped at `medium` or lower, and no synthetic search volume is stored

#### Scenario: SERP gap uses cluster-specific incumbent domains
- **WHEN** a topic in `wordpress-hosting` has VN top-10 results dominated by domains configured in that cluster's `incumbent_domains` (such as `azdigi.com`, `vietnix.vn`, `matbao.net`)
- **THEN** the measured SERP-gap sub-score awards the incumbent-listicle gap points and records the matched domains as evidence

#### Scenario: SERP cache and daily SERP budget prevent duplicate spend
- **WHEN** two topics normalize to the same canonical Vietnamese query within the cache TTL, or daily SERP spend has reached `daily_serp_budget_usd`
- **THEN** cached SERP data is reused without a new external request, or analysis pauses with a budget-exceeded error when uncached and over budget

### Requirement: Human topic approval, editing, merging, and rejection with reason
Administrators SHALL be able to inspect all 5 gate checks, the 6-factor score breakdown, Top 10 VN SERP results, and current cluster article counts, and perform Approve, Edit (canonical VN query / cluster / monetization override), Merge into an existing topic, or Reject with a mandatory reason.

#### Scenario: Rejecting a topic requires a non-empty reason
- **WHEN** an administrator calls `POST /api/admin/topics/{id}/reject` without a `reason`
- **THEN** the API responds with HTTP `400` and leaves the topic status unchanged

#### Scenario: Merging a duplicate topic preserves source signals
- **WHEN** an administrator calls `POST /api/admin/topics/{id}/merge` targeting an existing active topic
- **THEN** the duplicate topic is marked `merged` referencing the target topic and its raw source link is preserved on the target topic

### Requirement: Batch handoff prompt packs for query mapping and scoring classifiers
The system SHALL support grouping up to `N` topics (configurable batch size, default up to 20 items per pack) into a single `query_mapping` or `scoring_classifiers` handoff job so an operator can process multiple candidates in one prompt pack. Imported AI-estimated scoring factors SHALL explicitly retain the `[AI Est]` provenance label (`ai_est`) and recalculate the topic's 0-100 score and routing bucket without fabricating measured SERP metrics.

#### Scenario: Batch scoring classifier handoff updates multiple topics with AI Est provenance
- **WHEN** an administrator creates a `scoring_classifiers` handoff job containing 5 topics and imports a valid JSON array matching the `job_id` and all topic IDs
- **THEN** the system updates each topic's AI-estimated scoring breakdown items while keeping their provenance labeled `[AI Est]`, recalculates each topic's total score and routing bucket, and marks the handoff job `imported`

### Requirement: Accurate SEO-analyzed funnel accounting across topic lifecycle
`CountPipelineFunnel` SHALL count every topic in the site that has a persisted `seo_analyses` record (or status `analyzed`) in `analyzed_count`, so approving an analyzed topic does not decrement `Đã phân tích SEO` on `/admin/topics`.

#### Scenario: Approving an analyzed topic preserves analyzed funnel count
- **WHEN** a topic with an `seo_analyses` record transitions from `analyzed` to `approved`
- **THEN** `CountPipelineFunnel` continues to include that topic in `analyzed_count` while incrementing `approved_count`
