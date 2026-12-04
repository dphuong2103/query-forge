# Spec Delta

## ADDED Requirements

### Requirement: Copyable code blocks, reading time, and tag listing pages
Public article pages SHALL display estimated reading time and a working copy-to-clipboard button on fenced code blocks, and the public site SHALL serve tag listing pages at `/the/[tag]` (`noindex, follow` to prevent thin tag archive indexing).

#### Scenario: Tag page renders matching published articles with noindex
- **WHEN** a reader or crawler requests `/the/spf`
- **THEN** the page returns HTTP `200`, lists published articles carrying the `spf` tag, and sets `robots` to `noindex, follow`
