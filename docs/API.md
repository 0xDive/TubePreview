# HTTP API v1

The canonical wire contract is [api/openapi/openapi.yaml](../api/openapi/openapi.yaml) (OpenAPI 3.1). Go serves the embedded contract at /api/openapi.yaml and the Scalar reference at /api/docs. Documentation uses the same pinned Scalar script and integrity hash as Rofls Stars; the YAML remains available offline.

Regenerate the frontend types using Hey API from the repository root with `cd frontend && bun install --frozen-lockfile && bun run --bun generate:api`. Never manually duplicate wire types. The generated output is checked in and CI rejects drift. The Go domain retains explicit behavior and JSON serialization; scripts/check-openapi.py guards route coverage, field names, required fields and domain enums, in addition to OpenAPI specification validation.

Production authentication is at the trusted reverse proxy. The API does not expose a server-side deploy or arbitrary URL-fetch endpoint.

The video input also accepts a public signed card URL of the form `https://i.ytimg.com/vi/{videoId}/hq720_custom_{1|2|3}.jpg?sqp=…&rs=…`. Supply the original query intact. Validation extracts the video ID without a network request. A scan verifies the image and can reuse its URL as a hint in subsequent extended searches.

## Studio display snapshots
The studio requests `view=display` on scan creation, retrieval, and the per-scan event stream. The list operation with this view returns only active jobs. Display snapshots contain state, progress, unique covers at the best available size per variant, observed titles with locale labels, and tags. Diagnostic v1 clients can still request the original snapshot. The display stream skips updates with identical display content. API errors support English (default) and Russian via Accept-Language. Machine-readable scan states and user video content keep their original values.

## Concurrent searches

Keep the server-issued `tp_session` cookie across creation, history, reads, SSE and cancellation. Each session receives a private scan ID. A client that loses this cookie must start a new search. Older reports without a session remain readable by their original IDs. Asset downloads continue to use content hashes.

A POST returns HTTP 202 with a queued, running or cached snapshot. Subscribe immediately, including while queued. SSE comments keep idle connections alive. Matching in-flight requests share work across sessions. Canceling one session detaches it and the final cancellation stops the worker. Refresh skips persisted cache entries and can join a matching active job. HTTP 409 indicates a full queue or a shared job at its 1024-session limit.
