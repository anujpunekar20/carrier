GOIMPORTS := $(shell go env GOPATH)/bin/goimports

.PHONY: build run test lint fmt generate tidy check test-pg up down scrape dev

build:
	go build ./...

run:
	go run ./cmd/api/

test:
	go test $(shell go list ./... | grep -v /node_modules/)
	cd web/app && npm test

## test-pg: run the API, auth, database, jobs and resume tests against a disposable pgvector Postgres
test-pg:
	@name=carrier-test-pg-$$$$; \
	trap 'docker rm -f $$name >/dev/null 2>&1' EXIT; \
	trap 'exit 130' HUP INT TERM; \
	docker run -d --rm --name $$name -e POSTGRES_PASSWORD=password -p 127.0.0.1:55432:5432 pgvector/pgvector:pg17 >/dev/null || exit 1; \
	tries=0; \
	until docker exec $$name pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1; do \
		tries=$$((tries + 1)); \
		[ $$tries -lt 60 ] || { echo "postgres did not become ready"; exit 1; }; \
		sleep 1; \
	done; \
	TEST_DATABASE_URL='postgres://postgres:password@127.0.0.1:55432/postgres?sslmode=disable' \
		go test -count=1 ./cmd/api ./internal/auth ./internal/database ./internal/jobs ./internal/resume

lint:
	golangci-lint run
	cd web/app && npm run lint

fmt:
	$(GOIMPORTS) -w .
	cd web/app && npm run format

gen:
	GOTOOLCHAIN=go1.26.12 go generate ./internal/ent/...

tidy:
	go mod tidy

## check: format, lint, and test in sequence — use before committing
check: fmt lint test

up:
	docker compose up -d --build

down:
	docker compose down

scrape:
	docker compose --profile scraper run --rm --build scraper

dev:
	cd web/app && npm run dev
