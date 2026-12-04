# Proposal

## Why

QueryForge ("Lời Giải" public site + "QueryForge Studio" admin) needs a reliable, low-footprint technical foundation before building the discovery, research, drafting, publishing, and analytics stages of the Vietnamese SEO editorial engine. Establishing the Go modular monolith, PostgreSQL schema and durable job queue, admin authentication, seeded pilot site/cluster configuration, and Next.js web shell first lets Changes 2-5 plug directly into tested infrastructure without rework.

## What Changes

- Initialize the Go modular monolith (`cmd/api` and `cmd/worker` sharing `internal/`) using Chi, PostgreSQL 17, `pgx`, `sqlc`, `River` (transactional Postgres job queue), and `Goose` migrations.
- Add rootless-compatible local development and production Docker Compose configuration (`query-forge-db` using `postgres:17-alpine`), environment templates, health endpoints, and automated unit/integration test harnesses.
- Create the multi-site and cluster configuration foundation (`sites`, `clusters`, `system_settings`, `admin_users`, `admin_sessions`) seeded with the initial Vietnamese pilot site under the umbrella *"Công cụ số cho người kinh doanh online và doanh nghiệp nhỏ"* and the 4 pilot clusters (`/email-workspace/`, `/ban-hang-quoc-te/`, `/tu-dong-hoa/`, `/wordpress-hosting/`), each with configurable incumbent domains and operational safety defaults (`auto_publish = false`, daily publish cap `<= 5`, hub minimum depth `>= 5`).
- Implement authenticated administrative access with server-side session cookies, Argon2id password hashing, secret redaction in structured logs, and admin route protection.
- Initialize the Next.js (App Router, TypeScript, Tailwind CSS, `output: 'standalone'`) web application shell (`web/`) embedding the Stitch design tokens (`Be Vietnam Pro`, `JetBrains Mono`, `Lời Giải` public palette and `QueryForge Studio` admin palette) and authenticated admin layout shell.
- **Out of scope (deferred to Changes 2-5):** Automated source adapters & SEO scoring (`discovery-and-seo-scoring`), AI research/drafting/QA (`research-draft-and-qa`), publishing workflow & full public editorial pages (`publishing-and-public-blog`), and GSC/affiliate analytics & pilot ops dashboards (`analytics-and-pilot-ops`).

## Capabilities

### New Capabilities
- `platform-runtime`: Core Go API and River background worker processes, PostgreSQL 17 persistence, Goose schema migrations, structured logging, health/readiness endpoints, and Docker Compose deployment topology.
- `site-cluster-config`: Multi-site configuration (`sites`), topic cluster registry (`clusters` with per-cluster configurable incumbent domains and activation thresholds), and operational safety settings seeded for the 90-day Vietnamese pilot.
- `admin-auth`: Server-side administrative authentication, secure password storage, session lifecycle, route protection, and log secret redaction.
- `web-app-shell`: Next.js App Router + Tailwind CSS standalone frontend shell carrying the Stitch design system tokens for both the public publication ("Lời Giải") and the authenticated admin workspace ("QueryForge Studio").

### Modified Capabilities
<!-- None: greenfield repository with no existing specs. -->

## Impact

- **Repository layout:** Establishes root Go module (`go.mod`, `cmd/api`, `cmd/worker`, `internal/`, `migrations/`, `sql/`), Next.js app (`web/`), and `docker-compose.yml` / `.env.example` / `Makefile`.
- **Database & Jobs:** Provisions PostgreSQL 17 with Goose migrations and River's transactional job queue schema (no Redis or external message broker required).
- **Local Dev & Production Parity:** Dev servers bind strictly to `127.0.0.1` on non-conflicting ports (`5432` Postgres, `8080` Go API, `8000` Next.js); production deploys via standalone Docker Compose images on a separate server.
- **Downstream Changes:** Unblocks `discovery-and-seo-scoring`, `research-draft-and-qa`, `publishing-and-public-blog`, and `analytics-and-pilot-ops`.
