# Claude continuation handoff

## Handoff scope

This document describes the repository state at the end of the current Codex session. Continue from the existing worktree. Do not restart the project from the APEX documents and do not assume that prototype screens prove backend functionality.

The user's immediate goal is a deployable UrbanPulse solution for the entire Hyderabad region. The current branch is the data-ingestion integration branch. AWS infrastructure is being handled by a teammate. Do not provision AWS resources, push branches, merge into `main`, or send external messages unless the user explicitly authorizes that action in the active conversation.

## Repository and Git state

- Repository root is `C:\Users\sparg\Documents\urban_pulse`.
- Current branch is `feat/data-ingestion`.
- Working tree was clean at handoff.
- Git identity is `Rishith Kumar Guntuka <spargy4050v@gmail.com>`.
- Commits are signed off with `git commit -s -m` and must remain attributed to Rishith only.
- Do not add Codex or Claude co-authors.
- No changes from this branch have been pushed or merged into `main`.
- The current branch contains the earlier frontend merge and backend work. Preserve the branch structure.

Recent commits, newest first:

```text
92ad644 Document local archive replay and source probe workflow
a2e5035 Add a bounded Hyderabad source probe before live collection
6eef0fe Connect local LIVE archives to the public API runtime
c3efae8 Document Hyderabad discovery, local startup and remaining application and AWS work
8590d8d Load local settings per process and automate collector verification from the repository root
e260308 Offer all twelve regional observation metrics in the public interface
9e5c706 Discover the complete Hyderabad seed registry and rebuild its review draft offline
2f7009a Explain pending sensor verification in the public coverage summary
c7dea53 Recognize OpenAQ Celsius units and relative humidity while retaining native evidence
e83bace Generate disabled station and sensor drafts from OpenAQ discovery
d742a6a Remove TV display from the public application and development prototype
95d0239 feat(admin): verify collector archives with the backend processor
```

## Source documents and authority

The files in `C:\Users\sparg\Downloads\APEX` are design handoffs and proposed deployment instructions. They are not evidence that AWS resources, authentication, SNS, ward geometry, or live ingestion already exist.

Read these before changing a cross-component contract:

- `backend-query-slice-integration.md`
- `urbanpulse-backend-data-shared-responsibility.md`
- `urbanpulse-team-integration-standard.md`
- `Hyderabad_AWS_Administrator_Setup_and_Deployment_Spec.md`
- `Hyderabad_Go_Backend_Implementation_Spec.md`
- `Environmental_Platform_Frontend_Design_Spec.md`
- `Hyderabad_Data_Ingestion_and_Simulation_Spec.md`
- `Environmental_Ingestion_Batch_Schema.json`
- `Hyderabad_Station_Seed_Registry.json`
- `Environmental_Platform_Visual_Reference.html`

The pinned ingestion schema is authoritative at version `1.0.0`. These files have matching bytes:

- `backend/contracts/ingestion-batch.schema.json`
- `ingestion/contracts/upstream/ingestion-batch.schema.json`

Do not silently change the schema, API route names, LIVE/DEMO semantics, IDs, time conventions, or S3 prefixes. The shared data model uses UTC RFC3339 with `Z` on the wire and Asia/Kolkata for hour alignment and UI display.

## What has been implemented

### Public frontend

The production entry point is `frontend/src/main.tsx`. It loads `PublicObservatory`, which calls same-origin `/api/v1/public/*` routes.

Implemented public capabilities include:

- Overview
- Station coordinate plot
- Station selection
- Station history for completed windows
- Common-window comparison
- Methodology page
- Twelve selectable environmental metrics plus AQI placeholder
- Explicit unavailable, pending, stale, and insufficient-coverage states
- Responsive browser layout tested at mobile width
- Same-origin Vite proxy for local development

TV Display was removed at the user's request. Do not reintroduce the route, component, navigation item, acceptance test, or production bundle content.

