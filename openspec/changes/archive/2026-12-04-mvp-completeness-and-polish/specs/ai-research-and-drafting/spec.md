# Spec Delta

## ADDED Requirements

### Requirement: Multi-provider stage routing and prompt version management
The AI provider layer SHALL support OpenAI, Anthropic, Gemini, and offline grounded mock adapters, routing each stage (`research`, `draft`, `qa`) using the active `prompt_versions` record (`model_provider`, `model_name`, `system_prompt`), and SHALL allow authenticated administrators to create and activate new prompt versions via `POST /api/admin/prompts`.

#### Scenario: Creating a new prompt version activates it for that stage
- **WHEN** an authenticated administrator posts a new prompt version for stage `draft` with `model_provider` and `model_name` to `POST /api/admin/prompts`
- **THEN** the system assigns the next sequential version number, marks previous versions for that stage inactive, activates the new version, and returns HTTP `201`

#### Scenario: Draft generation suggests internal links from same-cluster published articles
- **WHEN** an article is drafted for a cluster that already has published articles
- **THEN** the draft populates `internal_links_json` with relevant published articles from the same cluster without fabricating unpublished URLs
