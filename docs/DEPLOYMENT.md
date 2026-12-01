# Tag-driven delivery and rollback

Production is pull-based, not SSH-push. The release workflow follows the stable-tag and draft-publication pattern used by TwirChat, while keeping the registry-free archive transport used by DotBoty. TubePreview is the first consumer of the generic GoDive updater. No GHCR, incoming SSH from CI, mutable latest image tag, or auto-executed release shell script is needed.

## Release contract

After main passes CI, create a new annotated stable version tag on a commit reachable from main:

```sh
git switch main
git pull --ff-only
git tag -a v0.1.0 -m 'TubePreview v0.1.0'
git push origin v0.1.0
```

The tag workflow repeats all validation, builds one linux/amd64 image, runs HTTP smoke checks, saves that same image (no second build), and publishes a complete GitHub Release only after assets are uploaded. An already published version cannot be overwritten by the workflow. A failed draft can be retried on its unchanged source tag. Never move or delete published tags; protect v* tags and release assets with repository rules and restricted release permissions. CI publication is not itself a server deployment.

Each platform uses:
- image-linux-amd64.tar.gz — Docker save archive (gzip), exact tested image.
- release-linux-amd64.json — schemaVersion 1, repository, tag, commit, platform, image, imageId, archive, archiveSha256, archiveBytes.
- SHA256SUMS-linux-amd64 — manual verification of both release assets.

The image name is the configured local image repository, colon, stable tag, hyphen, first 12 source SHA characters. The manifest's imageId is the full Docker image ID, not a mutable registry tag. Source, revision and version OCI labels are verified as well. The updater validates asset metadata and SHA-256 before loading. This is integrity and release-publisher trust, not independent code signing.

## First production installation (one time)

Requirements: Linux systemd host, Docker Engine and Compose v2 with --wait/--pull never, Bash, curl, jq, flock (util-linux), GNU coreutils; public GitHub repository and sufficient disk. The current TubePreview release job produces linux/amd64. An arm64 app can use the same updater if its publisher supplies matching assets.

Create /opt/tubepreview/compose.yaml and .env from this repository's current reviewed version. Configure the loopback port (default 8081), optional YouTube API key and experimental provider setting. Keep .env private. Check the port on the real host, and adapt deploy/nginx/tubepreview.conf.example to the existing GoDive Nginx/Cloudflare/TLS setup. The example uses Basic Auth across the site including API docs. Do not expose the container port publicly. Verify the Nginx config before reload.

As the host administrator, from a reviewed repository checkout:

```sh
sudo install -d -m 0755 /opt/tubepreview
sudo install -m 0644 compose.yaml /opt/tubepreview/compose.yaml
sudo install -m 0600 .env.example /opt/tubepreview/.env
# Edit /opt/tubepreview/.env before enabling updates.

sudo install -d -m 0700 /etc/godive-deployer /var/lib/godive-deployer
sudo install -m 0755 deploy/deployer.sh /usr/local/sbin/godive-deployer
sudo install -m 0600 deploy/tubepreview.example.json /etc/godive-deployer/tubepreview.json
sudo install -m 0644 deploy/systemd/godive-deployer@.service /etc/systemd/system/
sudo install -m 0644 deploy/systemd/godive-deployer@.timer /etc/systemd/system/

sudo systemctl daemon-reload
# After the first stable release exists:
sudo godive-deployer sync tubepreview
sudo systemctl enable --now godive-deployer@tubepreview.timer
```

On an existing unmanaged running service, stop that service without removing its data before first managed deployment. The updater refuses to take over an untracked running service. Do not use down -v. Keep the Compose project and volume names stable; back up SQLite/data before migrating any existing installation.

The timer checks GitHub after boot and approximately every two minutes after the last run, plus a small random delay. Only a fully published stable release can update production. API rate limiting/network errors can delay discovery; the next poll can retry. The public GitHub API has a shared unauthenticated rate budget: increase the timer interval for multiple applications on the same host. Trigger an immediate check manually:

```sh
sudo systemctl start godive-deployer@tubepreview.service
sudo journalctl -u godive-deployer@tubepreview.service -n 100 --no-pager
```

## Rollback and version controls

```sh
sudo godive-deployer status tubepreview
sudo godive-deployer versions tubepreview
sudo godive-deployer rollback tubepreview
sudo godive-deployer rollback tubepreview v0.1.0
sudo godive-deployer deploy tubepreview v0.2.0
sudo godive-deployer pause tubepreview
sudo godive-deployer resume tubepreview
sudo godive-deployer sync tubepreview
```

A manual deploy/rollback pins the selected version, so the timer cannot undo the decision. Resume explicitly returns to automatic upgrades. An automatic activation failure restores the last healthy image, remembers the rejected tag and skips that tag on later sync; a newer stable tag may still deploy. Download/verification errors leave the service untouched and may be retried on later sync. A failed rollback pins automation and marks the application degraded; manually deploy a healthy release before resuming.

The service waits for Docker health, verifies the running image ID and checks the configured loopback HTTP readiness endpoint. A per-app flock prevents concurrent mutations. State is written using atomic rename, and the next mutating invocation recovers an interrupted pending activation. current means last known healthy release; it is not proof of present container health. Inspect Docker and journal for current runtime diagnostics.

Application data and host .env are never replaced by release assets. The updater does not automatically restore databases; automatic rollback requires backward-compatible schema/data changes. Take a consistent backup before schema changes and use a coordinated operator-managed restore if necessary. A single Compose service has a brief interruption during recreation; this is not blue-green deployment.

## Reuse for other GoDive projects

Install the updater and systemd templates once. For each additional public repository, add a root-owned /etc/godive-deployer/<app>.json with repository, platform, local image repository, stable Compose project/service, composeFile, envFile, imageVariable, healthUrl and waitSeconds. Enable the corresponding instance timer. The Compose service must resolve its image from the configured environment variable, have a Docker healthcheck and expose a loopback readiness endpoint. Publish the matching versioned release manifest/archives using package-release.sh or the same documented contract.

Config, script, Compose and state are operator-controlled: Docker access is effectively host-root access. Never allow the web app or an untrusted repository to change these files. Only trust repositories whose release publishing permissions you control. No deployer web endpoint is exposed.

The updater changes one Compose service per configured app and supports linux/amd64 or linux/arm64 artifacts. It does not update arbitrary multi-service topologies, replace Compose definitions, update itself from a release, manage DNS/credentials, or fetch private repository assets. Such changes require a reviewed host configuration step. Keep old images for fast rollback; version manifests persist under /var/lib/godive-deployer/<app>/releases. Monitor disk usage and prune obsolete images deliberately (do not delete the current or previous healthy image). If an old image is pruned, the updater can redownload its unchanged published archive.

## Verification

Run bash deploy/tests/deployer_test.sh for deterministic GitHub/Docker simulations. CI additionally validates the real Compose file, API contract and Docker image smoke tests. Production installation and live rollback require access to the actual host and are not established by the mocked tests.
