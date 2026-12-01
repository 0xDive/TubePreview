# Progress — foundation

Status: implementation in progress; first isolated branch, not a production release.

- [x] Establish ownership boundaries and architecture check.
- [x] Implement Go scan service, SQLite snapshots and SHA-256 image storage.
- [x] Standard CDN candidate discovery; experimental localized and numbered custom URL candidates.
- [x] Optional official Data API, experimental watch-page and search-card metadata parsing.
- [x] Vue gallery, metadata, diagnostics, history, cancel and JSON export.
- [x] Deterministic parser, asset, storage, lifecycle and HTTP validation tests authored.
- [x] Replace initial GHCR/SSH deployment with stable-tag GitHub Releases and a reusable host-side updater.
- [x] OpenAPI 3.1, embedded Scalar, generated frontend contract integration and drift checks implemented.
- [x] Mocked deployer transition tests passed locally in an isolated worktree; verified Git blob hashes match the committed script and tests (1c7dc35db7daf489a38c21e6866dc3e4fe8b7547 / 4412d5954337e42686c40dc58e71d687fdb68330).
- [x] Generated OpenAPI TypeScript bindings and updated npm lockfile in successful bootstrap run 46644928895 (commit a05b4333369b4e94ef3ce5655fc39d72199ea876); temporary workflow removed.
- [x] Normalize source and generate dependency lockfiles on GitHub runner (commit 4c5e8cff8a472dfe0af0b689a980eb0ff2a3d2db).
- [x] Local isolated-worktree verification of exact input.go and locales.json source blobs: URL parser and locale catalog tests passed under go test -race.
- [ ] Observe successful full CI, race tests, frontend build and container smoke test. The new validation workflow is running; inspect its final results before merging.
- [ ] Run authorized live research on known localized and alternative-thumbnail videos.
- [ ] Confirm reverse proxy authentication, DNS, production host, first stable release and updater timer. No production changes made.
- [ ] Implement remaining MVP gates in BACKLOG.md.

No live upstream validation has been completed in the development environment. The GitHub connector provides isolated feature-branch writes; direct network access to clone/install from this sandbox is unavailable. Both temporary bootstrap workflows are removed; dependency and contract regeneration now follow the canonical build workflow.

Current dependency list: Go sqlite3 driver and WebP decoder; Vue, Vite, TypeScript, Vue typechecker and the OpenAPI TypeScript generator (development-only). No parallel runtime stack. Build and delivery are defined but must not be described as passing until the corresponding workflow is observed.
