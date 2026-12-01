#!/usr/bin/env bash
set -euo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
fixture=$(mktemp -d)
trap 'rm -rf -- "$fixture"' EXIT
export FIXTURE="$fixture" GODIVE_CONFIG_DIR="$fixture/config" GODIVE_STATE_DIR="$fixture/state"
mkdir -p "$GODIVE_CONFIG_DIR" "$fixture/bin" "$fixture/github" "$fixture/images"
touch "$fixture/compose.yaml" "$fixture/.env"
export PATH="$fixture/bin:$PATH"
jq -n --arg compose "$fixture/compose.yaml" --arg env "$fixture/.env" '{repository:"example/Project",imageRepository:"exampleapp",platform:"linux/amd64",composeFile:$compose,envFile:$env,project:"example",service:"app",imageVariable:"APP_IMAGE",healthUrl:"http://127.0.0.1:8081/healthz"}' > "$GODIVE_CONFIG_DIR/example.json"
cat > "$fixture/bin/curl" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
out= url=
while (($#)); do
  case "$1" in
    --output) out=$2; shift 2 ;;
    --proto|--proto-redir|--connect-timeout|--retry|--max-time|--max-filesize|--noproxy) shift 2 ;;
    --*) shift ;;
    *) url=$1; shift ;;
  esac
done
case "$url" in
  https://api.github.com/repos/example/Project/releases/latest) cp "$FIXTURE/github/latest.json" "$out" ;;
  https://api.github.com/repos/example/Project/releases/tags/*) cp "$FIXTURE/github/${url##*/}/metadata.json" "$out" ;;
  https://github.com/example/Project/releases/download/*)
    rel=${url#https://github.com/example/Project/releases/download/}; cp "$FIXTURE/github/$rel" "$out" ;;
  http://127.0.0.1:8081/healthz) test -s "$FIXTURE/active" ;;
  *) echo "unexpected curl URL $url" >&2; exit 1 ;;
esac
MOCK
cat > "$fixture/bin/docker" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
case "$1" in
  info) exit 0 ;;
  image) [[ $2 == inspect ]]; cat "$FIXTURE/images/${3//:/_}.json" ;;
  load)
    [[ $2 == --input ]]; manifest=$(cat "$3")
    image=$(jq -r '.image' <<< "$manifest")
    jq '[{Id:.imageId,Os:"linux",Architecture:"amd64",Config:{Labels:{"org.opencontainers.image.revision":.commit,"org.opencontainers.image.version":.tag,"org.opencontainers.image.source":("https://github.com/" + .repository)}}}]' <<< "$manifest" > "$FIXTURE/images/${image//:/_}.json"
    ;;
  compose)
    shift
    while [[ $1 == --* ]]; do shift 2; done
    cmd=$1; shift
    case "$cmd" in
      config) jq -n --arg image "$APP_IMAGE" '{services:{app:{image:$image}}}' ;;
      up)
        printf '%s' "$APP_IMAGE" > "$FIXTURE/active"
        printf '%s\n' "$APP_IMAGE" >> "$FIXTURE/activations"
        if [[ -f $FIXTURE/fail ]] && grep -Fqx "$APP_IMAGE" "$FIXTURE/fail"; then exit 1; fi
        ;;
      ps) if [[ -s $FIXTURE/active ]]; then printf '%s\n' 0123456789ab; fi ;;
      stop) rm -f "$FIXTURE/active" ;;
      *) exit 2 ;;
    esac ;;
  inspect)
    image=$(cat "$FIXTURE/active")
    jq '[{Image:.[0].Id,State:{Running:true,Health:{Status:"healthy"}}}]' "$FIXTURE/images/${image//:/_}.json" ;;
  *) exit 2 ;;
