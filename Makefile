MODULE = $(shell go list -m)
VERSION ?= $(shell git describe --tags --always --dirty --match=v* 2> /dev/null || echo "1.0.0")
COVERAGE_THRESHOLD ?= 70
DB_URL = postgresql://postgres:password@127.0.0.1:5432/dyva_fin_db?sslmode=disable

MIGRATE := migrate -path internal/database/migrations -database "${DB_URL}"

PKGS := $(shell go list ./... | grep -vE '/(docs|mocks|sqlc)$$')

.PHONY: default
default: help

# generate help info from comments: thanks to https://marmelab.com/blog/2016/02/29/auto-documented-makefile.html
.PHONY: help
help: ## help information about make commands
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-30s\033[0m %s\n", $$1, $$2}'

.PHONY: test
test: ## run unit tests
	@go test -race -coverprofile=coverage.out -covermode=atomic $(PKGS)

.PHONY: test-cover
test-cover: test ## run unit tests and show test coverage information
	go tool cover -html=coverage.out

.PHONY: coverage-check
coverage-check: test ## coverage check (needs make test ran)
	@go tool cover -func=coverage.out | awk -v t=$(COVERAGE_THRESHOLD) '\
		/^total:/ { gsub("%", "", $$3); \
			if ($$3 + 0 < t + 0) { printf "FAILED: coverage %.1f%% < %.1f%%\n", $$3, t; exit 1 } \
			printf "PASSED: coverage %.1f%% >= %.1f%%\n", $$3, t }'

.PHONY: docker-up
docker-up: ## create full suite container
	@docker compose up --build

.PHONY: docker-down
docker-down: ## shutdown container
	@docker compose down

.PHONY: clean
clean: ## remove temporary files
	rm -rf coverage.out

.PHONY: version
version: ## display the version of the API server
	@echo $(VERSION)

.PHONY: lint
lint: ## run golint on all Go package
	@golangci-lint run

.PHONY: fmt
fmt: ## run "go fmt" on all Go packages
	@gofmt -w .

.PHONY: migrate
migrate: ## run all new database migrations
	@echo "Running all new database migrations..."
	docker compose --profile tools run --rm migrate

.PHONY: migrate-down
migrate-down: ## revert database to the last migration step
	@echo "Reverting database to the last migration step..."
	@$(MIGRATE) down 1

.PHONY: migrate-new
migrate-new: ## create a new database migration
	@read -p "Enter the name of the new migration: " name; \
	migrate create -ext sql -dir internal/database/migrations -seq $${name// /_}

.PHONY: migrate-reset
migrate-reset: ## reset database and re-run all migrations
	@echo "Resetting database..."
	@$(MIGRATE) drop
	@echo "Running all database migrations..."
	@$(MIGRATE) up

.PHONY: sqlc-generate
sqlc-generate: ## generates sqlc code based on repository/queries
	cd internal && sqlc generate

.PHONY: sqlc-compile
sqlc-compile: ## check sqlc code for syntax and type errors
	cd internal && sqlc compile