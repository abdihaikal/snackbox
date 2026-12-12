#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
repo=$PWD
root=$(mktemp -d)
pid=''
cleanup() {
  rc=$?
  if [[ -n "$pid" ]]; then kill -TERM "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
  if (( rc != 0 )); then find "$root" -name '*.log' -exec cat {} \;; fi
  rm -rf "$root"
}
trap cleanup EXIT
port=${SMOKE_PORT:-18080}
base="http://127.0.0.1:$port"
# Prevent accidentally testing a pre-existing process.
if curl --max-time 2 -sS -o /dev/null "$base/healthz" 2>/dev/null; then echo "Smoke port already in use" >&2; exit 1; fi
CGO_ENABLED=0 go build -mod=readonly -trimpath -o "$root/snackbox" ./cmd/snackbox
start() {
  local work=$1; shift
  (cd "$work"; exec env "$@" "$root/snackbox") > "$work/server.log" 2>&1 &
  pid=$!
}
stop() { kill -TERM "$pid"; wait "$pid"; pid=''; }
for name in scenario scenario-alternate; do
  work="$root/$name"; mkdir -p "$work"
  sc="$repo/configs/$name.json"
  # Default run uses process env only, alternate uses real .env plus PORT override.
  if [[ $name == scenario ]]; then
    start "$work" "PORT=$port" "DATA_DIR=$work/data" "SCENARIO_FILE=$sc" TICK_INTERVAL=100ms
  else
    printf 'PORT=1\nDATA_DIR=%s\nSCENARIO_FILE=%s\nTICK_INTERVAL=100ms\n' "$work/data" "$sc" > "$work/.env"
    start "$work" -u DATA_DIR -u SCENARIO_FILE -u TICK_INTERVAL "PORT=$port"
  fi
  CHECK_TIMEOUT_SECONDS=${SMOKE_TIMEOUT_SECONDS:-120} bash scripts/check-public.sh "$base"
  kill -0 "$pid"
  curl -fsS --max-time 10 "$base/api/status" > "$work/before.json"
  stop
  start "$work" "PORT=$port" "DATA_DIR=$work/data" "SCENARIO_FILE=$sc" TICK_INTERVAL=100ms
  CHECK_TIMEOUT_SECONDS=30 bash scripts/check-public.sh "$base"
  curl -fsS --max-time 10 "$base/api/status" > "$work/after.json"
  python3 - "$work/before.json" "$work/after.json" "$name" <<'PY'
import json,sys
with open(sys.argv[1]) as f: a=json.load(f)
with open(sys.argv[2]) as f: b=json.load(f)
assert a == b, 'restart changed final state'
print(sys.argv[3]+': restart retained complete final state')
PY
  stop
done
