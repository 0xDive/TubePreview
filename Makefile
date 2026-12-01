SHELL := /bin/sh

.PHONY: dev-backend dev-frontend verify build format
dev-backend:
	go run ./cmd/server
dev-frontend:
	cd frontend && npm ci && npm run dev
verify:
	test -z "$$(gofmt -l cmd internal)"
	go vet ./...
	go test -race ./...
	cd frontend && npm ci && npm run typecheck && npm run build
build:
	docker compose build
format:
	gofmt -w cmd internal
