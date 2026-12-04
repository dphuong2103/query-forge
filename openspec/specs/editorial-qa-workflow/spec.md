# editorial-qa-workflow Specification

## Purpose

Defines deterministic and automated article quality assurance with bounded revision loops, editorial editing, and the non-bypassable human fact-check checklist required before an article can become ready to publish.

## Requirements

### Requirement: Deterministic QA checks with bounded auto-revision loop
Every generated article SHALL pass through a separate QA stage executing deterministic checks—verifying that every cited URL appears in the research report, required trust sections (`direct_answer`, `scope_limitations`, `references`) are present, and prohibited fake first-hand testing claims are absent—and capping automated revision attempts at `2` before escalating unresolved failures to human review (`needs_revision`).

#### Scenario: Draft containing fabricated reference URL fails deterministic QA
- **WHEN** an article cites a reference URL that is not present in its persisted research report
- **THEN** the QA stage records a failed deterministic citation check, persists actionable findings, and does not advance the article to `ready_to_publish`

#### Scenario: Auto-revision stops after two failed attempts
- **WHEN** an article fails automated QA after `2` automated revision attempts
- **THEN** the pipeline halts automated retries, transitions the article to `needs_revision`, and escalates it to the human review queue

### Requirement: Mandatory non-bypassable human fact-check checklist before publishing eligibility
An administrator SHALL be able to edit an article's title, metadata, direct answer, scope/limitations, Markdown body, references, and affiliate disclosures, and MUST explicitly confirm the human fact-check checklist (`sources_verified`, `no_fake_testing`, `natural_vietnamese`, `scope_verified`) before the article can transition to `ready_to_publish`.

#### Scenario: Approving article with incomplete human checklist is rejected
- **WHEN** an administrator calls `POST /api/admin/articles/{id}/approve` while any required checklist item is `false`
- **THEN** the API responds with HTTP `400` and keeps the article in its pre-approval state

#### Scenario: Approving article with complete checklist marks it ready to publish
- **WHEN** an administrator submits all four human checklist confirmations (`true`) and optional review duration to `POST /api/admin/articles/{id}/approve`
- **THEN** the API records reviewer identity, timestamp, and review minutes and transitions the article status to `ready_to_publish`

### Requirement: Handoff QA review import and human review gate preservation
The system SHALL allow importing structured JSON QA evaluations produced via handoff (`reviewer_type = 'handoff_ai'`) into `qa_reviews`, while keeping the mandatory 4-item human fact-check checklist strictly required before any article can transition to `ready_to_publish` or `published`.

#### Scenario: Valid QA handoff import records review without bypassing human approval
- **WHEN** an administrator imports a passing JSON QA result for a `qa` handoff job
- **THEN** the system inserts a `qa_reviews` record with `reviewer_type = 'handoff_ai'` and keeps the article in `reviewing` until a human reviewer completes the 4-item fact-check checklist