The visual prototype and role-picker screens remain development-only under `frontend/src/App.tsx` and `frontend/src/components/SignInModal.tsx`. They are not authentication. The production observatory has real server-backed sign-in (`frontend/src/api/session.ts`, `useSession.ts`, `components/AccountControl.tsx`). After sign-in it says plainly that operator tools are not in this release yet.

### Backend public API

Current public routes are implemented in `backend/internal/transport/http/router.go`:

- `GET /healthz`
- `GET /readyz`
- `GET /api/v1/public/stations`
- `GET /api/v1/public/overview`
- `GET /api/v1/public/stations/{stationID}/readings`

The API uses explicit DTOs in `backend/internal/contracts/httpdto`. Public responses never expose source response bodies, provider credentials, raw S3 keys, or internal revision data.

In local mode without a catalog, the API exposes the 14 embedded reference stations as pending metadata. With the local catalog configured, the API exposes the reviewed station and sensor metadata.

### Ingestion collector

The `ingestion/` Go module contains the local OpenAQ v3 collector.

Implemented commands:

- `collector-cli discover`
- `collector-cli network`
- `collector-cli probe`
- `collector-cli collect`
- `collector-cli watch`
- `collector-cli reconcile`
- `collector-cli noise`
- `collector-cli verify`

The collector:

- Uses `https://api.openaq.org` and `X-API-Key`.
- Fetches original sensor measurements.
- Preserves response evidence and SHA-256 hashes.
- Prevents redirect following.
- Redacts credentials from stored evidence.
- Uses bounded pagination, timeouts, retries and request counts.
- Writes immutable local gzip archives under `ingestion/out/raw/live/`.
- Writes synthetic output separately under `ingestion/out/raw/simulated/`.
- Never mixes DEMO data into LIVE data.
- Uses enabled, licensed, metadata-verified catalog sensors only.

`probe` is a source check. It writes a preview under `ingestion/out/preview/` and never creates a LIVE archive or updates the API store.

### Hyderabad discovery result

Authenticated metadata discovery was run for all 14 locations from `backend/internal/query/seed_registry.json`.

- 14 locations discovered
- 167 distinct sensor IDs
- 161 sensors had metadata timestamps on 22 December 2026
- Sanathnagar had 11 sensors and no PM10 sensor
- The other 13 locations listed 12 sensors each
- All 14 location responses returned an empty or null `licenses` field
- A six-hour source probe returned `OBSERVED` for all 161 enabled reference sensors

Review artifacts are ignored by Git under `ingestion/out/`:

- `ingestion/out/review/hyderabad-20261222T091736.356536500Z.draft.json`
- `ingestion/out/review/hyderabad-20261222T091736.356536500Z.evidence.json`
- `ingestion/out/review/hyderabad-20261222T091736.356536500Z.sensors.csv`
- `ingestion/out/preview/20261222T093122.582597700Z.json`

The generated local catalog is ignored under `.local/hyderabad-v1.json`. It contains:

- Catalog version `hyderabad-local-20261222-v1`
- 14 stations
- 161 enabled reference sensors
- T0 `2026-12-22T09:30:00Z`, which is 3:00 pm IST
- Hourly policy based on 15-minute source intervals
- Provider coverage required and verified for the local integration catalog
- Wind direction policy enabled with a minimum direction resultant of `0.1`

The user approved continuing with local integration. Before AWS activation, the team still needs to record the actual source permission, attribution, catalog approval, boundary version and production T0 in its shared controller inventory. OpenAQ's terms state that users remain responsible for applicable third-party source terms and attribution.

### Local LIVE archive-to-API integration

`backend/internal/app/local_ingestion.go` starts a local watcher when `LOCAL_INGESTION_DIR` is provided. The watcher:

