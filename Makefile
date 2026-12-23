# Dream Social — developer commands. Requires Go 1.27+, Docker, Node 22.12+.
SHELL := /bin/bash
TEST_DATABASE_URL ?= postgres://test:test@127.0.0.1:55432/postgres?sslmode=disable
# Explicit package roots: ./... would also walk apps/web/node_modules (some npm packages ship Go files).
GO_PKGS := ./cmd/... ./internal/... ./api/... ./db/... ./apps/web/i18n ./scripts/licences ./scripts/trial
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/kittithon-p/dream-social/internal/app.Version=$(VERSION)

.PHONY: seed-test-users help dev-up dev-down test-db test test-unit lint vet fmt sqlc build web-install web-check migrate-up migrate-down migrate-status bootstrap run-api run-worker run-scheduler vuln check clean-cache

help: ## list targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "%-16s %s\n", $$1, $$2}'

dev-up: ## start postgres, redis and mailpit for local development
	docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d postgres redis mailpit

dev-down: ## stop local services
	docker compose -f docker-compose.yml -f docker-compose.dev.yml down

test-db: ## start a throw-away PostgreSQL 18 for integration tests on 127.0.0.1:55432
	@docker ps --format '{{.Names}}' | grep -q '^ds-test-pg$$' || docker run -d --rm --name ds-test-pg -e POSTGRES_USER=test -e POSTGRES_PASSWORD=test -p 127.0.0.1:55432:5432 postgres:18-alpine -c fsync=off -c synchronous_commit=off -c full_page_writes=off -c max_connections=300 >/dev/null
	@# over TCP: while the database is initialised a temporary server already answers on the socket
	@until docker exec ds-test-pg pg_isready -h 127.0.0.1 -U test >/dev/null 2>&1; do sleep 0.5; done; echo test database ready

test: test-db ## run every Go test (unit + PostgreSQL integration) with the race detector
	TEST_DATABASE_URL='$(TEST_DATABASE_URL)' go test -race -count=1 -timeout 30m $(GO_PKGS)

test-unit: ## run Go tests that need no database
	go test -race -count=1 -timeout 30m $(GO_PKGS)

fmt: ## format Go code
	gofmt -w cmd internal api db

vet: ## go vet
	go vet $(GO_PKGS)

lint: vet ## golangci-lint (+ vet)
	golangci-lint run $(GO_PKGS)

vuln: ## scan Go dependencies for known vulnerabilities
	go run golang.org/x/vuln/cmd/govulncheck@latest $(GO_PKGS)

sqlc: ## regenerate internal/store from db/queries
	sqlc generate

clean-cache: ## delete Go's build and test caches (race builds make them very large)
	go clean -cache -testcache

build: ## build all Go binaries into bin/
	CGO_ENABLED=0 go build -trimpath -ldflags='$(LDFLAGS)' -o bin/ ./cmd/...

notices: ## write the third-party notices of both images into var/licenses and refresh the web copies of LICENSE/NOTICE
	cp LICENSE.md NOTICE apps/web/licenses/
	mkdir -p var/licenses
	go run ./scripts/licences -out var/licenses/THIRD_PARTY_NOTICES-go
	cd apps/web && node scripts/notices.mjs ../../var/licenses/THIRD_PARTY_NOTICES-web

web-install: ## install web dependencies
	cd apps/web && npm ci

web-check: ## lint, typecheck, test and build the web app
	cd apps/web && npm run lint && npm run typecheck && npm test && npm run build

migrate-up: ## apply migrations (loads .env)
	set -a; source ./.env; set +a; go run ./cmd/api migrate up

migrate-down: ## revert one migration
	set -a; source ./.env; set +a; go run ./cmd/api migrate down

migrate-status: ## show migration state
	set -a; source ./.env; set +a; go run ./cmd/api migrate status

bootstrap: ## create the first owner and workspace from BOOTSTRAP_* in .env
	set -a; source ./.env; set +a; go run ./cmd/api bootstrap

seed-test-users: ## create role-based test users via the invitation flow (dev only; needs api, worker, scheduler, Mailpit)
	set -a; source ./.env; set +a; node scripts/dev/seed-test-users.mjs

run-api: ## run the API locally (loads .env)
	set -a; source .env; set +a; go run ./cmd/api serve

run-worker: ## run the worker locally
	set -a; source .env; set +a; go run ./cmd/worker

run-scheduler: ## run the scheduler locally
	set -a; source .env; set +a; go run ./cmd/scheduler

check: vet test web-check ## full pre-merge gate