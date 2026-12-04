# Design

## Context

See `proposal.md` for motivation and scope. The repository is currently greenfield (`openspec/` initialized, Stitch HTML/Tailwind prototypes under `stitch_tech_editorial_seo_platform/`, no application code yet).

Key environmental constraints shaping this design:
- **Development machine:** Shared Linux `x86_64` VPS with rootless Docker (`docker compose` v2.35.1 available for project-owned containers such as `query-forge-db`), ~3.8 GB available RAM, no root/`apt` access, and strict loopback-only dev bindings (`127.0.0.1`) on non-reserved ports (`5432`, `8080`, `8000`; never `80`, `443`, `3000`, `3001`, `22`, `6768`).
- **Production target:** Separate Docker-capable server running via Docker Compose with slim `alpine` images.
- **Toolchains on dev host:** `go` and `node` are not globally pre-installed on this VPS; user-space installs under `/home/orca/.local` (or pinned tool versions via documented setup script) keep local compile/test cycles fast without root access.

## Goals / Non-Goals

**Goals:**
- Deliver a clean, idiomatic Go modular monolith (`cmd/api`, `cmd/worker`, `cmd/migrate`, `cmd/seed`, sharing `internal/`) ready to host all 5 roadmap changes cleanly.
- Establish PostgreSQL 17 + `pgx` + `sqlc` + `River` + `Goose` as the single durable state + job infrastructure (zero Redis or extra brokers).
- Seed the real Vietnamese pilot umbrella (*"Công cụ số cho người kinh doanh online và doanh nghiệp nhỏ"*) and 4 pilot clusters with per-cluster configurable incumbent domains and operational safety defaults.
- Establish server-side session authentication and log redaction for all admin APIs before any content or API-budget controls are added.
- Stand up the Next.js App Router + Tailwind CSS (`output: 'standalone'`) frontend shell faithfully encoding the Stitch design tokens (`stitch_tech_editorial_seo_platform/l_i_gi_i_design_system.md`).

**Non-Goals:**
- Source adapters, DataForSEO integration, question extraction, or SEO scoring (Change 2: `discovery-and-seo-scoring`).
- AI provider clients, SSRF-safe fetcher, research reports, article generation, or QA loop (Change 3: `research-draft-and-qa`).
- Publishing jobs, `article_versions`, sitemap/RSS/JSON-LD, or full article detail pages (Change 4: `publishing-and-public-blog`).
- GSC sync, affiliate analytics, or Day 60/90 cluster decision dashboards (Change 5: `analytics-and-pilot-ops`).

## Decisions

### 1. Repository Layout (Modular Monolith + `web/`)
```text
query-forge/
+-- cmd/
|   +-- api/            # HTTP server (Chi)
|   +-- worker/         # River background worker process
|   +-- migrate/        # Goose + River migration runner CLI
|   +-- seed/           # Idempotent pilot site, 4 clusters, bootstrap admin CLI
+-- internal/
|   +-- config/         # Strict env parsing + validation
|   +-- db/             # pgxpool setup + sqlc generated code (internal/db/sqlc)
|   +-- jobs/           # River client setup + worker registry + smoke/health job
|   +-- auth/           # Argon2id hashing, opaque session tokens, middleware
|   +-- site/           # Site, cluster, and system_settings domain & HTTP handlers
|   +-- observability/  # slog JSON logger with header/field secret redaction
|   +-- httpserver/     # Chi router, CORS, request ID, recovery, healthz/readyz
+-- migrations/         # Goose SQL migrations (app schema)
+-- sql/
|   +-- queries/        # sqlc SQL query definitions
+-- web/                # Next.js App Router + TypeScript + Tailwind (standalone)
|   +-- src/app/        # Public shell (/) + Admin Studio shell (/admin/*)
|   +-- src/lib/        # Server/client API helpers
+-- docker/             # Slim multi-stage Dockerfiles (api/worker, web)
+-- docker-compose.yml  # Dev DB (`query-forge-db`) + optional full prod profile
+-- sqlc.yaml
+-- Makefile
+-- .env.example
```
- *Rationale:* Keeps all Go domain boundaries cleanly separated under `internal/` while sharing compiled database queries, models, and config between `cmd/api` and `cmd/worker`. Avoids microservice overhead.
- *Alternative considered:* Go SSR (`templ`) for public blog + Vite SPA for admin. Rejected because production runs on a separate server, Google Stitch produces Tailwind/HTML that ports directly to Next.js App Router, and Next.js gives unified React components plus App Router SEO primitives (`generateMetadata`, `sitemap.ts`, on-demand ISR).

