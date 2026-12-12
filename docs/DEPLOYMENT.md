# Tag-driven deployment

GitHub Actions publishes the tested Linux amd64 image to GHCR. A single WUD instance on the VPS discovers stable image tags, updates the application Compose file and reports the rollout through ntfy. Nginx serves the application on HTTPS with authentication. The app listens on the host's loopback interface and stores scans and images in the existing `tubepreview_data` volume.

## First installation

1. Protect `main` and restrict creation, updates and deletion of stable Git tags to release maintainers. Give the repository's Actions workflow write access to its GHCR package. Limit package writers to the release workflow and trusted administrators. Use a public package for anonymous pulls. Package visibility is configured separately from repository visibility.
2. Publish the first release as described below. Verify the digest from the Actions summary. On the VPS, create `/opt/tubepreview` and `/opt/godive-wud`. Copy `deploy/compose.yaml` to `/opt/tubepreview/compose.yaml`, and `.env.example` to `/opt/tubepreview/.env`. Set the literal `image:` tag in that Compose file to the actual published version. The template assumes `v0.1.0`.
3. Bootstrap the application from its directory. For an existing installation, take a consistent SQLite and asset backup, keep its Compose project and volume names and disable the old updater before starting WUD. Run the existing host's authenticated TLS reverse proxy against `127.0.0.1:8081`. A template is in `deploy/nginx/`.

   ```sh
   cd /opt/tubepreview
   docker compose pull app
   docker compose up -d --wait app
   curl -fsS http://127.0.0.1:8081/healthz
   ```

4. Copy `deploy/wud/compose.yaml` to `/opt/godive-wud/compose.yaml`. Create a mode-0600 `.env` in that directory. Set `WUD_AUTH_ADMIN_PASSWORD` to a generated password (for example, from `openssl rand -hex 32`). WUD requires an initial administrator even when its HTTP server is disabled. Set `NTFY_URL` to the ntfy server and `NTFY_TOPIC` to a topic the operator subscribes to. For a protected topic add `WUD_TRIGGER_NTFY_DEPLOY_AUTH_TOKEN` to that file. Keep the application and WUD env files separate.
5. From `/opt/godive-wud` run `docker compose up -d` and inspect `docker compose logs wud` for component registration errors. WUD mounts the application directory read/write to replace Compose atomically and persists its watcher database in its own volume. Its Docker socket grants host-level administration. The host configuration disables the WUD HTTP server. Only explicitly opted-in workloads receive updates. To enroll another app, mount its Compose directory and opt in on its service.

For an existing systemd installation, stop and disable the TubePreview instance with `sudo systemctl disable --now godive-deployer@tubepreview.timer`. Wait for any running `godive-deployer@tubepreview.service` to finish. Preserve its cached images and existing volume during the handover.

## Publish a version

Create a new stable `vX.Y.Z` tag on a reviewed commit reachable from `main` and push that tag. For example, after checking out the intended release commit:

```sh
git tag -a v0.1.1 -m 'TubePreview v0.1.1'
git push origin refs/tags/v0.1.1
```

Pull requests to `main` use one required job named **Go, OpenAPI and Vue**. Go, frontend, OpenAPI and deployment checks run concurrently on the same Ubuntu runner. Each new push cancels the previous run for that PR. A PR confined to `README.md` and `docs/` reports success without checkout or tool setup. The file check includes rename sources and falls back to full checks when the changed-file list is missing or incomplete. Keep the workflow enabled for every PR so the required status is always reported. Pushes to `main` run independently, with documentation-only pushes filtered out.

Release runs four independent application jobs alongside the image build. Two Go race jobs split the scan package from all other packages. The core job also checks formatting, module files and vet results for the whole repository. The frontend job checks generated types, tests and type checking. The production bundle is built once in Docker and exercised by the HTTP smoke test. The fourth job checks OpenAPI and deployment configuration. Publication requires all four jobs and the image and rollout tests to pass.

After the workflow is on the default branch, use Actions → Release → Run workflow to rehearse a branch without publishing. A version-tag push publishes the verified Docker archive to GHCR after both branches of the workflow succeed. The job summary records the image reference, digest and source commit. An existing tag with matching release metadata retains its digest on a rerun. A conflict or registry error stops publication. Fixes get a fresh version number.

