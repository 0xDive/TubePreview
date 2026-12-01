# TubePreview by GoDive

Self-hosted YouTube thumbnail and metadata inspector.
Target: **https://tubepreview.godive.dev**

> Foundation branch, not yet a verified production release. Finds observed public image candidates, not an exhaustive catalog or proof of active A/B tests.

## Start locally

After the dependency lockfiles are committed:

```sh
cp .env.example .env
docker compose up -d --build
```

Open http://127.0.0.1:8080. Go serves the built Vue application. The named data volume stores SQLite snapshots and validated files. Stop with `docker compose down`; do not remove the data volume unless intentionally deleting local data.

For development: Go 1.26, Node 24, a C compiler for SQLite. Run `make dev-backend` and `make dev-frontend` in separate terminals. Vite proxies /api to the backend. Run `make verify` before a PR.

## Features in the foundation

Standard JPEG/WebP and generated-frame candidates; opt-in localized CDN and numbered custom candidates; optional public Data API metadata; opt-in watch HTML/search-card observations; source URLs and image validation; SSE progress and cancellation; gallery, comparison, tags, translations, diagnostics, persisted scan snapshots and JSON export.

Experimental providers are disabled by default. Set `TUBEPREVIEW_EXPERIMENTAL=true` in .env only after reviewing applicable YouTube conditions and source availability. `YOUTUBE_API_KEY` is optional and used only server-side. The catalog is a maintained candidate list, not an authoritative list of uploaded translations. No artificial title or tag translations, no video downloads, no proxy rotation, no restriction bypass.

## CI / CD

PRs to main: gofmt, dependency consistency, go vet, Go race tests and architecture test, TypeScript checks, frontend build, Docker build and HTTP smoke test.

A verified main build publishes `ghcr.io/0xdive/tubepreview:sha-<commit>` and `:main`. Deployment uses the immutable digest, not a mutable tag. Main should require a successful verify job before merges. The initial one-time foundation bootstrap resolves and commits lockfiles and formatting; it must be removed after the bootstrap commit.

## Production

1. Provision an amd64 Linux host with Docker Engine and Compose v2, a dedicated deployment user and writable `/opt/tubepreview`. Keep `.env` on the host; create it from .env.example. Ensure the host can pull the GHCR package (if private, authenticate with a minimal read token). Never store credentials in Git.
2. Keep the port loopback-bound and configure the existing HTTPS reverse proxy for `tubepreview.godive.dev`. Enforce authentication on the entire site; see deploy/Caddyfile.example. Point DNS to the actual host using the user's existing DNS provider. No domain is configured automatically by this repo.
3. Configure GitHub environment `production` with secrets `DEPLOY_HOST`, `DEPLOY_USER`, `DEPLOY_SSH_KEY`, `DEPLOY_KNOWN_HOSTS`. Validate the server host key out of band. Set repository variable `DEPLOY_ENABLED=true` only once the host, authentication and permissions are ready.
4. The verified main pipeline publishes an image and, when enabled, uploads the candidate compose file and deploy script, performs a health-checked rollout and restores the previous release on failure. Persistent data is preserved.

Do not expose an unauthenticated service. Single-user limits and retention are not sufficient for a public multi-tenant offering. Pending live validation, retention/delete and the rest of the MVP are tracked in docs/BACKLOG.md.

## Engineering
- [Architecture and decisions](docs/ARCHITECTURE.md)
- [API contract](docs/API.md)
- [Research sources](docs/RESEARCH.md)
- [Progress](docs/PROGRESS.md)
- [Backlog](docs/BACKLOG.md)
- [Agent contribution rules](AGENTS.md)
