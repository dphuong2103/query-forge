# site-cluster-config Specification

## Purpose

Defines multi-site configuration, topic cluster management (including per-cluster configurable incumbent domains and hub activation gates), and core editorial safety settings for the 90-day Vietnamese pilot.

## Requirements

### Requirement: Multi-site configuration with single seeded pilot site
The system SHALL model all editorial configuration, topic clusters, and operational settings under a `site` entity so additional websites and languages can be added later without schema redesign, while seeding one default Vietnamese site for the MVP.

#### Scenario: Default Vietnamese pilot site is seeded
- **WHEN** the database is migrated and seeded
- **THEN** a default active site exists with language `vi`, locale/country targeting Vietnam, and domain umbrella `"Công cụ số cho người kinh doanh online và doanh nghiệp nhỏ"`

#### Scenario: Admin lists configured sites
- **WHEN** an authenticated administrator requests `GET /api/admin/sites`
- **THEN** the API returns the configured site records including language, umbrella description, and operational settings

### Requirement: Topic cluster registry with configurable per-cluster incumbent domains
The system SHALL maintain a per-site registry of topic clusters with unique URL slugs, display names, lifecycle status (`active`, `scale`, `watch`, `killed`), minimum hub depth thresholds, and a configurable list of incumbent domains used for Vietnamese SERP-gap analysis.

#### Scenario: Four pilot clusters are seeded under the default site
- **WHEN** the database is migrated and seeded
- **THEN** the default site contains the four active clusters with slugs `email-workspace`, `ban-hang-quoc-te`, `tu-dong-hoa`, and `wordpress-hosting`, each configured with a minimum hub activation threshold of `5` published articles and initial cluster-specific incumbent domains

#### Scenario: Admin updates incumbent domains for a cluster
- **WHEN** an authenticated administrator sends `PATCH /api/admin/clusters/{id}` with an updated `incumbent_domains` list (for example, `["azdigi.com", "vietnix.vn", "matbao.net"]` for `wordpress-hosting`)
- **THEN** the system normalizes and persists the domain list, and subsequent reads return the updated configuration

#### Scenario: Duplicate cluster slug within the same site is rejected
- **WHEN** an authenticated administrator attempts to create a cluster with a slug that already exists for the same site
- **THEN** the API responds with HTTP `409` and does not create a duplicate cluster

### Requirement: Safe operational defaults and guardrails
The system SHALL store per-site operational safety settings in the database with conservative defaults that prevent uncontrolled publishing or runaway external API spend.

#### Scenario: Default pilot guardrails are active after seed
- **WHEN** the default site settings are queried after seeding
- **THEN** `auto_publish` is `false`, `daily_publish_cap` is `5`, `target_daily_cadence_min` is `1.0`, `target_daily_cadence_max` is `1.5`, `hub_min_published_articles` is `5`, and explicit daily API and AI USD budget caps are set to positive finite values

#### Scenario: Invalid guardrail values are rejected
- **WHEN** an authenticated administrator attempts to update `daily_publish_cap` to `0` or a negative number, or attempts to set a negative daily budget cap
- **THEN** the API rejects the request with HTTP `400` and preserves the previous settings
