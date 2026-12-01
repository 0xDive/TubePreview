SHELL := /bin/sh

.PHONY: dev-backend dev-frontend verify build format generate-api deploy-check
dev-backend:
	go run ./cmd/server
dev-frontend:
	cd frontend && npm ci && npm run dev
generate-api:
	cd frontend && npm ci && npm run generate:api
verify:
	test -z "$$(gofmt -l cmd internal api)"
	go vet ./...
	go test -race ./...
	python3 scripts/check-openapi.py
	cd frontend && npm ci && npm run generate:api && git diff --exit-code -- src/api.generated.ts && npm run typecheck && npm run build
	$(MAKE) deploy-check
deploy-check:
	bash -n deploy/publish-image.sh
	bash -n deploy/tests/wud-rollout.sh
	docker compose --env-file .env.example config --quiet
	docker compose -f deploy/compose.yaml --env-file .env.example config --quiet
build:
	docker compose build
format:
	gofmt -w cmd internal api
