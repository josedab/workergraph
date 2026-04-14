.PHONY: build test test-integration lint run clean docker docker-up docker-down fmt vet dashboard-dev test-dashboard run-dashboard run-all seed check test-coverage dev install-hooks doctor help

VERSION ?= 1.0.0
BIN_DIR ?= bin
DASHBOARD_DIR ?= web/dashboard
COMPOSE ?= docker compose
LDFLAGS = -ldflags "-s -w -X main.version=$(VERSION)"

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

build: ## Build all binaries
	mkdir -p $(BIN_DIR)
	go build $(LDFLAGS) -o $(BIN_DIR)/workergraph-server ./cmd/server
	go build $(LDFLAGS) -o $(BIN_DIR)/workergraph ./cmd/cli
	go build $(LDFLAGS) -o $(BIN_DIR)/workergraph-adapter-sidekiq ./cmd/adapters/sidekiq
	go build $(LDFLAGS) -o $(BIN_DIR)/workergraph-adapter-celery ./cmd/adapters/celery
	go build $(LDFLAGS) -o $(BIN_DIR)/workergraph-adapter-bullmq ./cmd/adapters/bullmq

test: ## Run tests with race detection
	go test -race -cover ./...

test-integration: ## Run integration tests
	go test -race -tags=integration ./internal/integration/...

lint: ## Run golangci-lint
	golangci-lint run

fmt: ## Format Go source files
	gofmt -s -w .

vet: ## Run go vet
	go vet ./...

run: ## Start the WorkerGraph server
	go run ./cmd/server -config workergraph.yaml

dev: ## Start server with hot-reload (requires air; falls back to make run)
	@if command -v air >/dev/null 2>&1; then \
		air; \
	else \
		echo "air not found. Install it for hot-reload: go install github.com/air-verse/air@latest"; \
		echo "Falling back to make run (no hot-reload)..."; \
		$(MAKE) run; \
	fi

clean: ## Remove build artifacts and node_modules
	rm -rf $(BIN_DIR)/
	rm -rf $(DASHBOARD_DIR)/.next
	rm -rf $(DASHBOARD_DIR)/node_modules

docker: ## Build Docker images
	docker build -t workergraph-server .
	docker build -t workergraph-dashboard -f Dockerfile.dashboard .

docker-up: ## Start all services with Docker Compose
	$(COMPOSE) up -d --build

docker-down: ## Stop Docker Compose services
	$(COMPOSE) down --remove-orphans

dashboard-dev: ## Start dashboard in development mode
	cd $(DASHBOARD_DIR) && npm install && npm run dev

test-dashboard: ## Run dashboard tests
	cd $(DASHBOARD_DIR) && npm ci --prefer-offline && npx vitest run

run-dashboard: dashboard-dev ## Alias for dashboard-dev

run-all: ## Start server and dashboard together
	@echo "Starting WorkerGraph server and dashboard..."
	@trap 'kill 0' EXIT; \
	go run ./cmd/server -config workergraph.yaml & \
	echo "Waiting for server to be ready..."; \
	timeout=30; elapsed=0; \
	until curl -sf http://localhost:8080/health >/dev/null 2>&1; do \
		sleep 1; elapsed=$$((elapsed + 1)); \
		if [ $$elapsed -ge $$timeout ]; then \
			echo "Error: server did not become ready within $${timeout}s"; \
			exit 1; \
		fi; \
	done; \
	echo "Server is ready."; \
	cd $(DASHBOARD_DIR) && npm install && npm run dev

seed: ## Verify demo data from a running server
	@echo "Seeding sample data via the WorkerGraph API..."
	@curl -s -X POST http://localhost:8080/v1/graph/query \
		-H "Content-Type: application/json" \
		-d '{"entity":"queue"}' | head -c 200
	@echo ""
	@echo "Verifying queues..."
	@curl -s http://localhost:8080/v1/queues | python3 -m json.tool 2>/dev/null || curl -s http://localhost:8080/v1/queues
	@echo ""
	@echo "Verifying workers..."
	@curl -s http://localhost:8080/v1/workers | python3 -m json.tool 2>/dev/null || curl -s http://localhost:8080/v1/workers
	@echo ""
	@echo "Verifying incidents..."
	@curl -s http://localhost:8080/v1/incidents | python3 -m json.tool 2>/dev/null || curl -s http://localhost:8080/v1/incidents
	@echo ""
	@echo "Seed check complete. Demo adapters auto-generate data on each poll cycle."

check: ## Run format check, vet, and tests
	@echo "==> Checking formatting..."
	@test -z "$$(gofmt -l .)" || (echo "Files need formatting:" && gofmt -l . && exit 1)
	@echo "==> Running vet..."
	go vet ./...
	@echo "==> Running tests..."
	go test -race ./...
	@echo "==> All checks passed."

test-coverage: ## Generate HTML coverage report
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

install-hooks: ## Install git pre-commit hook that runs make check
	@mkdir -p .git/hooks
	@printf '#!/bin/sh\nmake check\n' > .git/hooks/pre-commit
	@chmod +x .git/hooks/pre-commit
	@echo "Pre-commit hook installed."

doctor: ## Check development environment prerequisites
	@echo "Checking development prerequisites..."
	@echo ""
	@printf "  Go 1.26+:        "; \
	if command -v go >/dev/null 2>&1; then \
		ver=$$(go version | grep -oE 'go[0-9]+\.[0-9]+' | sed 's/go//'); \
		major=$$(echo $$ver | cut -d. -f1); \
		minor=$$(echo $$ver | cut -d. -f2); \
		if [ "$$major" -gt 1 ] || ([ "$$major" -eq 1 ] && [ "$$minor" -ge 26 ]); then \
			echo "✅ $$(go version)"; \
		else \
			echo "❌ found go$$ver, need 1.26+ (https://go.dev/dl/)"; \
		fi; \
	else \
		echo "❌ not found (https://go.dev/dl/)"; \
	fi
	@printf "  Node.js 20+:     "; \
	if command -v node >/dev/null 2>&1; then \
		ver=$$(node -v | sed 's/v//'); \
		major=$$(echo $$ver | cut -d. -f1); \
		if [ "$$major" -ge 20 ]; then \
			echo "✅ node v$$ver"; \
		else \
			echo "❌ found v$$ver, need 20+ (https://nodejs.org/)"; \
		fi; \
	else \
		echo "❌ not found (https://nodejs.org/)"; \
	fi
	@printf "  npm:             "; \
	if command -v npm >/dev/null 2>&1; then \
		echo "✅ npm $$(npm -v)"; \
	else \
		echo "❌ not found (install Node.js)"; \
	fi
	@printf "  Docker:          "; \
	if command -v docker >/dev/null 2>&1; then \
		echo "✅ $$(docker --version 2>/dev/null | head -1)"; \
	else \
		echo "⚠️  not found (optional — https://docs.docker.com/get-docker/)"; \
	fi
	@printf "  air:             "; \
	if command -v air >/dev/null 2>&1; then \
		echo "✅ installed"; \
	else \
		echo "⚠️  not found (optional — go install github.com/air-verse/air@latest)"; \
	fi
	@printf "  golangci-lint:   "; \
	if command -v golangci-lint >/dev/null 2>&1; then \
		echo "✅ $$(golangci-lint --version 2>/dev/null | head -1)"; \
	else \
		echo "⚠️  not found (optional — https://golangci-lint.run/welcome/install/)"; \
	fi
	@echo ""

.DEFAULT_GOAL := build