esac
MOCK
chmod +x "$fixture/bin/"*
release() {
  local tag=$1 digit=$2 dir commit id image hash size
  dir=$fixture/github/$tag; mkdir -p "$dir"
  commit=$(printf '%040d' "$digit"); id=sha256:$(printf '%064d' "$digit")
  image=exampleapp:$tag-${commit:0:12}
  # The fake archive contains only an identity record; mock Docker translates it into inspect JSON.
  jq -n --arg image "$image" --arg commit "$commit" --arg id "$id" --arg tag "$tag" '{repository:"example/Project",tag:$tag,commit:$commit,image:$image,imageId:$id}' > "$dir/image-linux-amd64.tar.gz"
  hash=$(sha256sum "$dir/image-linux-amd64.tar.gz" | cut -d' ' -f1)
  size=$(stat -c %s "$dir/image-linux-amd64.tar.gz")
  jq --arg hash "$hash" --argjson size "$size" '.+{schemaVersion:1,platform:"linux/amd64",archive:"image-linux-amd64.tar.gz",archiveSha256:$hash,archiveBytes:$size}' "$dir/image-linux-amd64.tar.gz" > "$dir/release-linux-amd64.json"
  jq -n --arg tag "$tag" --arg hash "sha256:$hash" --argjson size "$size" '{tag_name:$tag,draft:false,prerelease:false,assets:[{name:"release-linux-amd64.json",state:"uploaded"},{name:"image-linux-amd64.tar.gz",state:"uploaded",size:$size,digest:$hash}]}' > "$dir/metadata.json"
  cp "$dir/metadata.json" "$fixture/github/latest.json"
}
run() { bash "$root/deploy/deployer.sh" "$1" example "${@:2}"; }
check() { run status | jq -e "$1" >/dev/null; }
active() { [[ $(cat "$fixture/active") == exampleapp:"$1"-* ]]; }
release v1.0.0 1
run sync; check '.current=="v1.0.0" and .previous==null and .pinned==false'; active v1.0.0
release v1.1.0 2
run sync; check '.current=="v1.1.0" and .previous=="v1.0.0"'; active v1.1.0
run rollback; check '.current=="v1.0.0" and .previous=="v1.1.0" and .pinned==true'; active v1.0.0
run sync; active v1.0.0
run resume; run sync; active v1.1.0
# Failed activation restores the prior version and rejects repeat automatic attempts.
release v1.2.0 3
jq -r '.image' "$fixture/github/v1.2.0/release-linux-amd64.json" > "$fixture/fail"
if run sync; then echo 'failed rollout reported success' >&2; exit 1; fi
check '.current=="v1.1.0" and .failed=="v1.2.0" and .pending==null and .degraded==false'; active v1.1.0
n=$(wc -l < "$fixture/activations"); run sync; [[ $(wc -l < "$fixture/activations") == "$n" ]]
# Verification failures never interrupt production and are retried on later sync.
release v1.3.0 4
cp "$fixture/github/v1.3.0/image-linux-amd64.tar.gz" "$fixture/archive.good"
printf x >> "$fixture/github/v1.3.0/image-linux-amd64.tar.gz"
if run sync; then echo 'corrupt release reported success' >&2; exit 1; fi
check '.current=="v1.1.0" and .pending==null'; active v1.1.0
cp "$fixture/archive.good" "$fixture/github/v1.3.0/image-linux-amd64.tar.gz"
run sync; active v1.3.0
# Simulate a process interrupted after changing the service but before committing state.
state=$GODIVE_STATE_DIR/example/state.json
jq '.pending={target:"v1.2.0"}' "$state" > "$state.next"; mv "$state.next" "$state"
jq -r '.image' "$fixture/github/v1.2.0/release-linux-amd64.json" > "$fixture/active"
run sync; check '.current=="v1.3.0" and .pending==null and .failed=="v1.2.0"'; active v1.3.0
# A rollback failure must stop automatic changes until operator intervention.
release v1.4.0 5
{ jq -r '.image' "$fixture/github/v1.4.0/release-linux-amd64.json"; jq -r '.image' "$fixture/github/v1.3.0/release-linux-amd64.json"; } > "$fixture/fail"
if run sync; then exit 1; fi
check '.degraded==true and .pinned==true and .current=="v1.3.0"'
if run resume; then exit 1; fi
rm "$fixture/fail"
run deploy v1.1.0; check '.degraded==false and .pinned==true and .current=="v1.1.0"'; active v1.1.0
printf '%s\n' 'deployer transition tests passed'
