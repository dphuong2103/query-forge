SHELL := /usr/bin/env bash
export PATH := /home/orca/.local/bin:$(PATH)

-include .env
export

.PHONY: db-up db-down migrate-up migrate-down seed sqlc test api worker web-dev web-build brand covers handoff-list handoff-export handoff-import handoff-run

db-up:
	docker compose up -d db

db-down:
	docker compose down

migrate-up:
	go run ./cmd/migrate up

migrate-down:
	go run ./cmd/migrate down

seed:
	go run ./cmd/seed

sqlc:
	sqlc generate

test:
	go test -race ./cmd/... ./internal/...

api:
	go run ./cmd/api

worker:
	go run ./cmd/worker

web-dev:
	cd web && npm run dev

web-build:
	cd web && npm run typecheck && npm run lint && npm run build

brand:
	node scripts/assets/generate-brand.mjs

covers:
	node scripts/assets/generate-covers.mjs && node scripts/assets/generate-media.mjs

handoff-list:
	go run ./cmd/handoff list

handoff-export:
	go run ./cmd/handoff export --dir ./handoff

handoff-import:
	go run ./cmd/handoff import --dir ./handoff

handoff-run:
	./scripts/handoff.sh
