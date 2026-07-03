GOIMPORTS := $(shell go env GOPATH)/bin/goimports

.PHONY: build run test lint fmt generate tidy check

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
