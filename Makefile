SHELL := /bin/sh
RACE ?= true
GO_TEST_PACKAGES ?= ./...
PYTHON ?= python3

.PHONY: dev-backend dev-frontend verify build format generate-api deploy-check
.PHONY: check-go check-go-files check-go-vet check-go-race check-api check-api-uv check-frontend check-frontend-source
dev-backend:
	go run ./cmd/server
dev-frontend:
	cd frontend && bun install --frozen-lockfile && bun run --bun dev
generate-api:
	cd frontend && bun install --frozen-lockfile && bun run --bun generate:api
verify: check-go check-api check-frontend deploy-check

check-go-files:
	@files=$$(gofmt -l cmd internal api) && { [ -z "$$files" ] || { echo "$$files"; exit 1; }; }
	go mod tidy -diff

check-go-vet: check-go-files
	go vet ./...

check-go-race: check-go-files
	go test -race $(GO_TEST_PACKAGES)

ifeq ($(RACE),true)
check-go: check-go-vet check-go-race
else ifeq ($(RACE),false)
check-go: check-go-files
	go test ./...
else
check-go:
	$(error RACE must be true or false)
endif

check-api:
	"$(PYTHON)" -m openapi_spec_validator api/openapi/openapi.yaml
	"$(PYTHON)" scripts/check-openapi.py

check-api-uv:
	uv run --no-project --no-build --with-requirements scripts/openapi-requirements.txt $(MAKE) check-api

check-frontend-source: generate-api
	git ls-files --error-unmatch frontend/src/generated
	git diff --exit-code -- frontend/src/generated
	test -z "$$(git ls-files --others --exclude-standard -- frontend/src/generated)"
	cd frontend && bun test && bun run --bun typecheck

check-frontend: check-frontend-source
	cd frontend && bun run --bun build

deploy-check:
	bash -n deploy/publish-image.sh
	bash -n deploy/tests/wud-rollout.sh
	docker compose --env-file .env.example config --quiet
	docker compose -f deploy/compose.yaml --env-file .env.example config --quiet
build:
	docker compose build
format:
	gofmt -w cmd internal api
