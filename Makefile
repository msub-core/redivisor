# Redivisor — developer Makefile.
#
# Targets are intentionally thin wrappers around the underlying toolchain so
# CI and local development stay in sync.

SHELL          := /usr/bin/env bash
.SHELLFLAGS    := -eu -o pipefail -c
.DEFAULT_GOAL  := help

# Build-time metadata injected into the binary.
VERSION        ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT         ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_DATE     ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS        := -s -w \
                  -X github.com/lee101570/redivisor/internal/buildinfo.version=$(VERSION) \
                  -X github.com/lee101570/redivisor/internal/buildinfo.commit=$(COMMIT) \
                  -X github.com/lee101570/redivisor/internal/buildinfo.date=$(BUILD_DATE)

BIN_DIR        := bin
BINARY         := $(BIN_DIR)/redivisor

GO             ?= go
GOFLAGS        ?=
TESTFLAGS      ?= -race -count=1

WEB_DIR        := web
WEB_DIST       := internal/webui/dist
PNPM           ?= pnpm

##@ General

.PHONY: help
help: ## Show this help.
	@awk 'BEGIN {FS = ":.*##"; printf "Usage: make \033[36m<target>\033[0m\n"} \
	      /^[a-zA-Z0-9_.-]+:.*##/ { printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2 } \
	      /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) }' $(MAKEFILE_LIST)

##@ Build

.PHONY: tidy
tidy: ## go mod tidy
	$(GO) mod tidy

.PHONY: build
build: web ## Build the redivisor binary into ./bin (web first, then Go)
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) -trimpath -ldflags '$(LDFLAGS)' -o $(BINARY) ./cmd/redivisor

.PHONY: build-go
build-go: ## Build only the Go binary (uses whatever dashboard bundle is on disk)
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) -trimpath -ldflags '$(LDFLAGS)' -o $(BINARY) ./cmd/redivisor

.PHONY: web
web: ## Build the web dashboard into internal/webui/dist
	@command -v $(PNPM) >/dev/null 2>&1 || { \
	  echo "pnpm is required to build the dashboard. See https://pnpm.io/installation"; \
	  exit 1; \
	}
	$(PNPM) --dir $(WEB_DIR) install --frozen-lockfile
	$(PNPM) --dir $(WEB_DIR) build
	@# vite's emptyOutDir wipes the embed target — restore the .gitkeep so
	@# go:embed still has something to point at on a fresh checkout.
	@touch $(WEB_DIST)/.gitkeep

.PHONY: web-dev
web-dev: ## Run the Vite dev server (proxies /api to REDIVISOR_API_ORIGIN or :8080)
	$(PNPM) --dir $(WEB_DIR) dev

.PHONY: run
run: ## Run `redivisor` directly with `go run`
	$(GO) run ./cmd/redivisor

.PHONY: clean
clean: ## Remove build artifacts (binary, coverage, web dist)
	rm -rf $(BIN_DIR) dist coverage.out coverage.html
	find $(WEB_DIST) -mindepth 1 ! -name .gitkeep -delete 2>/dev/null || true

##@ Quality

.PHONY: fmt
fmt: ## Format Go sources with gofmt
	$(GO) fmt ./...

.PHONY: vet
vet: ## go vet
	$(GO) vet ./...

.PHONY: test
test: ## Run unit tests with the race detector
	$(GO) test $(TESTFLAGS) ./...

.PHONY: cover
cover: ## Run tests with coverage output
	$(GO) test $(TESTFLAGS) -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out | tail -1

.PHONY: lint
lint: ## Run golangci-lint (must be installed locally)
	@command -v golangci-lint >/dev/null 2>&1 || { \
	  echo "golangci-lint is not installed. See https://golangci-lint.run/usage/install/"; \
	  exit 1; \
	}
	golangci-lint run

.PHONY: check
check: fmt vet test ## Quick pre-push gate: fmt, vet, test
