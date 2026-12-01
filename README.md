<p align="center"><img src="frontend/public/mark.svg" width="64" height="64" alt=""></p>
<h1 align="center">TubePreview</h1>
<p align="center">Find the artwork behind a YouTube video. Browse its thumbnails, download a cover, and copy its tags.</p>
<p align="center"><a href="#quick-start">Quick start</a> · <a href="docs/API.md">API</a> · <a href="docs/DEPLOYMENT.md">Deployment</a> · <a href="https://github.com/0xDive/TubePreview/issues">Report an issue</a></p>

![TubePreview showing the original thumbnail alongside localized versions](docs/gallery.jpg)

## Explore a video

Paste a YouTube video link, a Shorts link, or an 11-character video ID. Select **All thumbnails** to widen the search across locales. Results depend on what YouTube serves. Finding alternate artwork does not establish whether an A/B test is running.

- **Thumbnails.** Browse distinct 1280 × 720 covers, including the main artwork, localized images, and alternate versions. Open a cover to zoom with the controls, mouse wheel, or a pinch. Drag to pan, use the arrows to browse, or download the original file.
- **Titles.** The video title appears above the gallery. When YouTube returns multiple titles, their language variants appear together below it.
- **Tags.** Keywords from available sources are collected into a single list. Copy them all as comma-separated text.

## Quick start

From the repository root, copy the example configuration and start the app with Docker Compose.

```sh
cp .env.example .env
docker compose up -d --build
```

Open [TubePreview on localhost](http://127.0.0.1:8081). To enable discovery of localized and alternate covers, set `TUBEPREVIEW_EXPERIMENTAL=true` in `.env` and rerun the Compose command. If you have a YouTube Data API key, set `YOUTUBE_API_KEY` in the same file. [Example configuration](.env.example)

A named Docker volume holds the SQLite database and downloaded images. Stop the app with `docker compose down` to keep that volume for the next run. Configure HTTPS and authentication before exposing an instance to the internet. [Deployment guide](docs/DEPLOYMENT.md)

## Development

Install Go, a C compiler for SQLite, Node.js 24, and GNU Make. Run `make dev-backend` and `make dev-frontend` in separate terminals. Vite proxies API requests to the backend on port 8080.

| Task | Resource |
| --- | --- |
| Explore the API | [Local API explorer](http://127.0.0.1:8081/api/docs) · [OpenAPI specification](api/openapi/openapi.yaml) |
| Update the API contract | Run `make generate-api` to regenerate the TypeScript bindings |
| Check a change | Run `make verify` with Docker and Python with PyYAML and openapi-spec-validator installed |
| Release or roll back with WUD | [Operations guide](docs/DEPLOYMENT.md) |
| Understand discovery and storage | [Architecture](docs/ARCHITECTURE.md) · [Research](docs/RESEARCH.md) |
| Contribute | [Project guidelines](AGENTS.md) · [Progress](docs/PROGRESS.md) · [Backlog](docs/BACKLOG.md) |
