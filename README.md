<p align="center">
  <img src="frontend/public/mark.svg" width="80" height="80" alt="TubePreview logo with two stacked thumbnails">
</p>
<h1 align="center">TubePreview</h1>
<p align="center">Compare YouTube thumbnails across languages, download PNGs, and copy video tags.</p>
<p align="center"><a href="#quick-start">Quick start</a> · <a href="docs/API.md">API</a> · <a href="docs/DEPLOYMENT.md">Deployment</a> · <a href="https://github.com/0xDive/TubePreview/issues">Report an issue</a></p>

![TubePreview home page with a YouTube link or video ID field, the All thumbnails switch, and a red Search button](docs/home.png)

## Explore a video

Paste a YouTube or Shorts link, or enter an 11-character video ID. Open **Supported links** for examples. To look for localized covers and other variants, turn on **All thumbnails** before selecting **Search**. This option requires [extended search](#quick-start) and can take about a minute.

- **Thumbnails.** Select **Download** to save a PNG at the original resolution, or open an image to zoom, pan, and browse with the arrow keys. For numbered variants unavailable at 1280 × 720, TubePreview shows the largest copy it finds and lists its actual dimensions.
- **Titles.** The video title appears above the gallery. If YouTube returns titles in several languages, you can compare them below the thumbnails.
- **Tags.** Select **Copy all** to copy the available keywords as a comma-separated list.

If a variant is missing and you have its signed YouTube image link, paste the complete `https://i.ytimg.com/vi/…/hq720_custom_3.jpg?sqp=…&rs=…` link into the same field. TubePreview checks the image and can recheck it on future extended searches for that video.

Results depend on what YouTube serves. Alternate thumbnails alone do not confirm an A/B test.

## Quick start

From the repository root, copy the example configuration and start the app with Docker Compose.

```sh
cp .env.example .env
docker compose up -d --build
```

Open [TubePreview on localhost](http://127.0.0.1:8081). To enable **All thumbnails** for localized and alternate covers, set `TUBEPREVIEW_EXPERIMENTAL=true` in `.env` and rerun the Compose command. If you have a YouTube Data API key, set `YOUTUBE_API_KEY` in the same file. [Example configuration](.env.example)

A named Docker volume holds the SQLite database and downloaded images. Stop the app with `docker compose down` to keep that volume for the next run. Configure HTTPS and authentication before exposing an instance to the internet. [Deployment guide](docs/DEPLOYMENT.md)

### Seasonal snow

Use the snowflake in the header to turn the animation on or off in your browser. The site respects the system preference for reduced motion.

To disable snow and hide the button for everyone, set `TUBEPREVIEW_SNOW=false` in `.env` and run `docker compose up -d app`. Reload the page to see the change. The image does not need to be rebuilt.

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
