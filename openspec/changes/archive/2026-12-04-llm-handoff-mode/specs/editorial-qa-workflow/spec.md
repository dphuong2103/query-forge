# Spec Delta

## ADDED Requirements

### Requirement: Handoff QA review import and human review gate preservation
The system SHALL allow importing structured JSON QA evaluations produced via handoff (`reviewer_type = 'handoff_ai'`) into `qa_reviews`, while keeping the mandatory 4-item human fact-check checklist strictly required before any article can transition to `ready_to_publish` or `published`.

#### Scenario: Valid QA handoff import records review without bypassing human approval
- **WHEN** an administrator imports a passing JSON QA result for a `qa` handoff job
- **THEN** the system inserts a `qa_reviews` record with `reviewer_type = 'handoff_ai'` and keeps the article in `reviewing` until a human reviewer completes the 4-item fact-check checklist
