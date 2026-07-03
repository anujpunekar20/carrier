GOIMPORTS := $(shell go env GOPATH)/bin/goimports

.PHONY: build run test lint fmt generate tidy check up down scrape dev lint-web fmt-web

build:
	go build ./...

run:
	go run ./cmd/api/

test:
	go test $(shell go list ./... | grep -v /node_modules/)

lint:
	golangci-lint run
	cd web/app && npm run lint

fmt:
	$(GOIMPORTS) -w .
	cd web/app && npm run format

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

lint-web:
	cd web/app && npm run lint

fmt-web:
	cd web/app && npm run format
