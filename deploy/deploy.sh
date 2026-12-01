#!/bin/sh
# Run on a pre-provisioned host as the dedicated deployment account.
# Never delete the persistent volume; failed rollouts restore the last release.
set -eu
image="${{1:?image digest is required}"
if ! printf '%s\n' "$image" | grep -Eq '^ghcr\.io/0xdive/tubepreview@sha256:[a-f0-9]{64}$'; then
  echo "Invalid release image" >&2
  exit 1
fi
test -f .env
test -f compose.yaml.next
umask 077
printf 'TUBEPREVIEW_IMAGE=%s\n' "$image" > .release.env.next
compose() {
  file="$1"
  release="$2"
  shift 2
  docker compose -p tubepreview --env-file .env --env-file "$release" -f "$file" "$@"
}
if compose compose.yaml.next .release.env.next pull &&
   compose compose.yaml.next .release.env.next up -d --no-build --wait --wait-timeout 90; then
  mv compose.yaml.next compose.yaml
  mv .release.env.next .release.env
  echo "Deployment healthy: $image"
else
  echo "Deployment failed; restoring previous release if available" >&2
  if [ -f compose.yaml ] && [ -f .release.env ]; then
    compose compose.yaml .release.env up -d --no-build --wait --wait-timeout 90 || echo "Rollback needs operator attention" >&2
  else
    compose compose.yaml.next .release.env.next stop || true
  fi
  exit 1
fi