Release builds reuse the Linux amd64 BuildKit cache stored in the separate `tubepreview-buildcache` GHCR package. Stable tags and runs from `main` share the release cache. Manual branch rehearsals use a separate cache tag. The Go build stage compiles SQLite and HTTP dependencies before copying the application so a source edit can reuse that layer. A cold or unavailable cache leaves the image build and release checks in place.

## Observe the deployment

The Actions summary identifies the published artifact. WUD polls every two minutes (registry tag caching can delay discovery) and sends the result from the VPS to ntfy. The update-available message identifies the old and candidate versions, including for a project-wide rollback. Success confirms the version change. Failure identifies the attempted update. The rollback event reports whether WUD restored the service. Compare the running tag, digest and Docker health with the publication record:

```sh
cd /opt/tubepreview
cid=$(docker compose ps -q app)
docker inspect --format '{{.Config.Image}} {{.State.Health.Status}}' "$cid"
docker image inspect --format '{{json .RepoDigests}}' "$(docker inspect --format '{{.Image}}' "$cid")"
curl -fsS http://127.0.0.1:8081/healthz
```

Expect a brief interruption during recreation. WUD waits up to 90 seconds for Docker health. The image checks `/healthz`, including SQLite connectivity. An unhealthy replacement triggers restoration of the archived container and Compose file. Read the notification and check the running version. If rollback itself fails, stop the WUD instance and inspect its logs and archived container before manually starting a known-good version.

The server-side Compose file holds the current image tag. Apply future configuration changes as edits to that file. Recopying the repository template would reset the selected version. New required environment variables, port changes and volume changes need a separate host configuration change before publishing an image that depends on them.

## Pause, rollback and resume

For a later defect found after health validation:

1. Wait for any in-progress rollout to finish. Stop WUD from `/opt/godive-wud` with `docker compose stop wud` to avoid a race while editing the app. This briefly pauses monitoring for all enrolled apps.
2. In `/opt/tubepreview/compose.yaml` set `wud.watch: "false"` and select the previous known-good image tag. From that directory run `docker compose pull app && docker compose up -d --wait app`. Confirm the running tag, digest, health and scan history.
3. Restart WUD with `docker compose start wud` from its own directory. The pinned app remains excluded. To resume after publishing a fix, restore `wud.watch: "true"` and run `docker compose up -d --wait app` from the application directory.

Image rollback preserves the SQLite and asset volume. Migrations must allow the previous version to read data written by the new version. Take a consistent backup and plan a coordinated restore for incompatible schema changes.

## Rehearse on an isolated Docker host

GitHub CI runs `bash deploy/tests/wud-rollout.sh <local-image>` on a disposable Linux Docker runner. It pushes healthy and unhealthy versions only to a loopback test registry. It checks the running tag and health, Compose contents, a persisted SQLite record, notification delivery, subsequent polls across a WUD restart, recovery to the next version and a manual pin. Use a dedicated test daemon for a manual rehearsal. Its Linux host-network fixture uses the local ports 15100, 18081 and 18182 and disposable Compose projects `wud-drill` and `tubepreview-drill`.

[WUD Compose rollout and rollback](https://getwud.app/docs/configuration/triggers/docker-compose/) Р В РІР‚в„ўР вЂ™Р’В· [WUD notification events](https://getwud.app/docs/configuration/triggers/) Р В РІР‚в„ўР вЂ™Р’В· [GitHub Container Registry](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry)

The static Russian homepage is public and the studio is under /studio/. The Nginx template allows anonymous GET access to the homepage, /privacy/, /terms/, built frontend files, favicon, robots.txt and sitemap.xml. The exact route `POST /api/v1/video/validate` is public so the homepage can validate link syntax locally on the server. It performs no YouTube requests or scans. The studio, remaining API routes, scan history and downloaded images inherit Basic authentication. Update the Nginx template on the host when deploying this homepage. The build uses the template domain https://tubepreview.godive.dev for the canonical URL and sitemap. Set the Docker build argument VITE_PUBLIC_ORIGIN to your HTTPS origin for a different domain. Verify the homepage and legal pages return 200 without authentication and /studio/ and /api/v1/scans return 401. Before wider access, identify the operator on the privacy page and confirm the published contact is monitored. If you enable YouTube Data API, also review its developer policies on user agreement, the retention of API data, and collecting information from YouTube pages.
