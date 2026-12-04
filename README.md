# Query Forge ("Hỏi Đúng Chỗ" + QueryForge Studio)

AI-assisted, human-reviewed Vietnamese SEO editorial engine targeting the domain umbrella:
**"Công cụ số cho người kinh doanh online và doanh nghiệp nhỏ"** (`/email-workspace/`, `/ban-hang-quoc-te/`, `/tu-dong-hoa/`, `/wordpress-hosting/`).

## Architecture

- **Backend & Worker:** Go modular monolith (`cmd/api`, `cmd/worker`, `cmd/migrate`, `cmd/seed`) using Chi, PostgreSQL 17, `pgx/v5`, `sqlc`, `River` (transactional Postgres job queue), and `Goose` migrations.
- **Public Blog & Admin UI:** Next.js App Router, TypeScript, Tailwind CSS (`web/`, standalone output).
- **Database:** PostgreSQL 17 (`postgres:17-alpine`, container `query-forge-db`).

## Local Development (Loopback Only)

All local dev services bind strictly to `127.0.0.1` on allowed ports (`5432` Postgres, `8080` Go API, `8000` Next.js Web):

```bash
# 1. Configure environment
cp .env.example .env

# 2. Start PostgreSQL 17 via rootless Docker Compose
make db-up

# 3. Apply River + Goose database migrations
make migrate-up

# 4. Seed default Vietnamese site, 4 pilot clusters, safety guardrails, and bootstrap admin
make seed

# 5. Run Go tests (unit + integration)
make test

# 6. Run services (in separate terminals)
make api        # listens on 127.0.0.1:8080
make worker     # runs River background jobs
make web-dev    # listens on 127.0.0.1:8000 (proxies /api/* to 127.0.0.1:8080)
```

### Verification Commands

```bash
# Go tests with race detector
make test

# Web typecheck, lint, and standalone production build
make web-build

# Health checks (when API is running)
curl -sf http://127.0.0.1:8080/healthz
curl -sf http://127.0.0.1:8080/readyz
```

## PostgreSQL Backup & Restore

```bash
# Backup (dev rootless Docker container query-forge-db)
docker exec query-forge-db pg_dump -U queryforge -Fc queryforge > backup-$(date +%Y%m%d).dump

# Restore into a fresh database
cat backup-YYYYMMDD.dump | docker exec -i query-forge-db pg_restore -U queryforge -d queryforge --clean --if-exists
```

## LLM Execution Modes (Zero-API-Key Default)

- **Default (`handoff`):** No LLM API key is required. Every LLM step (`query_mapping`, `scoring_classifiers`, `research`, `draft`, `qa`) generates a self-contained Markdown **Prompt Pack** with an embedded `job_id`, required schema, and SSRF-safely fetched official source excerpts. Copy or download `.md` from `/admin/handoff` into your own chat app (Claude / ChatGPT / Gemini) or run interactively in Claude Code / Codex, then paste the result back for strict server-side validation (`job_id` match, schema check, citation URL allowlist, and deterministic QA). Batch packs support up to 20 topics for `query_mapping` and `scoring_classifiers`, preserving `[AI Est]` provenance labels.
- **Optional (`api`, OFF by default):** Direct Anthropic / OpenAI / Gemini API adapters can be enabled per step in `/admin/costs` only when a corresponding API key is configured, subject to per-job and daily USD budget caps.
- **Strict compliance:** Consumer subscription products are never automated (no headless CLI cron invocation, no browser cookies/session tokens, no chat web UI scraping).
- **Local interactive terminal script (`scripts/handoff.sh` + `cmd/handoff`):**
  ```bash
  # Interactive TTY-only flow: exports prompt file -> opens interactive claude/codex/gemini/manual -> validates & imports output file into DB
  ./scripts/handoff.sh --tool claude
  # Or run individual steps manually:
  make handoff-export   # writes ./handoff/prompts/<step>-<shortid>.md (with exact target output path)
  make handoff-import   # validates job_id/schema/citations in ./handoff/outputs/* and stores into PostgreSQL
  ```

## Implemented Routes

- **Public Blog ("Hỏi Đúng Chỗ", port `8000`):** `/`, `/[cluster]` (paginated, `noindex, follow` < 5 articles), `/[cluster]/[slug]` (with moderated reader Discussion), `/the/[tag]` (`noindex, follow`), `/tim-kiem` (`noindex, follow`), `/gioi-thieu`, `/chinh-sach-bien-tap`, `/cong-khai-tiep-thi`, `/chinh-sach-bao-mat`, `/lien-he`, `/sitemap.xml`, `/robots.txt`, `/rss.xml`, `POST /api/revalidate`
- **QueryForge Studio Admin (`/admin/*`):** `/admin/login`, `/admin/sources`, `/admin/topics`, `/admin/handoff`, `/admin/research`, `/admin/articles`, `/admin/schedule`, `/admin/clusters`, `/admin/jobs`, `/admin/costs`, `/admin/settings`

## Production Deployment (Separate Server)

On a dedicated Docker-capable production server, configure `.env` with strong secrets (`COOKIE_SECURE=true`, production `DATABASE_URL`) and run:

```bash
docker compose --profile prod up -d --build
docker compose --profile prod exec api /app/migrate up
docker compose --profile prod exec api /app/seed
```

## Notes

- [Switching agy accounts](docs/agy-accounts.md)
