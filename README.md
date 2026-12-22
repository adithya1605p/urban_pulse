# UrbanPulse

Hyderabad regional monitoring across the station registry in [backend/internal/query/seed_registry.json](backend/internal/query/seed_registry.json). The public UI shows station locations, common completed windows, comparisons and history. See the [integration audit and teammate plan](backend/docs/hyderabad-integration-audit.md) before staging.

## Local startup on Windows

Use Node 24, Go 1.27 and Bun 1.3.14. Run these commands from the repository root. The copy runs only on a new checkout.

```powershell
if (!(Test-Path .env)) { Copy-Item .env.example .env }
Push-Location frontend
bun install --frozen-lockfile --ignore-scripts
Pop-Location
node scripts/local.mjs check
node scripts/local.mjs api
```

Open a second PowerShell terminal at the repository root.

```powershell
node scripts/local.mjs web
```

Open [the public dashboard](http://127.0.0.1:3000). Stop each terminal with Ctrl+C. The default API listens at `127.0.0.1:8080`. Its local in-memory mode starts with pending station references. `/healthz` should return 200. `/readyz` returns 503 until durable dependencies are configured. A blank sensor value indicates unavailable data.

The launcher reads the root `.env` and ignores stale catalog paths from PowerShell. Direct Go commands still use shell variables. Restart the launcher after changing the file. Keep real values private. The key goes only to the collector process. Leave `VITE_ENABLE_PROTOTYPE=false` for the API-backed view.

With the approved local catalog in `.env`, `node scripts/local.mjs api` watches `ingestion/out/raw/live/`. Every complete LIVE archive is validated, processed into the API's temporary memory store and aggregated into completed IST hours. DEMO archives are intentionally ignored. Restarting the API starts with an empty store and replays existing LIVE archives.

## Ingestion and verification

| Command from the root | Result |
|---|---|
| `node scripts/local.mjs offline` | Tests collector output and backend validation using one fictional record in a disposable store. No key required. |
| `node scripts/local.mjs discover` | Uses `OPENAQ_API_KEY` in the root `.env` to request metadata for every registry location and prepare one disabled catalog draft. |
| `node scripts/local.mjs review` | Rebuilds a combined draft from the newest saved metadata for each registry location, without calling the provider. Check capture dates in the evidence file. |
| `node scripts/local.mjs probe` | Checks recent measurements for all enabled reference sensors and writes a source preview without creating LIVE history. |
| `node scripts/local.mjs collect` | After review and activation, validates the catalog, runs one sweep and verifies its exact LIVE output. Inspect the record, incomplete and rejection counts. |
| `node scripts/local.mjs account <name> ADMIN` | With `LOCAL_AUTH_ACCOUNTS_PATH=.local/accounts.json`, creates a local sign-in account. The password prompt hides input, and only an Argon2id hash is stored. Restart the API to load new accounts. |

A catalog tells the collector which instruments to read at each station and tells the API which sensor represents each metric. It also records the start time for the project. Leave `LIVE_CATALOG_PATH` empty while the draft is under review. Never point it at a fixture, seed list or unreviewed draft. Once approved, use the existing file's absolute path or a path relative to the root. A file under `.local/` stays out of Git.

Discovery saves local files in `ingestion/out/metadata/openaq/` and `ingestion/out/review/`. Collection writes separate LIVE and DEMO archives. Verification discards its memory store on exit. See [ingestion](ingestion/README.md) and [application release](backend/docs/application-release.md) for component details.

## Deploying to AWS

The target layout has two EC2 instances. The public instance runs the Nginx edge and the static web server; the private API instance is reachable only from it. Fill the `DEPLOY_*` block in `.env`, then run:

```sh
node scripts/release.mjs --check   # validate settings
node scripts/release.mjs           # build bundles into release/<version>/
node scripts/deploy.mjs all        # upload and install via SSH (ProxyJump to the API)
```

[deploy/README.md](deploy/README.md) covers the AWS resources to create first, TLS, seeding the first administrator, verification and rollback.
