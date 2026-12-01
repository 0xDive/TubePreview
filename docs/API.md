# HTTP API v1

The canonical wire contract is [api/openapi/openapi.yaml](../api/openapi/openapi.yaml) (OpenAPI 3.1). Go serves the embedded contract at /api/openapi.yaml and the Scalar reference at /api/docs. Documentation uses the same pinned Scalar script and integrity hash as Rofls Stars; the YAML remains available offline.

Generate the frontend types with `cd frontend && npm ci && npm run generate:api`. Never manually duplicate wire types. The generated file is checked in and CI rejects drift. The Go domain retains explicit behavior and JSON serialization; scripts/check-openapi.py guards route coverage, field names, required fields and domain enums, in addition to OpenAPI specification validation.

Production authentication is at the trusted reverse proxy. The API does not expose a server-side deploy or arbitrary URL-fetch endpoint.
