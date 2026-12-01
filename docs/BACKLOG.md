# Architecture and product backlog

| Priority | Task | Acceptance |
|---|---|---|
| P0 | Validate live upstream behavior | Distinct real localized images and numbered variants, full observed URL, dimensions, hashes, source, reproducible date; no claim of exhaustive coverage. |
| P0 | Complete provider coverage | Separate InnerTube and channel-card discovery only where permitted; modern card renderers and explicit hl/gl selection; exact target-ID filtering and fixtures. |
| P0 | Robust placeholder catalog | Versioned verified fixture hashes; never reject valid 120×90 solely by dimensions. |
| P0 | Contract verification | OpenAPI 3.1, generated TypeScript and drift guards implemented; confirm full CI. Extend response-schema fixture validation as needed. |
| P0 | Retention and deletion | Configurable bounded storage, erase scan and unreferenced assets, policy-compliant expiry; no private data. |
| P0 | Verify release and deployment | Versioned archive updater and mocked rollback tests implemented; verify full CI, publish first stable tag, configure authenticated reverse proxy and timer on real host, test live rollback. |
| P1 | Better visual grouping | Conservative resolution-aware comparison, side-by-side differences; no automatic removal based on approximate hash. |
| P1 | Expanded exports | ZIP/CSV/TXT with source manifest, local images only and rights/retention review. |
| P1 | Research controls | Locale and region selection, provider toggles, raw JSON only after sanitization, rerun a single permitted candidate. |
| P1 | Browser end-to-end tests | Deterministic API fixture, scan/cancel/filter/history accessibility and screenshots. |
| P2 | Tracking and channel analysis | Only after explicit retention, rights and resource budget decisions. |

## Decisions awaiting confirmation
- Deployment host/architecture, reverse proxy and whether external access is private or public.
- Permitted use of undocumented providers and archival retention.
- License for the public repository (no license is selected on the owner's behalf).
- Whether to introduce access control inside the application instead of a trusted reverse proxy.

Do not widen public exposure or promise full A/B history while these remain open.
