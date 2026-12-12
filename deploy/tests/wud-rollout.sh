#!/usr/bin/env bash
# Run only on a disposable Linux Docker host with the smoke-tested TubePreview image.
set -euo pipefail
base=${1:?pass the locally built image or --pull-only}
registry_image=registry:2
python_image=python:3.13-alpine
root=$(cd "$(dirname "$0")/../.." && pwd)
fixture=$(mktemp -d)
app=(docker compose -p tubepreview-drill -f "$fixture/app/compose.yaml")
agent=(docker compose -p wud-drill -f "$fixture/wud/compose.yaml" -f "$fixture/wud/test.yaml")
repo=127.0.0.1:15100/drill/tubepreview
url=http://127.0.0.1:18081
mkdir -p "$fixture"/{app,wud}
sed "s|ghcr.io/0xdive/tubepreview|$repo|" "$root/deploy/compose.yaml" > "$fixture/app/compose.yaml"
cp "$root/deploy/wud/compose.yaml" "$fixture/wud/compose.yaml"
export TUBEPREVIEW_PORT=18081 NTFY_URL=http://127.0.0.1:18182 NTFY_TOPIC=drill
WUD_AUTH_ADMIN_PASSWORD=$(openssl rand -hex 32)
export WUD_AUTH_ADMIN_PASSWORD
touch "$fixture/wud/.env"
cat > "$fixture/wud/test.yaml" <<EOF
services:
  wud:
    network_mode: host
    volumes:
      - $fixture/app:/opt/tubepreview
    environment:
      WUD_REGISTRY_CUSTOM_DRILL_URL: http://127.0.0.1:15100
      WUD_REGISTRY_CUSTOM_DRILL_TAGCACHETTL: "0"
      WUD_TRIGGER_DOCKERCOMPOSE_LOCAL_FILE: /opt/tubepreview/compose.yaml
      # Use seconds in the isolated fixture. Production still polls every two minutes.
      WUD_WATCHER_LOCAL_CRON: "*/2 * * * * *"
      WUD_WATCHER_LOCAL_JITTER: "0"
      WUD_TRIGGER_DOCKERCOMPOSE_LOCAL_ROLLBACKINTERVAL: "1000"
EOF
if [[ $base == --pull-only ]]; then
  trap 'rm -rf -- "$fixture"' EXIT
  docker pull "$registry_image" & registry_pull=$!
  docker pull "$python_image" & python_pull=$!
  "${agent[@]}" pull wud
  wait "$registry_pull"
  wait "$python_pull"
  exit
fi
python3 -u - > "$fixture/events" <<'PY' &
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
class Receiver(BaseHTTPRequestHandler):
    def do_POST(self):
        message = json.loads(self.rfile.read(int(self.headers['Content-Length'])))
        print(message['title'], message['message'], flush=True)
        self.send_response(200)
        self.end_headers()
HTTPServer(('127.0.0.1', 18182), Receiver).serve_forever()
PY
receiver=$!
registry=$(docker run -d -p 127.0.0.1:15100:5000 "$registry_image")
cleanup() {
  result=$?
  if ((result)); then "${agent[@]}" logs --tail 150; cat "$fixture/events"; fi
  "${agent[@]}" down -v || true
  "${app[@]}" down -v || true
  docker rm -fv "$registry" >/dev/null || true
  kill "$receiver" || true
  rm -rf -- "$fixture"
}
trap cleanup EXIT
publish() {
  local tag=$1 health='wget -qO- http://127.0.0.1:8080/healthz >/dev/null'
  if [[ $tag == v0.1.2 ]]; then health='exit 1'; fi
  printf 'FROM %s\nLABEL drill.version=%s\nHEALTHCHECK --interval=1s --timeout=2s --retries=2 CMD %s\n' "$base" "$tag" "$health" |
    docker build -q -t "$repo:$tag" -
  docker push "$repo:$tag" >/dev/null
}
wait_for() {
  local end=$((SECONDS + 160))
  until "$@"; do
    if ((SECONDS >= end)); then echo "Timed out: $*" >&2; return 1; fi
    sleep 0.5
  done
}
healthy() {
  local tag=$1 cid
  cid=$("${app[@]}" ps -q app)
  [[ -n $cid ]] && [[ $(docker inspect -f '{{.Config.Image}} {{.State.Health.Status}}' "$cid") == "$repo:$tag healthy" ]] &&
    grep -Fq "image: $repo:$tag" "$fixture/app/compose.yaml" &&
    curl -fsS "$url/api/v1/scans/drill" | jq -e '.id=="drill"' >/dev/null
}
polls() {
  "${agent[@]}" logs --no-color wud | awk '/Cron finished .*1 containers watched, 0 errors/ {n++} END {print n+0}'
}
enough_polls() { [[ $(polls) -ge $1 ]]; }

publish v0.1.0
"${app[@]}" up -d --wait
docker run --rm --user 10001:10001 -v tubepreview-drill_data:/data "$python_image" python -c \
  'import sqlite3,json; db=sqlite3.connect("/data/tubepreview.db"); db.execute("INSERT INTO scans VALUES(?,?,?)",("drill","0",json.dumps({"id":"drill"}))); db.commit()'
healthy v0.1.0
"${agent[@]}" up -d
wait_for enough_polls 1
publish v0.1.1
wait_for healthy v0.1.1
wait_for grep -Fq 'deployed v0.1.0 -> v0.1.1' "$fixture/events"
publish v0.1.2
wait_for grep -Fq 'Candidate v0.1.1 -> v0.1.2' "$fixture/events"
wait_for grep -iq 'rolled back' "$fixture/events"
wait_for healthy v0.1.1
cid=$("${app[@]}" ps -q app)
restored=$(docker inspect -f '{{.State.StartedAt}}' "$cid")
wait_for enough_polls "$(( $(polls) + 2 ))"
"${agent[@]}" restart wud
wait_for enough_polls "$(( $(polls) + 1 ))"
healthy v0.1.1
test "$(docker inspect -f '{{.State.StartedAt}}' "$cid")" = "$restored"
test "$(grep -ic 'rolled back' "$fixture/events")" = 1
publish v0.1.3
wait_for healthy v0.1.3
wait_for grep -Fq 'deployed v0.1.1 -> v0.1.3' "$fixture/events"

# Pin the previous version while the higher version is still in the registry.
"${agent[@]}" stop wud
sed -i -e 's/:v0.1.3$/:v0.1.1/' -e 's/wud.watch: "true"/wud.watch: "false"/' "$fixture/app/compose.yaml"
"${app[@]}" up -d --wait
since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
"${agent[@]}" start wud
ignored() {
  "${agent[@]}" logs --since "$since" --no-color wud | grep 'Cron finished (0 containers watched' >/dev/null
}
wait_for ignored
healthy v0.1.1
echo 'WUD release, rollback, persistence and recovery drill passed'
