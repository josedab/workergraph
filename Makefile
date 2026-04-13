.PHONY: build test lint run clean docker docker-up docker-down fmt vet dashboard-dev check test-coverage

VERSION ?= 1.0.0
BIN_DIR ?= bin
DASHBOARD_DIR ?= web/dashboard
COMPOSE ?= docker compose
LDFLAGS = -ldflags "-s -w -X main.version=$(VERSION)"

build:
	mkdir -p $(BIN_DIR)
	go build $(LDFLAGS) -o $(BIN_DIR)/workergraph-server ./cmd/server
	go build $(LDFLAGS) -o $(BIN_DIR)/workergraph ./cmd/cli
	go build $(LDFLAGS) -o $(BIN_DIR)/workergraph-adapter-sidekiq ./cmd/adapters/sidekiq
	go build $(LDFLAGS) -o $(BIN_DIR)/workergraph-adapter-celery ./cmd/adapters/celery
	go build $(LDFLAGS) -o $(BIN_DIR)/workergraph-adapter-bullmq ./cmd/adapters/bullmq

test:
	go test -race -cover ./...

lint:
	golangci-lint run

fmt:
	gofmt -s -w .

vet:
	go vet ./...

run:
	go run ./cmd/server -config workergraph.yaml

clean:
	rm -rf $(BIN_DIR)/
	rm -rf $(DASHBOARD_DIR)/.next
	rm -rf $(DASHBOARD_DIR)/node_modules

docker:
	docker build -t workergraph-server .
	docker build -t workergraph-dashboard -f Dockerfile.dashboard .

docker-up:
	$(COMPOSE) up -d --build

docker-down:
	$(COMPOSE) down --remove-orphans

dashboard-dev:
	cd $(DASHBOARD_DIR) && npm install && npm run dev

check:
	@echo "==> Checking formatting..."
	@test -z "$$(gofmt -l .)" || (echo "Files need formatting:" && gofmt -l . && exit 1)
	@echo "==> Running vet..."
	go vet ./...
	@echo "==> Running tests..."
	go test -race ./...
	@echo "==> All checks passed."

test-coverage:
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

.DEFAULT_GOAL := build
