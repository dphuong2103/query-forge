# Spec Delta

## Purpose

Defines the baseline Next.js web application shell for both the "Lời Giải" public publication and the authenticated "QueryForge Studio" admin workspace, carrying the Stitch design system tokens and safe navigation wiring.

## ADDED Requirements

### Requirement: Shared Stitch design system tokens and Vietnamese typography
The web application SHALL configure the Stitch visual tokens (public warm surface `#FAFAF9`, admin slate surface `#F8FAFC`, primary teal `#0F766E`, amber `#D97706`, success `#15803D`, danger `#B91C1C`, and `Be Vietnam Pro` + `JetBrains Mono` typography) as reusable styling tokens across public and admin routes.

#### Scenario: Public and admin routes render with configured typography and palette
- **WHEN** a user loads the public root route `/` or the admin login route `/admin/login`
- **THEN** the rendered HTML sets `lang="vi"` and applies the configured Vietnamese-ready typography and surface tokens without broken external CDN scripts

### Requirement: Public site shell communicates domain umbrella and safe routing
The public site shell SHALL render the "Lời Giải" header, domain umbrella tagline (*"Công cụ số cho người kinh doanh online và doanh nghiệp nhỏ"*), and footer trust navigation links, while ensuring clusters below the minimum published-article threshold (`< 5`) are not exposed as indexable public hub links.

#### Scenario: Empty or under-threshold clusters are hidden from public hub navigation
- **WHEN** the public site loads while all seeded pilot clusters have fewer than `5` published articles
- **THEN** the public navigation does not expose under-threshold cluster hub links as active indexable directories

### Requirement: Authenticated QueryForge Studio admin shell
The admin web routes under `/admin/*` (except `/admin/login`) SHALL require a valid backend admin session, redirect unauthenticated browsers to `/admin/login`, and render the QueryForge Studio sidebar navigation (Pipeline, Biên tập, Vận hành), active site selector, and live backend health/configuration status once authenticated.

#### Scenario: Unauthenticated visitor is redirected to admin login
- **WHEN** an unauthenticated user navigates to `/admin`
- **THEN** the application redirects to `/admin/login` without exposing admin workspace data

#### Scenario: Authenticated admin views Studio shell with seeded site and clusters
- **WHEN** an administrator signs in through `/admin/login` with valid credentials
- **THEN** the browser is navigated to `/admin`, displays the QueryForge Studio sidebar, shows the active site (`Lời Giải (vi)`), and loads the seeded site and 4 cluster configurations from the backend API

### Requirement: Standalone build and loopback development server
The web application SHALL support a standalone production build for containerized deployment and bind its local development server exclusively to `127.0.0.1` on an allowed non-production port (`8000` by default).

#### Scenario: Production standalone build succeeds cleanly
- **WHEN** the production build command runs in `web/`
- **THEN** TypeScript type-checking and the Next.js standalone build complete with exit status 0
