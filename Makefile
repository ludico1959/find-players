GO ?= go
DB_URL ?= postgres://findplayers:findplayers@localhost:5432/findplayers?sslmode=disable

.PHONY: up down logs build test test-integration migrate-up migrate-down run-local

up:            ## sobe db + migrações + api
	docker compose up -d --build

down:          ## derruba os containers (mantém o volume do banco)
	docker compose down

logs:
	docker compose logs -f api

build:
	$(GO) build -o bin/api ./cmd/api

test:
	$(GO) test ./...

test-integration:  ## unitários + integração + contrato OpenAPI (make up antes)
	TEST_DATABASE_URL="$(DB_URL)" $(GO) test -count=1 ./...

migrate-up:
	docker compose run --rm migrate

migrate-down:
	docker compose run --rm migrate -path=/migrations -database="postgres://findplayers:findplayers@db:5432/findplayers?sslmode=disable" down 1

run-local:     ## roda a api fora do Docker (banco no Docker)
	DATABASE_URL="$(DB_URL)" JWT_SECRET="dev-only-secret-change-me-0123456789abcdef" \
		MAIL_DRIVER=log PUSH_DRIVER=log $(GO) run ./cmd/api
