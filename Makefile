# FDI IIoT Gateway — top-level Makefile
# Convention: each target is idempotent and prints what it's doing.

SHELL          := /usr/bin/env bash
.SHELLFLAGS    := -eu -o pipefail -c
.DEFAULT_GOAL  := help

# ---- Versioning ------------------------------------------------------------
VERSION        ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT         ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_DATE     ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

# ---- Registry --------------------------------------------------------------
REGISTRY       ?= ghcr.io/fdi-iiot
IMAGE_TAG      ?= $(VERSION)

LDFLAGS := -s -w \
  -X main.version=$(VERSION) \
  -X main.commit=$(COMMIT) \
  -X main.buildDate=$(BUILD_DATE)

GO             ?= go
GOFLAGS        ?= -trimpath
GO_TEST_FLAGS  ?= -race -count=1 -timeout=120s

SERVICES := ingestion api fleet
EDGE_TARGETS := linux/amd64 linux/arm64

# ---------------------------------------------------------------------------
.PHONY: help
help:
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_/-]+:.*?## / {printf "  \033[36m%-22s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

# ---- Local dev stack -------------------------------------------------------
.PHONY: dev-bootstrap dev-up dev-down dev-logs dev-restart
dev-bootstrap: ## Generate dev mTLS certs into deploy/compose/emqx/certs (idempotent)
	@if [ ! -f deploy/compose/emqx/certs/ca.pem ]; then \
	  scripts/gen-dev-certs.sh; \
	else \
	  echo "dev certs already present; skipping. run scripts/gen-dev-certs.sh to regenerate."; \
	fi

dev-up: dev-bootstrap ## Bring up the full local dev stack (TimescaleDB, EMQX, services, web, OPC-UA sim)
	docker compose -f deploy/compose/docker-compose.yml --profile dev up -d --build
	@echo ""
	@echo "  Dashboard:   http://localhost:3000"
	@echo "  API:         http://localhost:8081/healthz"
	@echo "  EMQX:        http://localhost:18083  (admin/public)"
	@echo "  Keycloak:    http://localhost:8080   (admin/admin)"
	@echo "  Grafana:     http://localhost:3001   (admin/admin)"

dev-down: ## Tear down the local dev stack (preserves volumes)
	docker compose -f deploy/compose/docker-compose.yml --profile dev down

dev-nuke: ## Tear down + delete volumes (DESTROYS local data)
	docker compose -f deploy/compose/docker-compose.yml --profile dev down -v

dev-logs: ## Tail logs for SERVICE=<name>
	docker compose -f deploy/compose/docker-compose.yml logs -f --tail=200 $(SERVICE)

dev-restart: ## Restart a single service: make dev-restart SERVICE=ingestion
	docker compose -f deploy/compose/docker-compose.yml restart $(SERVICE)

# ---- Edge gateway ----------------------------------------------------------
.PHONY: edge-build edge-cross edge-test edge-lint
edge-build: ## Build edge gateway for the host platform
	cd edge && $(GO) build $(GOFLAGS) -ldflags='$(LDFLAGS)' -o ../bin/fdi-edge ./cmd/gateway

edge-cross: ## Cross-compile edge gateway for amd64 + arm64 Linux
	@for tgt in $(EDGE_TARGETS); do \
	  os=$${tgt%/*}; arch=$${tgt#*/}; \
	  echo ">> $$os/$$arch"; \
	  (cd edge && GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 \
	    $(GO) build $(GOFLAGS) -ldflags='$(LDFLAGS)' \
	    -o ../bin/fdi-edge-$$os-$$arch ./cmd/gateway); \
	done

edge-test: ## Unit-test the edge gateway
	cd edge && $(GO) test $(GO_TEST_FLAGS) ./...

edge-lint: ## golangci-lint for the edge module
	cd edge && golangci-lint run ./...

# ---- Services --------------------------------------------------------------
.PHONY: services-build services-test services-lint
services-build: ## Build all cloud services
	@for s in $(SERVICES); do \
	  echo ">> services/$$s"; \
	  (cd services/$$s && $(GO) build $(GOFLAGS) -ldflags='$(LDFLAGS)' -o ../../bin/fdi-$$s ./cmd); \
	done

services-test: ## Test all cloud services
	@for s in $(SERVICES); do \
	  echo ">> services/$$s"; \
	  (cd services/$$s && $(GO) test $(GO_TEST_FLAGS) ./...); \
	done

services-lint: ## golangci-lint for all services
	@for s in $(SERVICES); do \
	  (cd services/$$s && golangci-lint run ./...); \
	done

# ---- Web -------------------------------------------------------------------
.PHONY: web-install web-dev web-build web-test
web-install: ## Install web dependencies
	cd web && pnpm install --frozen-lockfile

web-dev: ## Run web dev server
	cd web && pnpm dev

web-build: ## Build web for production
	cd web && pnpm build

web-test: ## Run web tests
	cd web && pnpm test

# ---- Docker images ---------------------------------------------------------
.PHONY: images images-edge images-services images-web
images: images-edge images-services images-web ## Build all container images

images-edge:
	docker buildx build --platform linux/amd64,linux/arm64 \
	  -t $(REGISTRY)/edge-gateway:$(IMAGE_TAG) \
	  -f edge/Dockerfile edge/

images-services:
	@for s in $(SERVICES); do \
	  docker buildx build --platform linux/amd64,linux/arm64 \
	    -t $(REGISTRY)/$$s:$(IMAGE_TAG) \
	    -f services/$$s/Dockerfile services/; \
	done

images-web:
	docker buildx build --platform linux/amd64,linux/arm64 \
	  -t $(REGISTRY)/web:$(IMAGE_TAG) \
	  -f web/Dockerfile web/

# ---- DB migrations ---------------------------------------------------------
.PHONY: migrate-up migrate-down migrate-create
migrate-up: ## Run pending migrations against $DATABASE_URL
	migrate -path migrations/timescale -database "$$DATABASE_URL" up
	migrate -path migrations/postgres  -database "$$METADATA_URL" up

migrate-down: ## Roll back one migration step
	migrate -path migrations/timescale -database "$$DATABASE_URL" down 1
	migrate -path migrations/postgres  -database "$$METADATA_URL" down 1

migrate-create: ## Create a new migration. Args: KIND=timescale|postgres NAME=add_foo
	migrate create -ext sql -dir migrations/$(KIND) -seq $(NAME)

# ---- CI helpers ------------------------------------------------------------
.PHONY: ci test lint
test: edge-test services-test web-test ## Run all tests
lint: edge-lint services-lint ## Run all linters
ci: lint test ## Run lint + test (CI entrypoint)

.PHONY: clean
clean: ## Remove built artifacts
	rm -rf bin/ dist/ coverage.* web/.next deploy/helm/*.tgz
