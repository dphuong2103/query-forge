# Spec Delta

## Purpose

Defines the public "Lời Giải" Vietnamese editorial website, mandatory per-article E-E-A-T trust components, XSS-safe rendering, hub activation gating, and technical SEO outputs.

## ADDED Requirements

### Requirement: Public article page renders mandatory E-E-A-T trust components and XSS-safe content
Every published article page at `/[cluster]/[slug]` SHALL render the Direct Answer (`Trả lời nhanh`), explicit Scope & Limitations (`Phạm vi & Giới hạn`), XSS-sanitized structured content, verifiable References (`Nguồn tham khảo`) with access dates, monetization disclosure when affiliate tools are present, reviewer attribution linked to `/gioi-thieu` and `/chinh-sach-bien-tap`, immutable update history, JSON-LD `Article` and `BreadcrumbList` metadata, and a working `"Báo lỗi nội dung"` report mechanism.

#### Scenario: Published article renders all required trust elements safely
- **WHEN** a reader requests `/[cluster]/[slug]` for a published article
- **THEN** the response returns HTTP `200` with canonical metadata, JSON-LD `Article` + `BreadcrumbList`, Direct Answer, Scope & Limitations, linked Reviewer box, References, and the Report-Error form, with any raw `<script>` tags neutralized

#### Scenario: Reader submits an article error report
- **WHEN** a reader posts a valid correction note to `POST /api/public/articles/{id}/report-error`
- **THEN** the system stores the error report and responds with HTTP `201`

### Requirement: Canonical sitemap, robots, RSS, and hub-depth indexation gating
The public site SHALL serve `sitemap.xml`, `robots.txt`, `/rss.xml`, trust pages (`/gioi-thieu`, `/chinh-sach-bien-tap`, `/cong-khai-tiep-thi`, `/chinh-sach-bao-mat`, `/lien-he`), and `/tim-kiem`, ensuring only canonical published articles, trust pages, and hubs with `>= 5` published articles appear in `sitemap.xml`, while under-threshold hubs (`< 5`) and `/tim-kiem` emit `noindex, follow`.

#### Scenario: Sitemap excludes drafts, search pages, and under-threshold hubs
- **WHEN** a crawler fetches `/sitemap.xml` while a cluster has fewer than `5` published articles and one article is published
- **THEN** `/sitemap.xml` includes the published article URL and excludes draft URLs, `/tim-kiem`, and the under-threshold cluster hub URL
