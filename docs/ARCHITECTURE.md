# Architecture and ownership

## ADR-001: Modular monolith
Accepted for foundation. Go HTTP process + Vue 3 static assets, SQLite and local content-addressed image storage. No separate CLI, external queue, Redis, or browser process. A bounded FIFO queue feeds a configurable scan pool. Each browser session has its own handles for shared work. The UI does not send arbitrary upstream URLs. A public multi-user service would require authentication, quotas, and storage limits.

## Dependency map

```mermaid
flowchart TD
  Vue[Vue presentation and scan session] --> API[HTTP API / SSE]
  API --> Scan[Scan pool / bounded FIFO queue]
  API --> Store[SQLite + asset files]
  Scan --> YouTube[YouTube discovery and bounded HTTP]
  Scan --> Image[Image validation and hashing]
  Scan --> Store
  YouTube --> Domain[Domain / JSON contract]
  Image --> Domain
  Store --> Domain
  Scan --> Domain
```

| Concept | Authority | Consumers |
|---|---|---|
| Video ID and locale syntax | internal/youtube/input.go | scan service |
| URL classification and candidates | internal/youtube/discover.go | scan service |
| Outbound HTTP, pacing and cooldown | internal/youtube/client.go | scan service |
| Scan lifecycle, coverage and limits | internal/scan/service.go | API and UI |
| Wire contract | api/openapi/openapi.yaml | Go JSON model, generated TypeScript, Scalar |
| Decoded image identity | internal/images/images.go | scan service |
| File and DB ownership | internal/store/store.go | scan service, HTTP assets |
| UI request lifecycle | frontend/src/useScanner.ts | App.vue |
| UI grouping | frontend/src/gallery.ts | ThumbnailCard/App |
| Design tokens | frontend/src/styles.css | all UI |

The architecture test enforces the internal dependency graph. Go rejects import cycles. OpenAPI 3.1 owns the wire contract; TypeScript is generated from it. Go retains domain behavior and JSON serialization, guarded by route, field, required-property and enum checks. Scalar and the YAML are served by the embedded API documentation package.

## ADR-002: Evidence, not guarantees
Standard, localized, numbered custom and generated frame candidates are observed independently. The stored probe includes provider, requested/observed locale, URL and outcome. Preserve signatures. A custom_N marker does not establish an active experiment. 404 is an unavailable URL, not proof a language has no thumbnail. 403/429 cool down the whole image host family. The scanner visits every selected locale, overlaps up to four metadata requests and downloads independent image families with up to four workers. Page and Data API requests are paced at 350 ms per upstream and all image CDN hosts share 200 ms pacing and one cooldown. Full-size discovery targets 1280 × 720. For a numbered family with no full-size asset, the scanner tries the card renditions in descending size order and stops at the first verified match. The scanner requests images advertised at that size or maxres addresses without contrary size metadata, then checks the decoded dimensions. Signed localized maxres addresses are also tried because their page dimensions can describe a smaller fallback. Repeated image URLs are fetched once per scan. With experimental providers enabled, quick discovery visits watch and search pages for the requested languages. Automatic quick mode starts with ru/en and includes translations declared by the Data API. Automatic scans revalidate an exact-size historically observed localized cover per language and variant, and revisit the original watch-page locale when needed. The frontend can request the complete locale catalog using quick mode. Explicit locale selection and deep discovery retain full coverage. Quick network transfers time out after four seconds individually, after pacing. Once an exact-video card, watch page or Data API result supplies the channel ID, quick mode also reads the first uploads page for the primary requested language. Deep mode reads it for each selected language. A localized channel card without a numbered variant also triggers a lookup in the second requested language in quick mode.

If an ID search misses the target in either of the first two languages, the scanner can search the remaining languages by title. Both classic and lockup search cards must match the requested video ID, as must each image URL. The scanner samples up to eight additional cards even when initial results show ordinary artwork. A numbered observation raises this limit to 48 total extra reads. These run in batches of up to four across search and available channel pages. Sampling ends after variants 1, 2 and 3 have all been downloaded and decoded, a batch returns no target, the upstream refuses requests, or the user cancels. Later batches can upgrade smaller renditions.

Each scan revalidates up to two recent successful URLs per variant number and language. Full-size hints are tried before metadata. Smaller renditions wait for current full-size candidates. Automatic scans also reuse nonlocalized variants seen in other languages. Revalidated images are marked as recent-card and carry no inferred current card title. A signed hq720_custom_N input uses an independent in-flight key, bypasses cached reports and invalidates earlier cache entries for that video after a verified download. Only the exact public i.ytimg.com path and signature format in the input parser are allowed.

An uploads page without the target triggers one exact-ID channel search in that language. The scanner accepts title and signed image observations only from the selected tab of the matching channel. It probes guessed URLs only for observed variant numbers or observed thumbnail languages. Deep discovery retains the full catalog, speculative URLs and frames. Scan-wide request, elapsed-time and cumulative image-byte caps are disabled. Per-request timeouts, response and image validation, upstream cooldowns and manual cancellation still apply.

## ADR-003: Storage
SQLite uses WAL with up to four connections and stores a JSON snapshot for completed/partial/canceled jobs; content-addressed files hold validated image bytes. Active state belongs to the scan service, not the database. A terminal snapshot becomes visible after persistence; if persistence fails, up to 20 unsaved reports remain in memory and the worker slot is released. The studio groups retained covers by decoded pixel hash and shows only the best available size per numbered family. The optional best-rendition API view ranks historical images by filename family and keeps distinct equal-size artwork. SQLite indexes reusable reports by video, mode, ordered locales and provider configuration for five minutes. Partial reports retain their status, refresh bypasses reuse, and canceled or empty reports are never reused. SSE wakes on state changes. Retention and deletion are a release gate before long-running public operation.

