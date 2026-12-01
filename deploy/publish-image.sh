#!/usr/bin/env bash
# Called only by the serialized, tag-only publication job after Docker smoke tests.
set -euo pipefail

target="ghcr.io/${GITHUB_REPOSITORY,,}:$RELEASE_TAG"
git fetch --no-tags origin "refs/tags/$RELEASE_TAG"
test "$(git rev-parse 'FETCH_HEAD^{commit}')" = "$RELEASE_SHA"
git merge-base --is-ancestor "$RELEASE_SHA" origin/main
[[ "$RELEASE_TAG" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]

# A rerun may have completed the push and lost its runner before writing the summary.
# Accept only the original source/version. Any error other than a missing manifest stops publication.
if skopeo inspect --no-tags "docker://$target" > remote.json 2> registry-error; then
  digest=$(jq -er --arg sha "$RELEASE_SHA" --arg version "$RELEASE_TAG" --arg source "$GITHUB_SERVER_URL/$GITHUB_REPOSITORY" '
    select(.Labels["org.opencontainers.image.revision"] == $sha and
           .Labels["org.opencontainers.image.version"] == $version and
           .Labels["org.opencontainers.image.source"] == $source) | .Digest' remote.json)
  echo "Version already published at $digest"
else
  if ! grep -Eiq 'manifest unknown|name unknown' registry-error; then cat registry-error >&2; exit 1; fi
  skopeo copy --digestfile published.digest "docker-archive:verified/image.tar" "docker://$target"
  digest=$(cat published.digest)
fi
[[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]
printf 'Published `%s@%s` from `%s`.\n' "$target" "$digest" "$RELEASE_SHA" >> "$GITHUB_STEP_SUMMARY"
