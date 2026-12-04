# Spec Delta

## ADDED Requirements

### Requirement: Batch handoff prompt packs for query mapping and scoring classifiers
The system SHALL support grouping up to `N` topics (configurable batch size, default up to 20 items per pack) into a single `query_mapping` or `scoring_classifiers` handoff job so an operator can process multiple candidates in one prompt pack. Imported AI-estimated scoring factors SHALL explicitly retain the `[AI Est]` provenance label (`ai_est`) and recalculate the topic's 0–100 score and routing bucket without fabricating measured SERP metrics.

#### Scenario: Batch scoring classifier handoff updates multiple topics with AI Est provenance
- **WHEN** an administrator creates a `scoring_classifiers` handoff job containing 5 topics and imports a valid JSON array matching the `job_id` and all topic IDs
- **THEN** the system updates each topic's AI-estimated scoring breakdown items while keeping their provenance labeled `[AI Est]`, recalculates each topic's total score and routing bucket, and marks the handoff job `imported`
