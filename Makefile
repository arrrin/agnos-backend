.PHONY: help tidy fmt vet test cover run up down logs rebuild

help: ## Show the available targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'

tidy: ## Resolve dependencies and write go.sum
	go mod tidy

fmt: ## Format the module
	gofmt -w .

vet: ## Run go vet
	go vet ./...

test: ## Run the unit tests with the race detector
	go test ./... -race -count=1

cover: ## Run the tests and open the coverage report
	go test ./... -coverprofile=coverage.out -covermode=atomic
	go tool cover -func=coverage.out

run: ## Run the API against a local Postgres
	go run ./cmd/api

up: ## Start nginx + api + postgres
	docker compose up -d --build

down: ## Stop everything and drop the database volume
	docker compose down -v

logs: ## Follow the API logs
	docker compose logs -f api

rebuild: down up ## Recreate the whole stack from scratch
