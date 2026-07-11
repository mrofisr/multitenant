.PHONY: setup up down build test test-e2e logs migrate-up migrate-down clean

setup: ## Initial project setup (copies .env)
	@test -f .env || cp .env.example .env
	@echo "✓ Setup complete. Edit .env with your credentials if needed."

up: setup ## Start the development stack (API + DB)
	docker compose up -d

up-e2e: setup ## Start the full stack including test backend
	docker compose --profile e2e up -d

down: ## Stop and remove all containers
	docker compose --profile e2e down

build: ## Build the Go API locally
	go build -v ./cmd/... ./internal/...

test: ## Run standard unit tests
	go test -v ./cmd/... ./internal/...

test-e2e: up-e2e ## Run end-to-end proxy routing tests
	go test -tags=e2e -v ./test/e2e/...

logs: ## Tail API logs
	docker compose logs -f api

clean: down ## Completely remove stack and database volume (WARNING: deletes local DB data)
	docker compose --profile e2e down -v
	@echo "✓ Environment completely cleaned."
