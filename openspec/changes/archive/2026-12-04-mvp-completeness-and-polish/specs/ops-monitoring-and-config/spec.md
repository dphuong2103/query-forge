# Spec Delta

## ADDED Requirements

### Requirement: Complete editorial and operational UI workflows in QueryForge Studio
QueryForge Studio SHALL provide live Markdown preview, scheduling, version history inspection, and error-report resolution on `/admin/articles`, prompt version and model routing creation on `/admin/costs`, and manual GSC/affiliate metrics entry on `/admin/clusters`.

#### Scenario: Admin submits GSC and affiliate metrics from Studio UI
- **WHEN** an authenticated administrator submits daily metrics for a published article via `/admin/clusters`
- **THEN** the backend stores the metric row and refreshes the cluster performance table with updated Day 60 / Day 90 evaluation
