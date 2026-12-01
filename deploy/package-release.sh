#!/usr/bin/env bash
# Package exactly the already tested local Docker image. No rebuild or registry.
set -euo pipefail
[[ $# == 6 ]] || { echo "usage: $0 owner/repo image-repository vX.Y.Z commit linux/amd64 output-dir" >&2; exit 2; }
repository=$1 image_repo=$2 tag=$3 commit=$4 platform=$5 output=$6
[[ $repository =~ ^[A-Za-z0-9][A-Za-z0-9_.-]*/[A-Za-z0-9][A-Za-z0-9_.-]*$ ]]
[[ $image_repo =~ ^[a-z0-9][a-z0-9._/-]*$ ]]
[[ $tag =~ ^v(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$ ]]
[[ $commit =~ ^[a-f0-9]{40}$ && $platform =~ ^linux/(amd64|arm64)$ ]]
image=$image_repo:$tag-${commit:0:12}
arch=${platform#linux/}
archive=image-linux-$arch.tar.gz
manifest=release-linux-$arch.json
mkdir -p "$output"
[[ ! -e $output/$archive && ! -e $output/$manifest ]]
id=$(docker image inspect "$image" | jq -er --arg platform "$platform" --arg commit "$commit" --arg tag "$tag" --arg source "https://github.com/$repository" '
  select(length == 1) | .[0] |
  select((.Os + "/" + .Architecture) == $platform and
    .Config.Labels["org.opencontainers.image.revision"] == $commit and
    .Config.Labels["org.opencontainers.image.version"] == $tag and
    .Config.Labels["org.opencontainers.image.source"] == $source) |
  .Id | select(test("^sha256:[a-f0-9]{64}$"))
')
docker save "$image" | gzip -1 > "$output/$archive"
size=$(stat -c %s "$output/$archive")
((size > 0 && size <= 1073741824))
hash=$(sha256sum "$output/$archive" | cut -d' ' -f1)
jq -n --arg repo "$repository" --arg tag "$tag" --arg commit "$commit" --arg platform "$platform" \
  --arg image "$image" --arg id "$id" --arg archive "$archive" --arg hash "$hash" --argjson size "$size" \
  '{schemaVersion:1,repository:$repo,tag:$tag,commit:$commit,platform:$platform,image:$image,imageId:$id,archive:$archive,archiveSha256:$hash,archiveBytes:$size}' \
  > "$output/$manifest"
(cd "$output" && sha256sum "$archive" "$manifest" > "SHA256SUMS-linux-$arch")
