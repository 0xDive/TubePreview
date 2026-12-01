# TubePreview by GoDive

Self-hosted YouTube thumbnail and metadata inspector.
Target: **https://tubepreview.godive.dev**

> Foundation branch, not yet a verified production release. Finds observed public image candidates, not an exhaustive catalog or proof of active A/B tests.

## Start locally

```sh
cp .env.example .env
docker compose up -d --build
```

Open http://127.0.0.1:8081. Go serves the built Vue application. The named data volume stores SQLite snapshots and validated files. Stop with `docker compose down`; do not remove the data volume unless intentionally deleting local data.

For development: Go 1.26, Node 24, a C compiler for SQLite. Run `make dev-backend` and `make dev-frontend` in separate terminals. Vite proxies /api to the backend on port 8080. Use `make generate-api` when changing the OpenAPI contract. Run `make verify` with Python/PyYAML and Docker installed before a PR.

## Features in the foundation

Standard JPEG/WebP and generated-frame candidates; opt-in localized CDN and numbered custom candidates; optional public Data API metadata; opt-in watch HTML/search-card observations; source URLs and image validation; SSE progress and cancellation; gallery, comparison, tags, translations, diagnostics, persisted scan snapshots and JSON export.

Experimental providers are disabled by default. Set `TUBEPREVIEW_EXPERIMENTAL=true` in .env only after reviewing applicable YouTube conditions and source availability. `YOUTUBE_API_KEY` is optional and used only server-side. The catalog is a maintained candidate list, not an authoritative list of uploaded translations. No artificial title or tag translations, no video downloads, no proxy rotation, no restriction bypass.

## API

- [OpenAPI 3.1 contract](api/openapi/openapi.yaml), served at /api/openapi.yaml.
- Scalar API reference: /api/docs.
- Generated TypeScript bindings: `frontend/src/api.generated.ts`.
- CI validates OpenAPI and guards route/field/enum coverage and generated contract drift.

## CI / CD

Branch/PR CI verifies formatting, dependencies, Go tests and architecture boundaries, OpenAPI, generated frontend types, TypeScript, Compose, deployer transition tests and production container HTTP smoke checks.

Production changes only after a stable `vX.Y.Z` tag on main produces a complete GitHub Release. CI packages the exact smoke-tested linux/amd64 image with a manifest and checksums. The universal host-side updater checks published releases on a systemd timer and supports explicit version pinning, health-checked updates and rollback. No registry or incoming SSH from CI is required.

[Full production setup, release, version control and rollback](docs/DEPLOYMENT.md)

Do not expose an unauthenticated service. Single-user limits and retention are not sufficient for a public multi-tenant offering. Pending live validation, retention/delete and the rest of the MVP are tracked in docs/BACKLOG.md.

## Engineering
- [Architecture and decisions](docs/ARCHITECTURE.md)
- [API contract](docs/API.md)
- [Research sources](docs/RESEARCH.md)
- [Progress](docs/PROGRESS.md)
- [Backlog](docs/BACKLOG.md)
- [Agent contribution rules](AGENTS.md)
