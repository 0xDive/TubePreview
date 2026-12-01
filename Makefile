SHELL := /bin/sh
RACE ?= true
PYTHON ?= python3

.PHONY: dev-backend dev-frontend verify build format generate-api check-go check-api check-frontend deploy-check
dev-backend:
	go run ./cmd/server
dev-frontend:
	cd frontend && npm ci && npm run dev
generate-api:
	cd frontend && npm ci && npm run generate:api
verify: check-go check-api check-frontend deploy-check

check-go:
	@files=$$(gofmt -l cmd internal api) && { [ -z "$$files" ] || { echo "$$files"; exit 1; }; }
	go mod tidy -diff
ifeq ($(RACE),true)
	go vet ./...
	go test -race ./...
else ifeq ($(RACE),false)
	go test ./...
else
	$(error RACE must be true or false)
endif

check-api:
	"$(PYTHON)" -m openapi_spec_validator api/openapi/openapi.yaml
	"$(PYTHON)" scripts/check-openapi.py

check-frontend:
	cd frontend && npm ci --no-audit --no-fund && npm run generate:api
	git ls-files --error-unmatch frontend/src/api.generated.ts
	git diff --exit-code -- frontend/src/api.generated.ts
	cd frontend && npm test && npm run typecheck && npm run build
deploy-check:
	bash -n deploy/publish-image.sh
	bash -n deploy/tests/wud-rollout.sh
	docker compose --env-file .env.example config --quiet
	docker compose -f deploy/compose.yaml --env-file .env.example config --quiet
build:
	docker compose build
format:
	gofmt -w cmd internal api
