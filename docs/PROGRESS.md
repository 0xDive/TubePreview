# Progress вЂ” foundation

Status: implementation in progress; first isolated branch, not a production release.

- [x] Establish ownership boundaries and architecture check.
- [x] Implement Go scan service, SQLite snapshots and SHA-256 image storage.
- [x] Standard CDN candidate discovery; experimental localized and numbered custom URL candidates.
- [x] Optional official Data API, experimental watch-page and search-card metadata parsing.
- [x] Vue gallery, metadata, diagnostics, history, cancel and JSON export.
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

No live upstream validation has been completed in the development environment. Both temporary bootstrap workflows are removed; dependency and contract regeneration now follow the canonical build workflow.

Current dependency list: Go sqlite3 driver and WebP decoder; Vue, Vite, TypeScript, Vue typechecker and the OpenAPI TypeScript generator (development-only). No parallel runtime stack. Build and delivery are defined but must not be described as passing until the corresponding workflow is observed.
