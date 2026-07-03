GOIMPORTS := $(shell go env GOPATH)/bin/goimports

.PHONY: build run test lint fmt generate tidy check up down scrape dev

build:
	go build ./...

run:
	go run ./cmd/api/

test:
	go test ./...

lint:
	golangci-lint run

fmt:
	$(GOIMPORTS) -w .

gen:
	go generate ./internal/ent/...

tidy:
	go mod tidy

## check: format, lint, and test in sequence — use before committing
check: fmt lint test

up:
	docker compose up -d --build

down:
	docker compose down

scrape:
	docker compose --profile scraper run --rm scraper

dev:
	cd web/app && npm run dev
