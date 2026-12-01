# TubePreview engineering contract

Read docs/ARCHITECTURE.md, docs/PROGRESS.md, and docs/BACKLOG.md before changing code.

- Use isolated Git worktrees and feature branches; one coherent behavioral change per commit. Never force-push main or deploy from a feature branch.
- The backend owns validation, upstream requests, budgets, scan state and source classification. The frontend displays snapshots; do not reimplement scan business rules in Vue.
- internal/youtube is the only outbound YouTube network boundary. Preserve observed signed URLs, exact video IDs and provenance. Do not bypass upstream restrictions, forge signatures, rotate identities or treat denial as absence.
- internal/store owns persistence and paths. Assets are addressed by SHA-256; a URL is not the identity of an image. Do not use perceptual similarity to silently merge translated text.
- Prefer existing canonical modules to wrappers. Add dependencies only when their net complexity is lower. Remove replaced code in the same migration.
- Keep API changes backward compatible or explicitly versioned. Update api/openapi/openapi.yaml and regenerate TypeScript bindings in the same commit; never hand-edit generated types. Test with deterministic fixtures; live YouTube experiments are optional and must be clearly separated.
- All changes must pass gofmt, go vet, go test -race, the architecture test, frontend typecheck/build and container smoke test. Verify against real CI status before claiming readiness.
- Record product decisions and blocked research; do not claim complete discovery or active A/B experiments from a filename alone.
- Production is authenticated, behind TLS, and loopback-bound by default. Only validated stable tags on main may produce deployable releases; never move published tags or replace published assets. GitHub Actions publishes the verified image to GHCR. WUD manages the host Compose image version and reports rollout outcomes. Preserve the application data volume. No deployer endpoint in the web app. Never commit API keys, SSH keys, private cookies or raw upstream credentials.

For frontend design, use [Impeccable](https://github.com/pbakaus/impeccable) with PRODUCT.md and DESIGN.md. Verify the search, cover downloads, and tag list at desktop and mobile widths.
