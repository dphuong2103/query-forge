# web-app-shell Specification

## Purpose

Defines the Next.js web application shell for both the "Hỏi Đúng Chỗ" (`hoidungcho.com`) public editorial publication and the authenticated "QueryForge Studio" admin workspace, enforcing the editorial design system, outlined SVG branding, curated homepage, and safe navigation wiring.

## Requirements

### Requirement: Editorial design system tokens, outlined brand marks, and Vietnamese typography
The web application SHALL configure the Hỏi Đúng Chỗ editorial design system (`#FBFAF7` paper, `#141414` ink, `#5C5C5C` secondary, `#E6E3DC` 1px hairlines, `#B33A1F` brick-red accent, `#F3F1EC` code background; `Newsreader` 500 headings, `Inter` 18px/1.7 body, `JetBrains Mono` code, `font-display: swap`, Vietnamese subset), compiled Tailwind CSS without CDN scripts, static outlined SVG/PNG/ICO brand assets under `/public/brand/` (zero `<text>` tags in SVGs), and static typographic WebP/PNG covers under `/public/covers/` (zero base64 images).

#### Scenario: Public and admin routes render with configured typography and palette
- **WHEN** a user loads the public root route `/` or `/admin/login`
- **THEN** the rendered HTML sets `lang="vi"`, includes `Organization` JSON-LD with `"logo"`, serves `/brand/logo.svg` in the 64px header, and loads compiled CSS without Tailwind CDN or inline base64 images

### Requirement: Public site shell and curated homepage navigation
The public header SHALL be a 64px paper bar with a 1px bottom hairline, `/brand/logo.svg` (~24px tall) linking to `/`, desktop navigation displaying the 4 categories separated by `"·"` (`Email & Workspace · Bán hàng quốc tế · Tự động hoá · WordPress & Hosting`), search icon on the right, and a full-screen plain-text mobile menu without card drawers. The homepage SHALL present a curated overview (~15 articles max): short intro line, 1 featured article with large typographic cover, 3–4 curated articles with small covers, 4 text-only category blocks (name, description, 3 latest titles, `"Xem tất cả"`), and a `"Cách chúng tôi kiểm chứng"` block linking to `/gioi-thieu`.

#### Scenario: Under-threshold clusters remain non-indexable until 5 published articles
- **WHEN** a reader or crawler loads `/email-workspace` while it has fewer than `5` published articles
- **THEN** the category page renders its paginated article list with `<meta name="robots" content="noindex, follow">`

### Requirement: Authenticated QueryForge Studio admin shell
The admin web routes under `/admin/*` (except `/admin/login`) SHALL require a valid backend admin session, redirect unauthenticated browsers to `/admin/login`, and render the QueryForge Studio sidebar navigation (Pipeline, Biên tập including `/admin/comments`, Vận hành), active site selector (`Hỏi Đúng Chỗ (vi)`), and live backend health/configuration status once authenticated.

#### Scenario: Unauthenticated visitor is redirected to admin login
- **WHEN** an unauthenticated user navigates to `/admin`
- **THEN** the application redirects to `/admin/login` without exposing admin workspace data

#### Scenario: Authenticated admin views Studio shell with seeded site and clusters
- **WHEN** an administrator signs in through `/admin/login` with valid credentials
- **THEN** the browser is navigated to `/admin`, displays the QueryForge Studio sidebar, shows the active site (`Hỏi Đúng Chỗ (vi)`), and loads the seeded site and 4 cluster configurations from the backend API

### Requirement: Standalone build and loopback development server
The web application SHALL support a standalone production build for containerized deployment and bind its local development server exclusively to `127.0.0.1` on an allowed non-production port (`8000` by default).

#### Scenario: Production standalone build succeeds cleanly
- **WHEN** the production build command runs in `web/`
- **THEN** TypeScript type-checking and the Next.js standalone build complete with exit status 0
