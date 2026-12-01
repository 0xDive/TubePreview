#!/usr/bin/env bash
# Trusted, host-side updater for versioned GitHub release artifacts and a single Compose service.
set -euo pipefail
umask 077

usage() {
  cat <<'HELP'
Usage: godive-deployer <sync|status|versions|pause|resume|deploy|rollback> <app> [vX.Y.Z]
  sync              Deploy a newer published stable release unless pinned.
  status            Show the last known healthy release and deployment state.
  versions          List cached, verified release manifests.
  pause / resume    Disable / enable automatic upgrades.
  deploy <tag>      Deploy an explicit release and pin it.
  rollback [tag]    Deploy the previous healthy release (or explicit tag) and pin it.
HELP
}
fail() { printf 'deployer: %s\n' "$*" >&2; exit 1; }
log() { printf 'deployer: %s\n' "$*" >&2; }
[[ $# -ge 2 && $# -le 3 ]] || { usage; exit 2; }
action=$1 app=$2 requested=${3:-}
[[ $app =~ ^[a-z0-9][a-z0-9_-]{0,62}$ ]] || fail 'invalid application name'
case "$action" in
  sync|status|versions|pause|resume) [[ $# == 2 ]] || fail 'unexpected argument' ;;
  deploy) [[ $# == 3 ]] || fail 'deploy requires a tag' ;;
  rollback) ;;
  *) usage; exit 2 ;;
esac
for tool in jq flock; do command -v "$tool" >/dev/null || fail "$tool is required"; done
config=${GODIVE_CONFIG_DIR:-/etc/godive-deployer}/$app.json
state_dir=${GODIVE_STATE_DIR:-/var/lib/godive-deployer}/$app
[[ -f $config ]] || fail "configuration not found: $config"
valid_tag() { [[ $1 =~ ^v(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$ ]]; }
[[ -z $requested ]] || valid_tag "$requested" || fail 'stable vX.Y.Z tag required'

# Configuration belongs to the operator, not to the application or release artifact.
repository=$(jq -er '.repository | strings' "$config")
image_repository=$(jq -er '.imageRepository | strings' "$config")
platform=$(jq -er '.platform | strings' "$config")
compose_file=$(jq -er '.composeFile | strings' "$config")
env_file=$(jq -er '.envFile | strings' "$config")
project=$(jq -er '.project | strings' "$config")
service=$(jq -er '.service | strings' "$config")
image_var=$(jq -er '.imageVariable | strings' "$config")
health_url=$(jq -er '.healthUrl | strings' "$config")
wait_seconds=$(jq -er '.waitSeconds // 90 | select(type == "number" and floor == . and . >= 10 and . <= 300)' "$config")
[[ $repository =~ ^[A-Za-z0-9][A-Za-z0-9_.-]*/[A-Za-z0-9][A-Za-z0-9_.-]*$ ]] || fail 'invalid repository'
[[ $image_repository =~ ^[a-z0-9][a-z0-9._/-]*$ ]] || fail 'invalid image repository'
[[ $platform =~ ^linux/(amd64|arm64)$ ]] || fail 'unsupported platform'
[[ $project =~ ^[a-z0-9][a-z0-9_-]*$ && $service =~ ^[a-zA-Z0-9][a-zA-Z0-9_-]*$ ]] || fail 'invalid Compose project/service'
[[ $image_var =~ ^[A-Z][A-Z0-9_]*_IMAGE$ ]] || fail 'invalid image variable'
[[ $compose_file == /* && $env_file == /* ]] || fail 'Compose and env paths must be absolute'
[[ $health_url =~ ^http://127\.0\.0\.1:[0-9]{1,5}/[A-Za-z0-9_/-]*$ ]] || fail 'health URL must be a loopback HTTP endpoint'

mkdir -p "$state_dir/releases"
exec 9>"$state_dir/lock"
flock -w 15 9 || fail 'another deployment is running'
state=$state_dir/state.json
if [[ ! -e $state ]]; then
  printf '%s\n' '{"current":null,"previous":null,"pinned":false,"failed":null,"pending":null,"degraded":false,"lastError":null}' > "$state.tmp"
  mv "$state.tmp" "$state"
fi
state_update() {
  local tmp
  tmp=$(mktemp "$state_dir/.state.XXXXXX") || return 1
  if ! jq "$@" "$state" > "$tmp"; then rm -f "$tmp"; return 1; fi
  mv "$tmp" "$state"
}
value() { jq -r "$1 // empty" "$state"; }
manifest_path() { printf '%s/releases/%s.json\n' "$state_dir" "$1"; }
for field in current previous failed; do
  tag=$(value ".$field")
  [[ -z $tag ]] || valid_tag "$tag" || fail 'invalid deployment state'
done
case "$action" in
  status) cat "$state"; exit 0 ;;
  pause) state_update '.pinned=true'; exit 0 ;;
  versions) find "$state_dir/releases" -maxdepth 1 -type f -name 'v*.json' -printf '%f\n' | sed 's/\.json$//' | sort -V; exit 0 ;;
esac

for tool in curl docker sha256sum stat sort cmp; do command -v "$tool" >/dev/null || fail "$tool is required"; done
[[ -f $compose_file && -f $env_file ]] || fail 'Compose or env file is missing'
docker info >/dev/null || fail 'Docker engine is unavailable'
arch=${platform#linux/}
asset=image-linux-$arch.tar.gz
manifest_asset=release-linux-$arch.json
stage=$(mktemp -d "$state_dir/.stage.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
api=https://api.github.com/repos/$repository/releases

# Only HTTPS and the configured public GitHub repository are used for release discovery.
get() { curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' --connect-timeout 10 --retry 2 --max-time "$1" --max-filesize "$2" --output "$3" "$4"; }
release_tag() {
  get 30 2097152 "$stage/release-response.json" "$api/latest" || return 1
  jq -er 'select(.draft == false and .prerelease == false) | .tag_name | strings' "$stage/release-response.json"
}
validate_manifest() {
  local file=$1 tag=$2
  jq -e --arg repo "$repository" --arg tag "$tag" --arg platform "$platform" --arg image_repo "$image_repository" --arg asset "$asset" '
    .schemaVersion == 1 and .repository == $repo and .tag == $tag and .platform == $platform and .archive == $asset and
    (.commit | type == "string" and test("^[a-f0-9]{40}$")) and
    (.imageId | type == "string" and test("^sha256:[a-f0-9]{64}$")) and
    (.archiveSha256 | type == "string" and test("^[a-f0-9]{64}$")) and
    (.archiveBytes | type == "number" and floor == . and . > 0 and . <= 1073741824) and
    .image == ($image_repo + ":" + $tag + "-" + .commit[0:12])
  ' "$file" >/dev/null
}
verify_image() {
  local file=$1 image expected_id commit tag
  image=$(jq -er '.image' "$file") || return 1
  expected_id=$(jq -er '.imageId' "$file") || return 1
  commit=$(jq -er '.commit' "$file") || return 1
  tag=$(jq -er '.tag' "$file") || return 1
  docker image inspect "$image" | jq -e --arg id "$expected_id" --arg platform "$platform" --arg commit "$commit" --arg tag "$tag" --arg source "https://github.com/$repository" '
    length == 1 and .[0] as $i | $i.Id == $id and ($i.Os + "/" + $i.Architecture) == $platform and
    $i.Config.Labels["org.opencontainers.image.revision"] == $commit and
    $i.Config.Labels["org.opencontainers.image.version"] == $tag and
    $i.Config.Labels["org.opencontainers.image.source"] == $source
  ' >/dev/null
}
ensure_release() {
  local tag=$1 cached manifest image hash size url
  valid_tag "$tag" || return 1
  cached=$(manifest_path "$tag")
  if [[ -f $cached ]]; then
    validate_manifest "$cached" "$tag" || return 1
    image=$(jq -er '.image' "$cached") || return 1
    if docker image inspect "$image" >/dev/null 2>&1; then
      verify_image "$cached" || { log 'cached image identity mismatch'; return 1; }
      return 0
    fi
  fi
  # Reconfirm that the selected tag is a published stable release, not a draft.
  get 30 2097152 "$stage/selected.json" "$api/tags/$tag" || return 1
  jq -e --arg tag "$tag" --arg manifest "$manifest_asset" --arg image "$asset" '
    .tag_name == $tag and .draft == false and .prerelease == false and
    ([.assets[] | select(.name == $manifest and .state == "uploaded")] | length == 1) and
    ([.assets[] | select(.name == $image and .state == "uploaded")] | length == 1)
  ' "$stage/selected.json" >/dev/null || return 1
  url=https://github.com/$repository/releases/download/$tag
  manifest=$stage/manifest.json
  get 30 1048576 "$manifest" "$url/$manifest_asset" || return 1
  validate_manifest "$manifest" "$tag" || { log 'invalid release manifest'; return 1; }
  if [[ -f $cached ]]; then
    jq -S -c . "$cached" > "$stage/cached.canonical" || return 1
    jq -S -c . "$manifest" > "$stage/new.canonical" || return 1
    cmp -s "$stage/cached.canonical" "$stage/new.canonical" || { log 'published version changed; refusing replacement'; return 1; }
  fi
  image=$(jq -er '.image' "$manifest") || return 1
  if docker image inspect "$image" >/dev/null 2>&1; then
    verify_image "$manifest" || { log 'immutable local tag conflicts with manifest'; return 1; }
  else
    size=$(jq -er '.archiveBytes' "$manifest") || return 1
    hash=$(jq -er '.archiveSha256' "$manifest") || return 1
    # The GitHub asset metadata must agree with the signed-in publisher's manifest.
    jq -e --arg name "$asset" --arg hash "sha256:$hash" --argjson size "$size" '
      [.assets[] | select(.name == $name and .size == $size and (.digest == null or .digest == $hash))] | length == 1
    ' "$stage/selected.json" >/dev/null || return 1
    get 900 "$size" "$stage/image.tar.gz" "$url/$asset" || return 1
    [[ $(stat -c %s "$stage/image.tar.gz") == "$size" ]] || { log 'archive size mismatch'; return 1; }
    printf '%s  %s\n' "$hash" "$stage/image.tar.gz" | sha256sum --check --status || { log 'archive checksum mismatch'; return 1; }
    docker load --input "$stage/image.tar.gz" >&2 || return 1
    verify_image "$manifest" || { log 'loaded image identity mismatch'; return 1; }
    rm -f "$stage/image.tar.gz"
  fi
  cp "$manifest" "$stage/verified.json" && mv "$stage/verified.json" "$cached"
}
compose() {
  local image=$1; shift
  env "$image_var=$image" docker compose --project-name "$project" --env-file "$env_file" --file "$compose_file" "$@"
}
activate() {
  local tag=$1 file image id container
  ensure_release "$tag" || return 1
  file=$(manifest_path "$tag")
  image=$(jq -er '.image' "$file") || return 1
  id=$(jq -er '.imageId' "$file") || return 1
  compose "$image" config --format json | jq -e --arg svc "$service" --arg image "$image" '.services[$svc].image == $image' >/dev/null || { log 'Compose does not resolve the expected image variable'; return 1; }
  compose "$image" up -d --no-build --pull never --wait --wait-timeout "$wait_seconds" "$service" >&2 || return 1
  container=$(compose "$image" ps -q "$service") || return 1
  [[ $container =~ ^[a-f0-9]{12,64}$ ]] || return 1
  docker inspect "$container" | jq -e --arg id "$id" 'length == 1 and .[0].Image == $id and .[0].State.Running == true and .[0].State.Health.Status == "healthy"' >/dev/null || return 1
  curl --noproxy '*' --fail --silent --show-error --max-time 10 --output /dev/null "$health_url"
}
# Recovery runs before any change after an interrupted rollout. No automatic DB restore.
recover_pending() {
  local target current image recovered=false
  target=$(value '.pending.target')
  [[ -n $target ]] || return 0
  valid_tag "$target" || fail 'invalid pending tag'
  current=$(value '.current')
  log "restoring last healthy release after failed/interrupted $target"
  if [[ -n $current ]]; then
    if activate "$current"; then recovered=true; fi
  else
    image=$(jq -er '.image' "$(manifest_path "$target")") || return 1
    if compose "$image" stop "$service" >&2; then recovered=true; fi
  fi
  if [[ $recovered == true ]]; then
    state_update --arg tag "$target" '.pending=null | .failed=$tag | .degraded=false | .lastError="rollout failed or interrupted; previous state restored"' || return 1
    log "release $target rejected; same tag will not be automatically retried"
  else
    state_update --arg tag "$target" '.pending=null | .failed=$tag | .pinned=true | .degraded=true | .lastError="rollback failed; operator intervention required"' || return 1
    log 'rollback failed; automatic updates pinned'
    return 1
  fi
}
recover_pending || fail 'recovery requires operator attention'
case "$action" in
  resume)
    [[ $(value '.degraded') != true ]] || fail 'deploy a healthy version before resuming'
    state_update '.pinned=false'; exit 0 ;;
esac
current=$(value '.current')
case "$action" in
  sync)
    if [[ $(value '.pinned') == true || $(value '.degraded') == true ]]; then log 'automatic upgrades paused'; exit 0; fi
    target=$(release_tag) || fail 'latest stable release is unavailable'
    valid_tag "$target" || fail 'latest release tag is not stable vX.Y.Z'
    if [[ $target == "$current" || $target == "$(value '.failed')" ]]; then exit 0; fi
    if [[ -n $current && $(printf '%s\n%s\n' "$current" "$target" | sort -V | tail -n 1) != "$target" ]]; then
      log 'automatic downgrade ignored'; exit 0
    fi
    pin=false ;;
  deploy) target=$requested; pin=true ;;
  rollback) target=${requested:-$(value '.previous')}; [[ -n $target ]] || fail 'no previous release'; pin=true ;;
esac
valid_tag "$target" || fail 'invalid target tag'
# Do not interrupt the running service for an unverified download.
if ! ensure_release "$target"; then
  state_update --argjson pin "$pin" '.pinned=(.pinned or $pin) | .lastError="release verification failed before activation"'
  fail "release $target could not be verified"
fi
# Never take over an already running service without a managed baseline.
if [[ -z $current && $(value '.degraded') != true ]]; then
  image=$(jq -er '.image' "$(manifest_path "$target")")
  existing=$(compose "$image" ps -q "$service") || fail 'cannot inspect existing service'
  [[ -z $existing ]] || fail 'running unmanaged service; stop it without removing its data before first managed deployment'
fi
state_update --arg tag "$target" --argjson pin "$pin" '.pending={target:$tag} | .pinned=(.pinned or $pin)'
if activate "$target"; then
  state_update --arg tag "$target" --argjson pin "$pin" '
    if .current != $tag then .previous=.current else . end |
    .current=$tag | .pending=null | .pinned=$pin | .degraded=false | .lastError=null |
    if .failed == $tag then .failed=null else . end
  '
  log "healthy release: $target (pinned=$pin)"
else
  recover_pending || fail 'rollout and rollback failed'
  fail "rollout of $target failed"
fi