### 2. Database & Job Queue: PostgreSQL 17 + `pgx` + `sqlc` + `River` + `Goose`
- **Database container:** `postgres:17-alpine`, container name `query-forge-db`, port published strictly as `127.0.0.1:5432:5432`.
- **Migrations:** Goose manages application SQL migrations in `migrations/`. River's own job tables are migrated cleanly via `rivermigrate` inside `cmd/migrate` so one command brings both app tables and River tables up to date.
- **Queries:** `sqlc` generates type-safe Go queries over `pgx/v5` (`pgxpool.Pool`), avoiding ORM magic and making transactional River enqueueing (`riverClient.InsertTx(ctx, tx, args, opts)`) first-class.
- *Alternative considered:* SQLite + custom job queue. Rejected now that rootless Docker provides real PostgreSQL 17 locally with exact production parity and full River capabilities (retries, backoff, uniqueness, scheduled jobs, transactional enqueue).

### 3. Initial Core Schema (`migrations/00001_foundation.sql`)
Core tables created in Change 1 (with `uuid` primary keys via `gen_random_uuid()`, `timestamptz` timestamps):
- `sites`: `id`, `slug` (unique), `name`, `domain`, `language` (`vi`), `country_code` (`VN`), `umbrella_description`, `is_active`, `created_at`, `updated_at`.
- `site_settings`: `site_id` (PK/FK -> `sites`), `auto_publish` (`boolean NOT NULL DEFAULT false`), `daily_publish_cap` (`int NOT NULL DEFAULT 5 CHECK (daily_publish_cap BETWEEN 1 AND 50)`), `target_daily_cadence_min` (`numeric(4,2) DEFAULT 1.0`), `target_daily_cadence_max` (`numeric(4,2) DEFAULT 1.5`), `hub_min_published_articles` (`int NOT NULL DEFAULT 5 CHECK (hub_min_published_articles >= 1)`), `daily_ai_budget_usd` (`numeric(10,4) NOT NULL DEFAULT 5.00`), `daily_serp_budget_usd` (`numeric(10,4) NOT NULL DEFAULT 2.00`), `per_job_ai_budget_usd` (`numeric(10,4) NOT NULL DEFAULT 1.00`), `updated_at`.
- `clusters`: `id`, `site_id` (FK -> `sites`), `slug`, `name`, `description`, `status` (`active | scale | watch | killed`), `incumbent_domains` (`text[] NOT NULL DEFAULT '{}'`), `min_published_articles` (`int NOT NULL DEFAULT 5`), `created_at`, `updated_at`, `UNIQUE(site_id, slug)`.
- `admin_users`: `id`, `email` (unique, normalized lowercase), `display_name`, `role` (`admin | editor`), `password_hash`, `is_active`, `created_at`, `updated_at`.
- `admin_sessions`: `id`, `admin_user_id` (FK -> `admin_users`), `token_hash` (unique SHA-256 of opaque 32-byte random token), `expires_at`, `revoked_at`, `ip_address`, `user_agent`, `created_at`.

*Seeded Pilot Data (`cmd/seed`, idempotent `ON CONFLICT DO NOTHING` / upsert):*
- Site: `slug='loi-giai-vn'`, `name='Lời Giải'`, `language='vi'`, `umbrella_description='Công cụ số cho người kinh doanh online và doanh nghiệp nhỏ'`.
- Clusters:
  1. `email-workspace` (`Email & Workspace`) — initial incumbents e.g. `tenten.vn`, `matbao.net`, `pavietnam.vn`, `inet.vn`
  2. `ban-hang-quoc-te` (`Bán hàng quốc tế`) — initial incumbents e.g. `pingpongx.com`, `payoneer.com`, `sapo.vn`, `haravan.com`
  3. `tu-dong-hoa` (`Tự động hóa văn phòng`) — initial incumbents e.g. `quantrimang.com`, `thegioididong.com`, `fptshop.com.vn`, `gitiho.com`
  4. `wordpress-hosting` (`WordPress & Hosting`) — initial incumbents e.g. `azdigi.com`, `vietnix.vn`, `matbao.net`, `tinohost.com`
