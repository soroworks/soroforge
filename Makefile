# SoroForge development tasks.
#
# `make help` lists everything.

BINARY      := soroforge
CMD         := ./cmd/soroforge
BIN_DIR     := bin
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS     := -s -w -X main.version=$(VERSION)

# golangci-lint version. Keep in sync with the lint job in .github/workflows/ci.yml.
GOLANGCI_LINT_VERSION := v2.14.0
GOLANGCI_LINT         := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

# Matches the docker-compose service; override for another database.
DATABASE_URL ?= postgres://soroforge:soroforge@localhost:5432/soroforge?sslmode=disable

.DEFAULT_GOAL := help

.PHONY: help
## Show this help
help:
	@awk ' \
		/^## / { desc = substr($$0, 4); next } \
		/^[a-zA-Z0-9_-]+:/ { \
			name = substr($$0, 1, index($$0, ":") - 1); \
			if (match($$0, /## /)) { \
				printf "  \033[36m%-18s\033[0m %s\n", name, substr($$0, RSTART + 3); \
				desc = ""; \
				next; \
			} \
			if (desc != "") { printf "  \033[36m%-18s\033[0m %s\n", name, desc } \
			desc = ""; \
			next \
		} \
		{ desc = "" } \
	' $(MAKEFILE_LIST)

. PHONY: build
## Build the binary into bin/
build:
	@mkdir -p $(BIN_DIR)
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(BINARY) $(CMD)

.PHONY: install
## Install the binary into GOPATH/bin
install:
	go install -trimpath -ldflags "$(LDFLAGS)" $(CMD)

.PHONY: test
## Run all tests (no network or database required)
test:
	go test ./...

.PHONY: test-race
## Run tests with the race detector
test-race:
	go test -race ./...

.PHONY: cover
## Run tests and open a coverage report
cover:
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out

.PHONY: cover-report
## Print per-package coverage as CI reports it (excludes test helpers)
cover-report:
	go test -coverprofile=coverage.out ./...
	@scripts/coverage.sh coverage.out

.PHONY: test-integration
## Run tests including the Postgres integration suite
test-integration:
	TEST_DATABASE_URL="$(DATABASE_URL)" go test ./... -count=1

.PHONY: test-live
## Run the read-only smoke tests against live Stellar testnet
test-live:
	SOROFORGE_LIVE=1 go test ./internal/stellar/ -run Live -v -count=1

.PHONY: test-e2e
## Run the deploy/upgrade end-to-end test against a local quickstart network (see internal/e2e/README.md)
test-e2e:
	go test -tags e2e ./internal/e2e/ -count=1 -v

.PHONY: fmt
## Format the code
fmt:
	gofmt -w .

.PHONY: vet
## Run go vet
vet:
	go vet ./...

.PHONY: lint
## Run golangci-lint at the version CI pins (.golangci.yml)
lint:
	$(GOLANGCI_LINT) run ./...

.PHONY: check
check: fmt vet test ## Format, vet, and test — run before opening a PR

.PHONY: tidy
tidy: ## Tidy go.mod and go.sum
	go mod tidy

.PHONY: up
up: ## Start Postgres via docker compose
	docker compose up -d

.PHONY: down
down: ## Stop Postgres
	docker compose down

.PHONY: reset-db
reset-db: ## Destroy the Postgres volume and start fresh (deletes all history)
	docker compose down -v
	docker compose up -d

.PHONY: migrate-up
migrate-up: build ## Apply pending migrations
	DATABASE_URL="$(DATABASE_URL)" $(BIN_DIR)/$(BINARY) migrate up

.PHONY: migrate-down
migrate-down: build ## Revert the most recent migration
	DATABASE_URL="$(DATABASE_URL)" $(BIN_DIR)/$(BINARY) migrate down

.PHONY: migrate-version
migrate-version: build ## Show the current schema version
	DATABASE_URL="$(DATABASE_URL)" $(BIN_DIR)/$(BINARY) migrate version

.PHONY: docker-build
docker-build: ## Build the Docker image
	docker build --build-arg VERSION=$(VERSION) -t $(BINARY):$(VERSION) -t $(BINARY):latest .

.PHONY: clean
clean: ## Remove build output
	rm -rf $(BIN_DIR) coverage.out
