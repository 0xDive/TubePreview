<p align="center"><img src="frontend/public/mark.svg" width="64" height="64" alt=""></p>
<h1 align="center">TubePreview</h1>
<p align="center">Find the artwork behind a YouTube video. Browse its thumbnails, download a cover, and copy its tags.</p>
<p align="center"><a href="#quick-start">Quick start</a> · <a href="docs/API.md">API</a> · <a href="docs/DEPLOYMENT.md">Deployment</a> · <a href="https://github.com/0xDive/TubePreview/issues">Report an issue</a></p>

![TubePreview showing the original thumbnail alongside localized versions](docs/gallery.jpg)

## Explore a video

Paste a YouTube video link, a Shorts link, or an 11-character video ID. Select **All thumbnails** to widen the search across locales. Results depend on what YouTube serves. Finding alternate artwork does not establish whether an A/B test is running.

- **Thumbnails.** Browse the main artwork, localized covers and numbered alternatives at 1280 × 720. When a numbered alternative is unavailable at full size, TubePreview tries its largest observed card image and shows the actual dimensions. Open a cover to zoom with the controls, mouse wheel, or a pinch. Drag to pan, use the arrows to browse, or download the original file.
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

## Concurrent searches

By default each instance runs up to 10 searches and queues 1000 more in arrival order. Configure `TUBEPREVIEW_WORKERS` (1–100) and `TUBEPREVIEW_QUEUE` (1–10000) in `.env`. Queued work lives in memory. A shutdown cancels pending searches. Identical searches share one worker, and five-minute cache hits bypass the queue. Across all searches, up to 10 images and 4 metadata pages can be processed concurrently. The shared YouTube client spaces image requests by 200 ms and page requests by 350 ms per upstream across all workers.

Run `TUBEPREVIEW_LOAD_TEST=1 go test -race ./internal/scan -run TestConcurrentScanBurst -v` to submit 1000 different video IDs concurrently with a simulated image provider. The test compares 10 and 100 workers, then raises the simulated image limit to 100 for a separate comparison. This measures scheduling, decoding and SQLite persistence locally. See [session and cancellation behavior](docs/API.md#concurrent-searches).

## Development

Install Go, a C compiler for SQLite, Bun 1.4.5, and GNU Make. Run `make dev-backend` and `make dev-frontend` in separate terminals. Vite proxies API requests to the backend on port 8080.

| Task | Resource |
| --- | --- |
| Explore the API | [Local API explorer](http://127.0.0.1:8081/api/docs) · [OpenAPI specification](api/openapi/openapi.yaml) |
| Update the API contract | Run `make generate-api` to regenerate the TypeScript bindings |
| Check a change | Run `make verify` with Docker and Python with PyYAML and openapi-spec-validator installed |
| Release or roll back with WUD | [Operations guide](docs/DEPLOYMENT.md) |
| Inspect CI and release runs | [GitHub Actions](https://github.com/0xDive/TubePreview/actions) |
| Understand discovery and storage | [Architecture](docs/ARCHITECTURE.md) |