- Bootstrap admin user created from `BOOTSTRAP_ADMIN_EMAIL` / `BOOTSTRAP_ADMIN_PASSWORD` when set (never hardcoded in repo).

### 4. Admin Authentication & Session Security
- **Password hashing:** `golang.org/x/crypto/argon2` (`Argon2id` with per-user random salt, encoded PHC string).
- **Session cookie:** Opaque 32-byte crypto-random token stored client-side in an `HttpOnly`, `SameSite=Lax`, `Path=/` cookie (`Secure=true` in production, configurable via `COOKIE_SECURE=false` for local HTTP `127.0.0.1` dev). Database stores only `SHA-256(token)`.
- **Next.js <-> Go Auth Proxy:** Next.js proxies `/api/*` requests (or calls the Go API server-side forwarding the session cookie) so browser requests stay same-origin during both dev (`127.0.0.1:8000`) and production, avoiding cross-site cookie issues.
- **Secret Redaction:** `internal/observability` wraps `log/slog` with a `ReplaceAttr` hook redacting keys matching `password`, `secret`, `token`, `cookie`, `authorization`, `api_key`, `dsn`, and `database_url`.

### 5. Frontend Shell & Stitch Token Fidelity
- Port exact color, spacing, radius, and typography tokens from `stitch_tech_editorial_seo_platform/l_i_gi_i_design_system.md` into Tailwind config + `next/font/google` (`Be Vietnam Pro`, `JetBrains Mono`) — replacing Stitch's prototype CDN Tailwind script with compiled Tailwind CSS.
- Public shell (`/`) renders the "Lời Giải" header, domain umbrella tagline, placeholder feed/status block, and footer links, querying cluster counts so clusters with `< 5` published articles are omitted from public hub nav.
- Admin shell (`/admin/login` + `/admin`) renders the QueryForge Studio 240px sidebar (`Pipeline`, `Biên tập`, `Vận hành`), site selector (`Lời Giải (vi)`), and a live foundation overview showing backend health, active site guardrails, and the 4 seeded clusters with inline incumbent-domain editing to exercise the full API <-> DB <-> UI loop end-to-end.

### 6. Testing Strategy
- **Unit tests (`go test ./...`):** Config validation, Argon2id hashing/verification, session token hashing/expiration, domain normalization, log redaction, guardrail validation.
- **Integration tests (against `query-forge-db` test database / schema):** Goose + River migrations, idempotent seed, transactional River job enqueue + rollback + retry execution, admin login/me/logout/401 enforcement, site & cluster CRUD + duplicate-slug 409 handling.
- **Web checks:** `npm run typecheck`, `npm run lint`, and `npm run build` (verifying `output: 'standalone'`).

## Risks / Trade-offs

- **Shared VPS disk/RAM usage during Docker builds and Next.js dev** -> Mitigation: Use `postgres:17-alpine`, `golang:1.23-alpine`, and `node:22-alpine`; bind dev servers to `127.0.0.1`; stop containers and prune unused Docker artifacts when idle.
- **Missing global `go`/`node` binaries on the dev VPS** -> Mitigation: Install pinned user-space Go and Node runtimes under `/home/orca/.local` (no root/`apt`), documented in `README.md` / `Makefile`.
- **Same-origin cookie behavior between Next.js (`:8000`) and Go API (`:8080`) in local dev** -> Mitigation: Use Next.js `rewrites` for `/api/:path* -> http://127.0.0.1:8080/api/:path*` so session cookies remain strictly same-origin on `127.0.0.1:8000`.
- **Stale `openspec/config.yaml` wording ("no Docker access")** -> Mitigation: Note during apply handoff to update `openspec/config.yaml` to reflect rootless Docker per `AGENTS.md`.

## Migration Plan

1. Start `query-forge-db` via `docker compose up -d db` (loopback `127.0.0.1:5432`).
2. Run `cmd/migrate up` to apply Goose application migrations and River queue migrations.
3. Run `cmd/seed` with `BOOTSTRAP_ADMIN_EMAIL` and `BOOTSTRAP_ADMIN_PASSWORD` to create the default site, 4 pilot clusters, safety defaults, and initial admin user.
4. Rollback strategy: `cmd/migrate down` cleanly reverts `00001_foundation.sql` in reverse FK order (`admin_sessions`, `admin_users`, `clusters`, `site_settings`, `sites`).
