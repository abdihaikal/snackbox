#!/usr/bin/env bash
set -euo pipefail
# Usage: bash scripts/check-public.sh https://actual-host.example
base=${1:?Pass the actual base URL (no credentials)}
base=${base%/}
case "$base" in https://*|http://127.0.0.1:*|http://localhost:*) ;; *) echo 'Use HTTPS or a local test URL' >&2; exit 2;; esac
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
# Bound the wait, including free-host cold start. Individual requests have deadlines.
timeout_seconds=${CHECK_TIMEOUT_SECONDS:-600}
[[ "$timeout_seconds" =~ ^[1-9][0-9]{0,4}$ ]] || { echo "Invalid CHECK_TIMEOUT_SECONDS" >&2; exit 2; }
deadline=$((SECONDS+timeout_seconds))
while (( SECONDS < deadline )); do
  if curl --connect-timeout 5 --max-time 12 -fsS "$base/api/status" > "$root/status.json" 2>/dev/null; then
    state=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["state"])' "$root/status.json" 2>/dev/null || true)
    [[ "$state" != halted ]] || { echo 'Scenario halted' >&2; exit 1; }
    [[ "$state" != finished ]] || break
  fi
  sleep 2
done
[[ "${state:-}" == finished ]] || { echo "Scenario did not finish before deadline" >&2; exit 1; }
curl --max-time 12 -fsS "$base/healthz" >/dev/null
curl --max-time 12 -fsS "$base/readyz" >/dev/null
curl --max-time 12 -fsS "$base/" > "$root/page.html"
grep -q SnackBox "$root/page.html"
machine=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["machines"][0]["id"])' "$root/status.json")
code=$(curl --max-time 12 -sS -o /dev/null -w '%{http_code}' -X POST "$base/v1/machines/$machine/sales")
[[ "$code" == 404 ]]
code=$(curl --max-time 12 -sS -o /dev/null -w '%{http_code}' "$base/v1/machines/$machine/config")
[[ "$code" == 404 ]]
python3 - "$root/status.json" <<'PY'
import json,sys
s=json.load(open(sys.argv[1]))
assert s['state']=='finished' and s['tick']==s['max_ticks'],s
assert 10<=s['fleet_size']<=50 and len(s['machines'])==s['fleet_size'] and s['online']==s['fleet_size'],s
assert s['recorded']==s['applied']>0 and s['pending']==s['quarantined']==0,s
assert s['stock_invariant'] and s['ledger_invariant'] and s['converged'],s
assert s['offline_sales']>0 and s['promo_sales']>0 and s['lost_acks']>=1 and s['duplicate_acks']>=1,s
assert all(m['online'] and m['applied_version']==s['desired_config']['version'] and m['recorded']==m['applied'] and m['pending']==m['quarantined']==0 and m['local_stock']==m['cloud_stock'] for m in s['machines']),s
print(json.dumps({k:v for k,v in s.items() if k!='machines'},indent=2))
print('Public endpoint, private route isolation and final convergence: PASS')
PY
