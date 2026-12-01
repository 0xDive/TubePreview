# HTTP API v1

Same-origin JSON; a trusted reverse proxy must protect the entire application. No upstream proxy endpoint.

| Method | Route | Response |
|---|---|---|
| GET | /healthz | 200 status ok, or 503 |
| GET | /api/v1/config | locales, experimental, hasAPIKey |
| POST | /api/v1/scans | 202 scan snapshot; 400 invalid input; 409 single active scan |
| GET | /api/v1/scans | Last 20 persisted scans plus active/last failed persistence |
| GET | /api/v1/scans/{id} | Scan snapshot or 404 |
| GET | /api/v1/scans/{id}/events | SSE data: JSON snapshot, closes on terminal status |
| POST | /api/v1/scans/{id}/cancel | 202 cancellation requested or 404 |
| GET | /api/v1/assets/{sha} | Validated local image by SHA-256 or 404 |

Request: {"input":"https://youtu.be/dQw4w9WgXcQ","mode":"deep","locales":["ja","en-US"]}

State: queued, running, completed, partial, failed, canceled.
Probe outcomes: ok, not_found, blocked, skipped_cooldown, unavailable, invalid_image, error, storage_limit.

Scan budgets are conservative caps on checks (including cooldown skips); planned can grow when responses discover candidate URLs. Complete means the planned checks ran without an unresolved upstream failure, not that every real variant was discovered. Locale codes requested and observed are separate. API-key URLs are redacted; signed CDN URLs are retained as returned.
