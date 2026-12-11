# Loads backend/.env when present (KEY=value lines).
-include .env
export

.PHONY: dev run test test-unit lint sqlc seed build

dev: ## run the API with live reload on :8080
	go run github.com/air-verse/air@v1.62.0

run:
	go run ./cmd/api

test: ## unit + integration tests (needs Docker for testcontainers)
	go test ./...

test-unit:
	SKIP_INTEGRATION=1 go test ./...

lint:
	go vet ./...
	go run honnef.co/go/tools/cmd/staticcheck@latest ./...

sqlc: ## regenerate internal/db from queries/*.sql
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.26.0 generate

seed: ## fill the dev database with sample data (refuses in production)
	go run ./cmd/seed

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/api ./cmd/api
