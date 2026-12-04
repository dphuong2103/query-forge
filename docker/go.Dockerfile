FROM golang:alpine AS builder
ENV GOTOOLCHAIN=auto
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/seed ./cmd/seed \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/handoff ./cmd/handoff

# Debian bookworm-slim + Node 22 provides glibc compatibility for native AI CLI
# binaries (Antigravity CLI, Codex, Claude Code) while staying compact.
FROM node:22-bookworm-slim
LABEL org.opencontainers.image.source="https://github.com/dphuong2103/query-forge"
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates tzdata git curl bubblewrap \
 && rm -rf /var/lib/apt/lists/* \
 && npm install -g --no-fund --no-audit @openai/codex @anthropic-ai/claude-code \
 && npm cache clean --force \
 && curl -fsSL https://antigravity.google/cli/install.sh | bash -s -- -d /usr/local/bin \
 && chmod 755 /usr/local/bin/agy \
 && useradd -m -u 1001 -s /bin/bash appuser \
 && mkdir -p /app/data/uploads /app/data/cli-auth \
 && chown -R appuser:appuser /app
WORKDIR /app
COPY --from=builder /out/api /app/api
COPY --from=builder /out/worker /app/worker
COPY --from=builder /out/migrate /app/migrate
COPY --from=builder /out/seed /app/seed
COPY --from=builder /out/handoff /app/handoff
COPY --from=builder /src/migrations /app/migrations
COPY --from=builder /src/skills /app/skills
ENV CLI_HOME=/app/data/cli-auth
USER appuser
EXPOSE 8080
CMD ["/app/api"]