- Scans `raw/live/` every two seconds.
- Reads complete gzip archives only.
- Validates the pinned schema and catalog.
- Processes archives through the existing canonical processor.
- Recomputes dirty completed IST hours.
- Serves the resulting hourly data through the public API.
- Ignores `raw/simulated/` completely.
- Uses an in-memory store and loses readings when the API stops.
- Remembers a rejected archive by size and modification time, logs it once, and retries it only after the file changes. Covered by `backend/internal/app/local_ingestion_test.go`.

The root launcher injects `LOCAL_INGESTION_DIR=ingestion/out` when it starts the API with a catalog.

## Local environment

The root `.env` is ignored and contains the user's private OpenAQ key. Never print it, commit it, copy it into an archive, or include it in a browser bundle.

The non-secret template is `.env.example`:

```dotenv
APP_ENV=local
HTTP_ADDR=127.0.0.1:8080
APP_ORIGIN=http://127.0.0.1:3000
LOG_LEVEL=info
VITE_ENABLE_PROTOTYPE=false
OPENAQ_API_KEY=
LIVE_CATALOG_PATH=
LOCAL_AUTH_ACCOUNTS_PATH=
```

Local sign-in is optional. Set `LOCAL_AUTH_ACCOUNTS_PATH=.local/accounts.json`, then create an account with `node scripts/local.mjs account <username> ADMIN`. The password prompt hides input, and the file stores Argon2id hashes only. `WARD_OPERATOR` accounts need a reviewed catalog in which the ward is the verified mapping of a station. No ward is verified yet, so only `ADMIN` accounts can be created today. Never commit the accounts file or put credentials in fixtures.

The current local `.env` has `LIVE_CATALOG_PATH=.local/hyderabad-v1.json`. The key is set privately. Do not replace this with a seed registry, test fixture, or disabled draft.

Use Node 24, Go 1.27 and Bun 1.3.14.

From the repository root:

```powershell
node scripts/local.mjs check
node scripts/local.mjs api
```

In a second terminal:

```powershell
node scripts/local.mjs web
```

Open `http://127.0.0.1:3000`.

Useful commands:

```powershell
node scripts/local.mjs offline
node scripts/local.mjs discover
node scripts/local.mjs review
node scripts/local.mjs probe
node scripts/local.mjs collect
```

`collect` must run after a completed half-hour tick strictly after T0. For the current catalog, the first eligible scheduled tick is `2026-12-22T10:00:00Z` or 3:30 pm IST. The collector will make a bounded sweep of the enabled sensors and the running API will consume the resulting archive automatically.

## Verification already performed

- Backend `go test ./...` passed.
- Backend `go vet ./...` passed.
- Ingestion `go test ./...` passed.
- Ingestion `go vet ./...` passed.
- Frontend `bun run lint` passed.
- Frontend `bun run build` passed.
- Mobile browser smoke passed.
- All 13 public metric selectors returned 14 station projections.
- TV Display hash route returns an unavailable page.
- Workspace and admin health probes still return 404 because those routes do not exist yet.
- Auth slice, 2026-12-22, on Linux with Go 1.27.5 and Bun 1.3.14. Backend `go test -race ./...` and `go vet ./...` passed. A built API with a seeded local admin returned:
  - a generic 401 for a wrong password
  - 200 with the `env_session_local` cookie (`HttpOnly`, `SameSite=Lax`, `Max-Age=28800`) and a SessionUser carrying `csrfToken` on success
  - 403 for logout without the CSRF token
  - 204 for logout with it
  - 401 from `/auth/me` after logout
  - 200 from public stations throughout

  The API log contained no password or hash.
