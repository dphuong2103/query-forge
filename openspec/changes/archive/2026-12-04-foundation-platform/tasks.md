# Tasks

## 1. Local Toolchain, Docker Compose & Go Module Scaffold

- [x] 1.1 Ensure user-space Go (`>= 1.23`), Node.js (`>= 22`), `sqlc`, and `goose` tooling are available under `/home/orca/.local` (without `sudo`/`apt`), initialize `go.mod`, `.env.example`, and `Makefile`, and verify `go version`, `node -v`, `sqlc version`, and `go test ./...` succeed cleanly.
- [x] 1.2 Create `docker-compose.yml` (with `query-forge-db` running `postgres:17-alpine` bound strictly to `127.0.0.1:5432:5432`, plus production profile definitions) and slim multi-stage Dockerfiles under `docker/`, and verify `docker compose up -d db` starts healthy on `127.0.0.1:5432`.
- [x] 1.3 Implement `internal/config` (strict env validation, fail-fast on missing `DATABASE_URL` or session secret, loopback-only defaults) and `internal/observability` (JSON `slog` logger with secret/header redaction), and verify unit tests confirm missing-config failure and redaction of passwords, tokens, cookies, and DSNs.

## 2. Database Schema, Migrations, `sqlc`, River & Seed CLI

- [x] 2.1 Write `migrations/00001_foundation.sql` (`sites`, `site_settings`, `clusters`, `admin_users`, `admin_sessions` with constraints and rollback `Down` statements) and implement `cmd/migrate` running both Goose migrations and `rivermigrate`, verifying `cmd/migrate up`, repeated `up` idempotency, `down`, and re-`up` against `query-forge-db`.
- [x] 2.2 Configure `sqlc.yaml` and write `sql/queries/*.sql` for sites, settings, clusters, admin users, and admin sessions, generate `internal/db/sqlc`, and verify `sqlc generate` produces zero diffs and `go build ./...` compiles cleanly.
- [x] 2.3 Implement `internal/jobs` (River client, worker registry, bounded retry/backoff defaults, and a foundation smoke/ping job) plus `cmd/worker` with graceful `SIGINT`/`SIGTERM` shutdown, and verify integration tests cover durable execution after restart, transactional enqueue rollback, and retry-to-discard behavior.
- [x] 2.4 Implement `cmd/seed` to idempotently seed the default Vietnamese site (`Lời Giải`, umbrella *"Công cụ số cho người kinh doanh online và doanh nghiệp nhỏ"*), default `site_settings` (`auto_publish=false`, `daily_publish_cap=5`, cadence `1.0-1.5`, `hub_min_published_articles=5`, positive budget caps), the 4 pilot clusters (`email-workspace`, `ban-hang-quoc-te`, `tu-dong-hoa`, `wordpress-hosting`) with initial incumbent domains, and the bootstrap admin user from env vars, and verify running `cmd/seed` twice succeeds with no duplicate rows.

## 3. Admin Authentication & Site/Cluster API

- [x] 3.1 Implement `internal/auth` (Argon2id password hashing/verification, SHA-256 hashed opaque session tokens, `HttpOnly`/`SameSite=Lax` cookie helpers, login/me/logout handlers, and auth middleware), and verify unit and integration tests cover valid login, generic `401` on invalid credentials, logout revocation, expired session rejection, and `401` on unauthenticated `/api/admin/*` requests.
- [x] 3.2 Implement `internal/site` domain logic and HTTP handlers (`GET /api/admin/sites`, `PATCH /api/admin/sites/{id}/settings`, `GET /api/admin/clusters`, `POST /api/admin/clusters`, `PATCH /api/admin/clusters/{id}`, plus public read `GET /api/public/site-nav` returning site umbrella and only hubs with `>= hub_min_published_articles`), and verify integration tests cover incumbent domain normalization/persistence, duplicate slug `409`, invalid guardrail `400`, and under-threshold hub filtering.
- [x] 3.3 Implement `internal/httpserver` and `cmd/api` (Chi router, request ID, panic recovery, structured request logging with redaction, `GET /healthz`, `GET /readyz`, graceful shutdown, default bind `127.0.0.1:8080`), and verify tests confirm `200` on `/healthz` and `/readyz` when DB is up and `503` on `/readyz` when DB is unreachable.

## 4. Next.js Web App Shell (Public "Lời Giải" & Admin "QueryForge Studio")

- [x] 4.1 Initialize `web/` (Next.js App Router, TypeScript, Tailwind CSS, `output: 'standalone'`, dev server script bound to `127.0.0.1:8000`, `/api/:path*` rewrite to `127.0.0.1:8080`) encoding the Stitch design tokens (`#FAFAF9`, `#F8FAFC`, `#0F766E`, `#D97706`, `#15803D`, `#B91C1C`, `Be Vietnam Pro`, `JetBrains Mono`) with `<html lang="vi">`, and verify `npm run typecheck && npm run lint && npm run build` succeed.
- [x] 4.2 Build the public "Lời Giải" shell (`/` root layout, header, domain umbrella tagline *"Công cụ số cho người kinh doanh online và doanh nghiệp nhỏ"*, trust footer links, and dynamic hub nav driven by `/api/public/site-nav` that hides clusters with `< 5` published articles), and verify rendered HTML contains `lang="vi"`, the umbrella text, and zero under-threshold hub links when clusters have `0` articles.
- [x] 4.3 Build the authenticated QueryForge Studio admin shell (`/admin/login` form + `/admin` protected layout redirecting unauthenticated visitors to `/admin/login`, 240px sidebar with `Pipeline`/`Biên tập`/`Vận hành` navigation, active site selector, backend health indicator, safety guardrails summary, and cluster incumbent-domain editor wired to `PATCH /api/admin/clusters/{id}`), and verify login, redirect protection, logout, and incumbent-domain update work end-to-end against `cmd/api`.

## 5. End-to-End Verification & Developer Documentation

- [x] 5.1 Document local setup, rootless Docker Postgres usage, migration/seed commands, loopback ports (`5432`, `8080`, `8000`), and production Docker Compose deployment in `README.md`, and verify every documented command executes cleanly from a fresh DB state.
- [x] 5.2 Run the full verification suite (`go test -race ./...`, `cd web && npm run typecheck && npm run lint && npm run build`, and live smoke checks on `127.0.0.1:8080/healthz`, `127.0.0.1:8080/readyz`, `127.0.0.1:8000/`, and `127.0.0.1:8000/admin`), then stop any dev servers started for verification.
