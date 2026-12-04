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

FROM alpine:3.21
LABEL org.opencontainers.image.source="https://github.com/dphuong2103/query-forge"
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -u 1001 appuser \
 && mkdir -p /app/data/uploads \
 && chown -R appuser:appuser /app
WORKDIR /app
COPY --from=builder /out/api /app/api
COPY --from=builder /out/worker /app/worker
COPY --from=builder /out/migrate /app/migrate
COPY --from=builder /out/seed /app/seed
COPY --from=builder /out/handoff /app/handoff
COPY --from=builder /src/migrations /app/migrations
USER appuser
EXPOSE 8080
CMD ["/app/api"]
