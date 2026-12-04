#!/usr/bin/env bash
# Production rollout script for Hỏi Đúng Chỗ (QueryForge) on 14.225.211.50.
# Strictly isolated to /opt/query-forge and compose project "query-forge".
# NEVER touches any other containers, volumes, networks, or nginx-gateway on the VPS.
set -euo pipefail

APP_DIR="/opt/query-forge"
COMPOSE_FILE="${APP_DIR}/docker-compose.prod.yml"

cd "$APP_DIR"

if [[ ! -f "${APP_DIR}/.env" ]]; then
  echo "ERROR: ${APP_DIR}/.env is missing. Create it before deploying." >&2
  exit 1
fi

export GO_IMAGE="${GO_IMAGE:-ghcr.io/dphuong2103/query-forge-go:latest}"
export WEB_IMAGE="${WEB_IMAGE:-ghcr.io/dphuong2103/query-forge-web:latest}"

echo "=== [1/5] Pulling query-forge images ==="
docker compose -f "$COMPOSE_FILE" pull api worker web

echo "=== [2/5] Ensuring query-forge-db is running & healthy ==="
docker compose -f "$COMPOSE_FILE" up -d db
for i in $(seq 1 30); do
  if docker inspect --format '{{.State.Health.Status}}' query-forge-db 2>/dev/null | grep -q "healthy"; then
    break
  fi
  sleep 2
done

echo "=== [3/5] Running database migrations & idempotent seed ==="
docker compose -f "$COMPOSE_FILE" run --rm --no-deps api /app/migrate up
docker compose -f "$COMPOSE_FILE" run --rm --no-deps api /app/seed

echo "=== [4/5] Starting query-forge api, worker, and web ==="
docker compose -f "$COMPOSE_FILE" up -d --remove-orphans api worker web

echo "=== [5/5] Verifying query-forge health ==="
for i in $(seq 1 20); do
  if curl -fsS http://127.0.0.1:8100/backend-readyz >/dev/null 2>&1 \
     && curl -fsS http://127.0.0.1:8100/ >/dev/null 2>&1; then
    echo "query-forge is healthy on 127.0.0.1:8100 (and http://query-forge-web:8000 on nginx-network)!"
    break
  fi
  if [[ "$i" -eq 20 ]]; then
    echo "ERROR: Health check timed out for query-forge" >&2
    docker compose -f "$COMPOSE_FILE" logs --tail=60 api web >&2
    exit 1
  fi
  sleep 2
done

# Clean up ONLY old unused query-forge images (never touches other projects' images)
docker image prune -f --filter "label=org.opencontainers.image.source=https://github.com/dphuong2103/query-forge" >/dev/null || true

docker compose -f "$COMPOSE_FILE" ps
