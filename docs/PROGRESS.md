# Progress вЂ” foundation

Status: implementation in progress; first isolated branch, not a production release.

- [x] Establish ownership boundaries and architecture check.
- [x] Implement Go scan service, SQLite snapshots and SHA-256 image storage.
- [x] Standard CDN candidate discovery; experimental localized and numbered custom URL candidates.
- [x] Optional official Data API, experimental watch-page, search-card and channel-card metadata parsing.
- [x] Vue gallery with thumbnail downloads and a deduplicated tag list.
- [x] Deterministic parser, asset, storage, lifecycle and HTTP validation tests authored.
- [x] Implement stable-tag GHCR publication with a shared host-side WUD Compose trigger and ntfy rollout events.
- [x] OpenAPI 3.1, embedded Scalar, generated frontend contract integration and drift checks implemented.
- [x] Add a disposable WUD integration drill covering healthy upgrades, failed health checks, actual rollback and scan persistence.
- [x] Generated OpenAPI TypeScript bindings and updated npm lockfile in successful bootstrap run 46644928895 (commit a05b4333369b4e94ef3ce5655fc39d72199ea876); temporary workflow removed.
- [x] Normalize source and generate dependency lockfiles on GitHub runner (commit 4c5e8cff8a472dfe0af0b689a980eb0ff2a3d2db).
- [x] Local isolated-worktree verification of exact input.go and locales.json source blobs: URL parser and locale catalog tests passed under go test -race.
- [x] [CI run 46653713107](https://github.com/0xDive/TubePreview/actions/runs/46653713107) passed the application checks, production HTTP smoke test and disposable WUD rollout drill, including SQLite persistence across rollback, repeat polls, a WUD restart and a manual pin.
- [ ] Run authorized live research on known localized and alternative-thumbnail videos.
- [ ] Confirm reverse proxy authentication, DNS, production host, first stable release and WUD instance. No production changes made.
- [ ] Implement remaining MVP gates in BACKLOG.md.

Live watch and channel observations are recorded in RESEARCH.md. Both temporary bootstrap workflows are removed; dependency and contract regeneration now follow the canonical build workflow.

Current dependency list: Go sqlite3 driver and WebP decoder; Vue, Vite, TypeScript, Vue typechecker and the OpenAPI TypeScript generator (development-only). No parallel runtime stack. Build and delivery are defined but must not be described as passing until the corresponding workflow is observed.

## Architecture governance

- Provider configuration has one owner. The config endpoint reads the scanner capabilities, with a typed OpenAPI-checked response.
- Compact history projects each row once. A parity fixture compares the SQLite projection with the domain projection; a second test covers listing during the persistence handoff.
- Separated discovery from terminal publication. The domain derives completion and cache eligibility directly from the report. Persistence failure, wakeup, cancellation and cache reuse have service coverage.
- Reproduced an overlapping CDN refusal shortening a 900-second delay to 60 seconds. The client now keeps the longest outstanding deadline across image hosts. The deterministic transport test uses no external network.
- CI and local verification share Make targets for Go, the OpenAPI contract, generated frontend bindings and deployment configuration. Pull requests select ordinary Go tests; releases select vet and race tests.
- Locale visit descriptors now contain only request data. The ordered worker batch creates its own buffered replies, including for fallback visits and resampled cards.
- Report ranking and asset lookup moved behind the scan and store interfaces. HTTP regression fixtures cover historical mixed-size reports, subsequent full reads, byte ranges, HEAD, private cache headers and a missing digest.
- Three failing Vue lifecycle fixtures reproduced a late history lookup, an unwanted scan submission after leaving during configuration lookup, and two concurrent fallback polls. Studio requests now share a mount-scoped abort signal; the active stream owns one fallback transition. The shared frontend check runs these fixtures.
- One per-scan image collection now owns candidate admission, family deduplication, decoded-size checks, storage and historical image revalidation. Both individual and batched candidates use the same path. Locale planning receives the languages that still need page visits.
- Unified preview dimensions across candidate selection, historical hints, decoded asset retention, the studio filter and static HTML. Edge smoke checks on a fixture exercised both search forms, lower-size filtering, pixel and tag deduplication, clipboard text and the downloaded PNG bytes at 1329 and 390 px.
- Probe outcomes and thumbnail kinds now have typed domain definitions. The contract check compares every value with OpenAPI, including historical storage-limit reports. The localized history query uses the same kind as URL classification.
- The provider audit unified Data API and page rendition admission. Fixtures cover exact signed URLs, wrong video IDs and a search card with artwork and an explicitly empty title. The ownership map records provider-specific text behavior and historical view compatibility.
- [Linux verification run 46754304713](https://github.com/0xDive/TubePreview/actions/runs/46754304713) verified the Git tree of candidate 13b145a before building the image. Container startup and HTTP smoke checks passed in one minute. The WUD drill passed in 7m20s on a loopback registry, including a healthy update, rollback of an unhealthy image, retention of the SQLite scan record, stable polling after a WUD restart, recovery to the next version and a manual pin. The verification branch triggered the run without a release tag.

- The quick search checks the full-size WebP when the primary JPEG yields no usable cover. The localized studio viewer uses compact presentation events and groups observed title translations. RU and EN interface languages are independent of YouTube discovery locales.