## ADR-004: Deployment
GitHub Actions publishes a smoke-tested Linux amd64 image to GHCR under its stable Git tag. A shared WUD instance updates opted-in host Compose projects and posts deployment outcomes to ntfy. The application uses one persistent volume and binds to loopback behind Nginx. The static homepage, frontend assets, crawler files and exact link-validation route are public in the proxy template. Link validation uses the scan input parser without starting a scan or contacting YouTube. The studio and API remain authenticated. Vite builds the homepage as HTML independently of the Vue studio so crawlers and visitors can read it without running scripts or requesting private history. The host Compose file records the selected version, and WUD stores its observation history on a separate volume. See [deployment and rollback](DEPLOYMENT.md).

## ADR-005: Complexity budget
No extra router or Pinia until the standard router or a page-owned composable becomes inadequate. No automatic perceptual merging, background tracking, distributed jobs or arbitrary URL proxy in foundation. Each subsequent change must delete obsolete implementations when safe and add a machine-enforced boundary where useful.

## ADR-006: Runtime capabilities

The process reads provider settings once and passes them to the scan service. The HTTP config endpoint serializes the service's public capabilities. The catalog belongs to the YouTube adapter. The credential stays private to the configured scanner. The OpenAPI guard covers the public shape and the HTTP test exercises every provider combination.

## ADR-007: Compact history

The domain projection defines the summary returned for a full scan. SQLite computes the same projection in its query to avoid decoding probe-heavy historical reports. A parity test binds the two implementations. The scan service projects only its in-memory snapshots and retains the persisted result when a finishing job already appears in history.

## ADR-008: Scan state ownership

| State | Writer | Reader and lifetime |
|---|---|---|
| Input, mode, ordered locales, refresh | HTTP decoder, validated at scan admission | One admitted job; cache identity excludes refresh |
| Upstream pacing and cooldown | YouTube client under its mutex | Shared by transfers and scans on this instance; concurrent refusals can only extend an outstanding deadline |
| Requested image URLs, retained families and historical cover revalidation | Per-scan image collection; workers return transfers | Discovery coordinator consumes probes and remaining locales |
| Observed card variants, languages and resampling decisions | Discovery coordinator | One scan |
| Active reports, subscriptions, FIFO queue and worker slots | Scan service under its mutex | HTTP snapshots, cancellation, SSE and shutdown |
| Completion and reuse eligibility | Domain rules evaluated over retained evidence | Service persists first, then wakes subscribers and releases the slot |
| Saved reports, five-minute cache references and image bytes | Store | SQLite and content-addressed asset directory across restarts |
| Last 20 unsaved terminal snapshots | Service under its mutex | Available by ID until replacement or restart |
| Current browser report, subscription, poll timer and form state | Vue page and useScanner | Current browser mount; unmount aborts outstanding fetches and closes the stream or polling timer |
| Published tag and rollout state | Release workflow, registry and WUD | Host Compose after verified tag publication |

Metadata-only reports can complete. Reuse additionally requires a retained asset. Missing URLs alone do not make a report partial. The cancellation signal takes precedence over all observations. A failed save publishes a partial in-memory report; a cache-index failure leaves the saved report accessible.

## ADR-009: Verification and release

Make targets define the application checks. CI chooses the Go race setting and provisions language runtimes and validator dependencies. The release workflow alone builds and exercises the production container and WUD upgrade/rollback. Local and deployed Compose files remain standalone because WUD rewrites the host manifest independently of the source checkout. Go sources, shell scripts and the Makefile use LF on every development platform.

## ADR-010: Report and download views

The asset endpoint serves the original files. The gallery and viewer download PNGs directly and convert JPEG and WebP to PNG in the browser on demand, using the displayed image at its natural resolution.

The scan service returns an independent snapshot for full and highest-rendition reads. YouTube filename families determine historical rendition ranking. The HTTP adapter selects the requested view and handles range and conditional responses using an open file from the store. Only the store resolves digest paths and opens asset files. The dependency check prevents a direct import of the YouTube adapter by HTTP handlers.

## ADR-011: Preview size

The exact dimensions are defined in `internal/domain/preview.json`. Go embeds this file and returns a value copy to the scanner and history queries. Vite uses the same dimensions for the historical gallery filter and the public homepage. Page hints govern candidate admission; decoded dimensions govern storage. A signed localized maxres candidate can still justify a fetch when its page dimensions describe the fallback.

## Provider compatibility

All metadata providers feed their declared thumbnail renditions into one admission function. Data API reports a map keyed by rendition name. Watch, search and channel pages supply arrays. Candidate validation retains the exact signed URL and records dimensions and provenance. Byte decoding and gallery grouping happen later.

Search cards require a target video ID and valid artwork before pairing a title with a cover. A present empty `simpleText` on a search card leaves its title empty. Watch and channel renderers can fall back to text runs and the verified channel tab can supply a title-only observation. Separate extraction preserves those differences. Historical filename-family ranking, compact SQL projection and standalone deployment manifests have distinct consumers as described in ADR-007, ADR-009 and ADR-010.

| Additional boundary | Owner and verification |
|---|---|
| Startup, configuration and logs | `cmd/server` configures structured logging and reads process settings. The scan service reports lifecycle events by scan ID. Provider network errors are sanitized in the YouTube client and the Data API visit records a redacted URL. |
| Public and authenticated routes | The deployment Nginx template owns authentication and TLS. The application marks private routes for crawler exclusion. The public homepage embeds its guide as HTML. |
| Dependencies and toolchain | Go module checksums and the Bun lockfile pin application dependencies. Make defines application checks, CI provisions tools and the release workflow verifies the built image. |
