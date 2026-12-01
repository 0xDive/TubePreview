# Architecture and ownership

## ADR-001: Modular monolith
Accepted for foundation. Go HTTP process + Vue 3 static assets, SQLite and local content-addressed image storage. No separate CLI, external queue, Redis, or browser process. A single active scan protects a personal instance. The UI does not send arbitrary upstream URLs. A public multi-user service would require authentication, quotas, storage limits and job isolation.

## Dependency map

```mermaid
flowchart TD
  Vue[Vue presentation and scan session] --> API[HTTP API / SSE]
  API --> Scan[Scan service / one active job]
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
Standard, localized, numbered custom and generated frame candidates are observed independently. The stored probe includes provider, requested/observed locale, URL and outcome. Preserve signatures. A custom_N marker does not establish an active experiment. 404 is an unavailable URL, not proof a language has no thumbnail. 403/429 cool down the whole image host family. The scan budget and actual coverage are explicit.

## ADR-003: Storage
SQLite uses WAL and stores a JSON snapshot for completed/partial/canceled jobs; content-addressed files hold validated image bytes. Active state belongs to the scan service, not the database. A terminal snapshot becomes visible after persistence; if persistence fails, the last result remains in memory and the worker slot is released. Exact decoded pixel hashes group identical pixels only; different resolutions may remain separate. Retention and deletion are a release gate before long-running public operation.

## ADR-004: Deployment
Container is non-root, loopback-bound through Compose, one persistent volume. Only validated stable tags reachable from main publish a complete GitHub Release. The artifact manifest identifies the exact tested Docker image and archive checksum. A generic host-side updater owns release selection, pinning, locking, verification, pending activation recovery and rollback. Host Compose/env and durable application data are separate from release artifacts. DNS/TLS/auth live at the existing GoDive Nginx reverse proxy. Deploy requires explicit host installation. See docs/DEPLOYMENT.md.

## ADR-005: Complexity budget
No extra router or Pinia until the standard router or a page-owned composable becomes inadequate. No automatic perceptual merging, background tracking, distributed jobs or arbitrary URL proxy in foundation. Each subsequent change must delete obsolete implementations when safe and add a machine-enforced boundary where useful.