- Durable auth and deployment slice, 2026-12-22:
  - The DynamoDB auth adapter passed the shared `authtest` contract on DynamoDB Local. The contract includes concurrent username reservation and concurrent failure counting.
  - `node scripts/release.mjs` built bundles from a test env file. Checksums verified, the OpenAQ key was absent from `dist`, and both Nginx configs passed `nginx -t`.
  - A full chain of Docker Nginx edge with TLS, compiled API and DynamoDB Local, with the admin seeded by `urbanpulse-admin seed --auth-table`, returned:
    - 401 for a wrong password
    - 200 with `__Host-env_session` (`Secure`, `HttpOnly`)
    - 403 for logout without CSRF and 204 with it
    - 401 afterwards
    - JSON 404 for non-v1 `/api` paths
    - the SPA for deep links
  - Headless Chrome confirmed sign-in, the error state, reload persistence, the account menu, sign-out and the mobile header.
  - No passwords appeared in any log.
- Fictional producer-to-processor verification passed with `inserted=1 duplicates=0 rejected=0 skipped=0`.
- Linux amd64 artifacts were rebuilt in `release/92ad644/`.

## Remaining work, in priority order

### 1. Confirm the first genuine LIVE sweep

Run `node scripts/local.mjs collect` after the eligible tick. Inspect:

- Archive path and batch ID
- Completed, empty, partial and error outcomes
- Accepted, rejected and skipped candidates
- Source timestamps and native units
- Coverage evidence
- API station history after the local watcher processes the archive

Do not treat a successful HTTP request as proof of a complete hour. Confirm the public API's period, quality and coverage fields.

### 2. Implement real authentication and accounts

The design requires:

- Public routes without login
- `POST /api/v1/auth/login`
- `GET /api/v1/auth/me`
- `POST /api/v1/auth/logout`
- Argon2id password hashes with unique salts
- Opaque high-entropy session cookies
- Session digest storage, expiry and revocation
- Active account and `authVersion` checks
- `WARD_OPERATOR` and `ADMIN` roles
- Server-side assigned ward enforcement
- CSRF token and Origin checks on mutations
- Generic login failures and bounded rate limits
- Secure CLI account seeding without printing passwords

Do not use the current role picker as authority. Do not add demo credentials to source or fixtures. The intended durable store is the approved auth DynamoDB table, with an in-memory adapter acceptable only for local tests.

Status on 2026-12-22. These are implemented and tested:

- `internal/domain/account.go`: roles, the ward-scope invariant and username normalization
- `ports.AuthStore`: the durable port, documented against the agreed auth table keys
- the memory adapter
- `internal/auth`: Argon2id at the OWASP minimum, opaque digest-stored sessions, rotation, `authVersion` and active-account checks on every request, generic failures, per-account and per-client rate limits with `Retry-After`, and bounded hashing concurrency
- `internal/accounts`: verified-ward-only creation, with an audit record for each account
- `POST /auth/login`, `GET /auth/me` and `POST /auth/logout`, with exact-Origin and `X-CSRF-Token` checks
- the reusable `requireSession` and `requireMutation` guards
- `adminctl seed` and the local accounts file
- the OpenAPI `0.3.0-proposed` auth section

Also done:

- `internal/adapter/dynamo/auth.go` implements the durable `AuthStore` on `AUTH_TABLE`, using the keys documented on the port. It has strongly consistent reads, a three-item conditional transaction for user, username reservation and safe `USERS` pointer, and `ttlEpoch` on sessions and login windows.
- Memory and DynamoDB adapters share the contract in `internal/adapter/authtest`.
- `APP_ENV=dev` with `AUTH_TABLE` uses it with the `__Host-env_session` Secure cookie. Without `AUTH_TABLE`, sign-in stays 503, with no memory fallback.
- `adminctl seed --auth-table <table>` creates accounts there.
- Production frontend sign-in replaces any need for the role picker. The CSRF token is kept in memory only.

Still open:

- Admin account routes (create, list, disable, password reset; each bumps `authVersion` where needed).
- Clearing private query caches on logout once private routes exist.
- Agreeing the proposed 8 hour session, 15 to 128 byte password policy and rate-limit values with the team.

### 3. Implement ward data and workspace routes

