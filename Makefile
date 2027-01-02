GOIMPORTS := $(shell go env GOPATH)/bin/goimports

# The certificate authorities this computer trusts, for `make backup`.
CA_FILE := /etc/ssl/cert.pem

.PHONY: build run test lint fmt generate tidy check test-pg up down scrape dev backup backup-check

build:
	go build ./...

run:
	go run ./cmd/api/

test:
	go test $(shell go list ./... | grep -v /node_modules/)
	cd web/app && npm test

## test-pg: run the API, auth, database, jobs, resume and scraper tests against a disposable pgvector Postgres (needs psql)
test-pg:
	@name=carrier-test-pg-$$$$; \
	trap 'docker rm -f $$name >/dev/null 2>&1' EXIT; \
	trap 'exit 130' HUP INT TERM; \
	docker run -d --rm --name $$name -e POSTGRES_PASSWORD=password -p 127.0.0.1:55432:5432 pgvector/pgvector:pg18 >/dev/null || exit 1; \
	tries=0; \
	until docker exec $$name pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1; do \
		tries=$$((tries + 1)); \
		[ $$tries -lt 60 ] || { echo "postgres did not become ready"; exit 1; }; \
		sleep 1; \
	done; \
	TEST_DATABASE_URL='postgres://postgres:password@127.0.0.1:55432/postgres?sslmode=disable' \
		go test -count=1 ./cmd/api ./internal/auth ./internal/database ./internal/jobs ./internal/resume ./internal/scraper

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

## backup: save the production database to backups/, without sign-in sessions
# pg_dump must be at least as new as the database: Neon runs Postgres 18.
# The container reads .env.production itself, so no value shows in `ps` or `docker
# inspect`. Each value is used exactly as written, minus one pair of quotes around it.
# The dump leaves the container only once it is complete.
# `wait` lets Ctrl-C stop it at once; the client goes first, or it could still start one.
backup:
	@umask 077; \
	name=carrier-backup-$$$$; \
	pid=; \
	failed='BACKUP FAILED: no backup was saved. Delete any backups/unfinished-* file by hand.'; \
	trap '[ -z "$$pid" ] || { kill -9 $$pid; wait $$pid; } 2>/dev/null; docker kill $$name >/dev/null 2>&1; [ -z "$$failed" ] || echo "$$failed" >&2' EXIT; \
	trap 'exit 130' HUP INT TERM; \
	mkdir -p backups && tmp=$$(mktemp backups/unfinished-XXXXXX) || exit 1; \
	docker run --rm --name $$name \
		--mount type=bind,src="$(CURDIR)/.env.production",dst=/settings,readonly \
		--mount type=bind,src="$(CA_FILE)",dst=/ca.pem,readonly \
		--mount type=bind,src="$(CURDIR)/$$tmp",dst=/dump \
		-e SSL_CERT_FILE=/ca.pem -e PGSSLROOTCERT=system -e PGSSLMODE=verify-full \
		pgvector/pgvector:pg18 bash -c ' \
			get() { sed -n "s/^$$1=//p" /settings | tail -n 1 | tr -d "\r" | sed -E "s/^([\"\x27])(.*)\1$$/\2/"; }; \
			export PGHOST="$$(get DB_HOST)" PGPORT="$$(get DB_PORT)" PGDATABASE="$$(get DB_NAME)"; \
			export PGUSER="$$(get DB_USER)" PGPASSWORD="$$(get DB_PASSWORD)"; \
			pg_dump --format=custom --exclude-table-data=public.sessions --file=/tmp/dump && cp /tmp/dump /dump' & \
	pid=$$!; \
	wait $$pid; code=$$?; \
	pid=; \
	[ $$code -eq 0 ] || exit 1; \
	file=backups/carrier-$$(date -u +%Y%m%d-%H%M%S)-$$$$.dump; \
	mv "$$tmp" "$$file" || exit 1; \
	failed=; \
	echo "Saved $$file"; \
	old=$$(find backups -maxdepth 1 -type f -name 'carrier-*.dump' -mmin +43200); \
	[ -z "$$old" ] || { echo "Older than 30 days, delete these by hand:"; echo "$$old"; }

## backup-check: restore the newest backup into a disposable Postgres and count its rows
# It has no network and keeps its data in memory, so nothing of the backup stays behind.
backup-check:
	@file=$$(ls backups/carrier-*.dump 2>/dev/null | tail -n 1); \
	[ -n "$$file" ] || { echo "no backup found in backups/" >&2; exit 1; }; \
	name=carrier-backup-check-$$$$; \
	trap 'docker kill $$name >/dev/null 2>&1' EXIT; \
	trap 'exit 130' HUP INT TERM; \
	docker run -d --rm --name $$name --network none --tmpfs /var/lib/postgresql \
		-e POSTGRES_PASSWORD=password pgvector/pgvector:pg18 >/dev/null || exit 1; \
	tries=0; \
	until docker exec $$name pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1; do \
		tries=$$((tries + 1)); \
		[ $$tries -lt 60 ] || { echo "postgres did not become ready"; exit 1; }; \
		sleep 1; \
	done; \
	docker exec -i $$name pg_restore -U postgres -d postgres --no-owner --no-acl --exit-on-error <"$$file" \
		|| { echo "BACKUP CHECK FAILED: $$file could not be restored" >&2; exit 1; }; \
	docker exec $$name psql -U postgres -qAtc 'SELECT FROM public.users, public.jobs LIMIT 0' >/dev/null \
		|| { echo "BACKUP CHECK FAILED: $$file has no users or jobs table" >&2; exit 1; }; \
	echo "Rows in $$file:"; \
	printf '%s\n' "SELECT format('SELECT %L, count(*) FROM %I', tablename, tablename) FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename \gexec" \
		| docker exec -i $$name psql -U postgres -v ON_ERROR_STOP=1 -At -F ' '
