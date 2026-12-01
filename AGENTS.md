# TubePreview engineering contract

Read docs/ARCHITECTURE.md, docs/PROGRESS.md, and docs/BACKLOG.md before changing code.

- Use isolated Git worktrees and feature branches; one coherent behavioral change per commit. Never force-push main or deploy from a feature branch.
- The backend owns validation, upstream requests, budgets, scan state and source classification. The frontend displays snapshots; do not reimplement scan business rules in Vue.
- internal/youtube is the only outbound YouTube network boundary. Preserve observed signed URLs, exact video IDs and provenance. Do not bypass upstream restrictions, forge signatures, rotate identities or treat denial as absence.
- internal/store owns persistence and paths. Assets are addressed by SHA-256; a URL is not the identity of an image. Do not use perceptual similarity to silently merge translated text.
- Prefer existing canonical modules to wrappers. Add dependencies only when their net complexity is lower. Remove replaced code in the same migration.
- Keep API changes backward compatible or explicitly versioned. Test with deterministic fixtures; live YouTube experiments are optional and must be clearly separated.
- All changes must pass gofmt, go vet, go test -race, the architecture test, frontend typecheck/build and container smoke test. Verify against real CI status before claiming readiness.
- Record product decisions and blocked research; do not claim complete discovery or active A/B experiments from a filename alone.
- Production is authenticated, behind TLS, and loopback-bound by default. Never commit API keys, SSH keys, private cookies or raw upstream credentials.
