# SnackBox — Promo and Sales Sync Demo

A single-process Go demonstration of offline-capable timed promotions and idempotent sales synchronisation across 10–50 synthetic vending machines. The dashboard shows desired/applied configuration versions, effective prices, offline events, replay acknowledgements and local/cloud stock reconciliation. The default scenario deliberately loses an acknowledgement after cloud commit; the same event is retried without another stock or revenue effect.

Repository: <https://github.com/abdihaikal/snackbox>. API version: 0.3.0. Public demo URL: not yet verified; add the actual HTTPS URL after deployment.

## Quick start

From the repository root on a Docker-capable host:

```sh
docker compose up -d --build
```

Open <http://localhost:8080> (or the host port selected by `PORT` in Compose). The service uses a named volume. `docker compose down` preserves data; `docker compose down -v` destroys the demo volume — only use it deliberately after preserving evidence. The default scenario finishes after 90 logical ticks; a finished dashboard is retained. There is no public reset API.

For native Go development (Linux or WSL2 recommended; macOS filesystem behaviour should be tested):

```sh
cp .env.example .env  # only if you do not already have a local .env
# Ensure go.sum is present and checked in.
go mod tidy
go mod verify
make run
```

Go 1.27.3 is the requested minimum/CI/Docker target. Review current patch security before publication. Native run requires `PORT`, `DATA_DIR`, `TICK_INTERVAL`, and `SCENARIO_FILE`; process environment wins over optional local `.env`. The Docker image supplies defaults and uses a non-root scratch runtime. For an alternate native run use a different port/data directory (or stop the previous native process):

```sh
PORT=8081 DATA_DIR=./data-alternate TICK_INTERVAL=2s SCENARIO_FILE=./configs/scenario-alternate.json make run
```

## What to demonstrate

- At tick 2 a promotion snapshot is published; machine SB-0001 is offline until tick 8 and later catches up. A cached promotion expires locally at its exclusive end even if the machine is offline.
- Machine SB-0002 intentionally loses a receipt. Cloud commits only once per event ID and canonical payload; replay returns duplicate. Local pending entries are cleared after a valid receipt.
- In the drain phase all machines return online. Final acceptance requires all machines to converge, no pending/quarantined sales, consistent inventory and ledger, and evidence of offline/promotion/lost/duplicate events.
- The alternate JPY/TEA scenario changes base price and includes an equal-price promotion, proving that the promotion identity is not inferred from its nominal price.

Expected fixture results (not a claim of this release's executed gates): default 20 machines, 1,152 recorded/applied sales, 182 offline, 427 promo; alternate 10 machines, 273 recorded/applied, 45 offline, 86 promo. Both should finish with one lost and one duplicate ACK, zero pending/quarantine, and true stock/ledger/convergence invariants. Fresh run timestamps differ.

## Endpoints

| Route | Purpose |
|---|---|
| `GET /` | Read-only fleet dashboard |
| `GET /api/status` | Sampled fleet JSON |
| `GET /healthz` | Liveness |
| `GET /readyz` | Storage/simulation readiness |

Device config/sales routes are on a separate loopback listener with random per-device bearer tokens; not exposed to the public listener. [OpenAPI](api/openapi.yaml) describes both interfaces; private server port is dynamically allocated. API currency schema describes syntax; runtime also checks registry recognition and rejects XXX.

## Verification

Requires Go, Make, Bash, curl, Python 3, C compiler for race detection, and Docker for container qualification. From the repository root:

```sh
make check
go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
"$(go env GOPATH)/bin/govulncheck" ./...
bash scripts/check-public.sh http://localhost:8080
```

`make check` verifies modules, formatting, vet, tests/coverage, race, bounded fuzzing, build and isolated default/alternate process smoke, including restart and dotenv precedence. The public script waits for convergence and checks route isolation. No test uses production credentials or the developer's actual data directory. The smoke test uses an isolated temporary working directory and port (override `SMOKE_PORT` if needed).

## What is faked and what comes next

Synthetic one-SKU/one-currency-per-run vending, virtual time, seeded network interruptions and a process-local cloud. Atomic JSON files model durable cloud transactions and edge journal; a mutex and file lock constrain one writer. No real payment, hardware, mTLS, operator CRUD, PostgreSQL/SQLite, multiple replicas, production HA or OTA. Snapshot rewrites are bounded-demo trade-offs. Historical pricing is checked using recorded config and time, but publication-time causality is not independently enforced. Currency registry validation is not a commercial allowlist or minor-unit exponent check.

Next: production database uniqueness/transactional ingest, SQLite journal, sequence epochs, device identity/PKI, clock confidence, telemetry and recovery qualification, hardware-safe OTA. No production SLO or certification claim.
