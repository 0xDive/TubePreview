SHELL := /bin/sh
RACE ?= true
GO_TEST_PACKAGES ?= ./...
PYTHON ?= python3

.PHONY: dev-backend dev-frontend verify build format generate-api check-go check-api check-api-uv check-frontend deploy-check
dev-backend:
	go run ./cmd/server
dev-frontend:
	cd frontend && bun install --frozen-lockfile && bun run --bun dev
generate-api:
	cd frontend && bun install --frozen-lockfile && bun run --bun generate:api
verify: check-go check-api check-frontend deploy-check

check-go:
	@files=$$(gofmt -l cmd internal api) && { [ -z "$$files" ] || { echo "$$files"; exit 1; }; }
	go mod tidy -diff
ifeq ($(RACE),true)
	go vet ./...
	go test -race $(GO_TEST_PACKAGES)
else ifeq ($(RACE),false)
	go test ./...
else
	$(error RACE must be true or false)
endif

check-api:
	"$(PYTHON)" -m openapi_spec_validator api/openapi/openapi.yaml
	"$(PYTHON)" scripts/check-openapi.py

check-api-uv:
	uv run --no-project --no-build --with-requirements scripts/openapi-requirements.txt $(MAKE) check-api

check-frontend:
	cd frontend && bun install --frozen-lockfile && bun run --bun generate:api
	git ls-files --error-unmatch frontend/src/generated
	git diff --exit-code -- frontend/src/generated
	test -z "$$(git ls-files --others --exclude-standard -- frontend/src/generated)"
	cd frontend && bun test && bun run --bun typecheck && bun run --bun build
deploy-check:
	bash -n deploy/publish-image.sh
	bash -n deploy/tests/wud-rollout.sh
	docker compose --env-file .env.example config --quiet
	docker compose -f deploy/compose.yaml --env-file .env.example config --quiet
build:
	docker compose build
format:
	gofmt -w cmd internal api
