# cluster-pilot-analytics Specification

## Purpose

Defines per-cluster 90-day pilot analytics combining Google Search Console, affiliate performance, and operational unit metrics with explicit Day 60 and Day 90 decision rules.

## Requirements

### Requirement: Day 60 evaluation uses leading indicators only and forbids KILL
At Day 60 (`window=day60`), the cluster decision engine SHALL evaluate only articles live for `>= 21 days`, use leading indicators only (indexation rate, impressions per article, week-over-week impression growth, and average review minutes), and emit only `SCALE` or `WATCH` (never `KILL`).

#### Scenario: Low-impression cluster at Day 60 receives WATCH rather than KILL
- **WHEN** a cluster has low indexation or zero clicks at Day 60
- **THEN** the evaluator returns `WATCH` (never `KILL`) and states that `KILL` is permitted only from Day 90

#### Scenario: Healthy leading-indicator cluster at Day 60 receives SCALE
- **WHEN** a cluster at Day 60 has `>= 80%` indexation, rising impressions/article with positive WoW growth, and average review time `<= 20` minutes
- **THEN** the evaluator returns `SCALE` without requiring Top-20 ranking thresholds

### Requirement: Day 90 evaluation applies SCALE, WATCH, and KILL with honest source provenance
At Day 90 (`window=day90`), the cluster decision engine SHALL evaluate articles live for `>= 30 days` using indexation, clicks, `% Top 10`, CTR, and affiliate outbound CTR/conversions, emitting `SCALE`, `WATCH`, or `KILL` (with `KILL` guidance to stop new posts and consolidate/`noindex` zero-impression thin pages), while exposing explicit `[Google Search Console]` and `[Affiliate]` source attribution plus a GSC sampling caveat.

#### Scenario: Underperforming zero-affiliate cluster at Day 90 receives KILL
- **WHEN** a cluster at Day 90 has indexation `< 65%` or `< 10%` of eligible articles receiving clicks or CTR `< 0.8%`
- **THEN** the evaluator returns `KILL` with action guidance to stop production and consolidate/`noindex` zero-impression thin pages