Required routes from the shared contract include ward listing, boundaries, workspace summary, scoped alerts, alert detail, acknowledgment, and notification status. Do not invent ward IDs or polygons. The 14 station seed coordinates are not ward geometry.

### 4. Implement AQI and analytical read models

AQI is currently `METHOD_NOT_APPROVED`. Add the approved CPCB method, eligibility windows, method version, pollutant completeness, and clear unavailable states. Do not calculate AQI in the browser.

### 5. Implement incident rules and SNS publication

The current code has no SNS client or real alert lifecycle. Implement:

- Versioned rules
- Incident creation and recovery
- Acknowledgment separate from resolution
- LIVE and DEMO notification separation
- Consent and confirmed subscription gates
- Durable outbox and publication ledger
- Idempotent publish keys
- Explicit `PUBLISHED`, `FAILED`, `UNKNOWN`, and `NOT_REQUESTED` states
- No blind retry after ambiguous SNS outcomes

SNS `PUBLISHED` means accepted by SNS. It does not mean an email reached a mailbox.

### 6. Implement controlled DEMO replay

The existing local generator is isolated but the authenticated admin command flow is absent. Add idempotent admin simulation commands, bounded replay, run state, S3 command handling, DEMO processing and notification-off-by-default behavior.

### 7. Add the collector cloud runtime

The local collector is not an AWS Lambda. The AWS teammate still needs a collector deployment path with:

- Lambda entrypoint
- EventBridge Scheduler payload validation
- `scheduledAt` handling
- SSM SecureString retrieval for `OPENAQ_API_KEY`
- S3 archive upload
- Prefix restrictions
- Atomic complete-object publication
- Retry and overlap protection
- Partial batch behavior
- Collector release artifact and checksum

The current processor Lambda only consumes approved `raw/live/` events. It does not make the collector cloud-ready.

### 8. AWS staging and acceptance

Only after the application paths above exist should the team stage:

```text
approved catalog -> collector -> S3 raw/live -> SQS -> processor Lambda -> DynamoDB -> private API -> same-origin frontend
```

Keep scheduler activation disabled until one real post-T0 archive passes the complete acceptance sequence. Re-test duplicate delivery, correction, stale source, malformed archive, DLQ behavior, dirty-hour recomputation, API readiness and browser projection.

## Important design constraints

- Never fabricate missing LIVE observations.
- DEMO values must remain visibly and technically separate from LIVE.
- Never use CPCB codes as OpenAQ location IDs.
- Never infer ward membership from station names or nearest distance.
- Never treat 14 seed stations as 14 verified active stations without current evidence.
- Never put OpenAQ credentials in frontend code, JSON evidence, logs, Git, or release bundles.
- Never expose raw source bodies or internal S3/DynamoDB details in public DTOs.
- Never let the browser select a role, ward, SNS topic, or recipient.
- Preserve the pinned ingestion schema bytes.
- Keep the API prefix `/api/v1` and same-origin browser calls.
- Keep time on the wire in UTC RFC3339 with `Z` and align reporting windows to IST.
- Keep TV Display removed.

## Suggested first actions for Claude

1. Run `git status -sb` and confirm the branch is `feat/data-ingestion`.
2. Run `node scripts/local.mjs check` without printing `.env`.
3. Wait for the next eligible completed tick, then run `node scripts/local.mjs collect`.
4. Confirm the local API consumes the archive and that `/api/v1/public/stations/{id}/readings` contains a genuine observed period.
5. Done: local archive watcher regression test, plus the fix that stops retrying unchanged rejected archives.
6. Done: authentication end to end, local and DynamoDB (see section 2), plus the two-instance AWS deployment kit (`deploy/README.md`, `scripts/release.mjs`, `scripts/deploy.mjs`, driven by `DEPLOY_*` in `.env`). Provisioning is still the AWS teammate's; the kit never calls AWS APIs.
7. Update this handoff and the integration audit whenever a cross-team contract changes.

