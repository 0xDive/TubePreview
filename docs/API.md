# HTTP API v1

The canonical wire contract is [api/openapi/openapi.yaml](../api/openapi/openapi.yaml) (OpenAPI 3.1). Go serves the embedded contract at /api/openapi.yaml and the Scalar reference at /api/docs. Documentation uses the same pinned Scalar script and integrity hash as Rofls Stars; the YAML remains available offline.

Regenerate the frontend types using Hey API from the repository root with `cd frontend && bun install --frozen-lockfile && bun run --bun generate:api`. Never manually duplicate wire types. The generated output is checked in and CI rejects drift. The Go domain retains explicit behavior and JSON serialization; scripts/check-openapi.py guards route coverage, field names, required fields and domain enums, in addition to OpenAPI specification validation.

Production authentication is at the trusted reverse proxy. The API does not expose a server-side deploy or arbitrary URL-fetch endpoint.

## Studio display snapshots
The studio requests `view=display` on scan creation, retrieval, and the per-scan event stream. The list operation with this view returns only active jobs. Display snapshots contain state, progress, unique full-size covers, observed titles with locale labels, and tags. Diagnostic v1 clients can still request the original snapshot. The display stream skips updates with identical display content. API errors support English (default) and Russian via Accept-Language. Machine-readable scan states and user video content keep their original values.
