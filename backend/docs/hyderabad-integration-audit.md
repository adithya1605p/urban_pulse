# Hyderabad integration audit and teammate plan

Reviewed 22 December 2026 on `feat/data-ingestion`. Scope is the Hyderabad regional network. The public map covers reference points. Ward and municipal coverage require separate geographic evidence. TV display has been removed at the project owner's request. Retire that route and its acceptance checks. The original APEX references and historical design files remain unchanged.

## What works today

The [local launcher](../../README.md) starts a public Go API and React UI. The production entry in [main.tsx](../../frontend/src/main.tsx) loads the public observatory. Local design mode uses a role picker and simulated actions. The production observatory has server-backed sign-in. It uses a hashed local accounts file in local mode and the DynamoDB auth table in `APP_ENV=dev`. Both are seeded with `adminctl seed`. The role picker remains in local design mode only.

| Area | Observed status | What remains |
|---|---|---|
| Browser | Tested navigation, station selection, hourly history and comparison on a phone viewport. Twelve sensor metrics plus AQI are selectable. | AQI remains unavailable pending approved method and eligible data. The coordinate plot still needs a geographic basemap, approved ward layers and accessible fallbacks. |
| Public API | [Router](../internal/transport/http/router.go) exposes stations, overview and station readings. Overview supports common windows. | Add ward list, detail and boundaries, dedicated comparison and genuine public advisories. The current comparison filters overview rows. |
| Authentication | [Login, me and logout](../internal/transport/http/auth.go) use Argon2id, digest-stored opaque sessions, Origin and CSRF checks, generic failures and rate limits. The stores are a local hashed file, or the [DynamoDB auth table](../internal/adapter/dynamo/auth.go) in dev with the `__Host-` Secure cookie. Both pass one shared contract. The production frontend signs in and out. Workspace and admin routes still return 404. | Add admin account routes and scoped workspaces. Agree on the session length, password policy and rate-limit values. |
| Source | Authenticated metadata retrieved for every seed location. Collector writes local files. | Review source permissions, instruments, sample intervals, reference policies and T0. Run an approved measurement sweep. |
| Processing | LIVE archive validation, deduplication, revisions and hourly processing exist. The local producer-to-consumer test inserted one fictional record with zero rejections. | Connect local ingestion and API to the same store for dashboard tests. Verify S3 to SQS to Lambda to DynamoDB to browser in staging. |
| Alerts | No real incident evaluation, routing ledger or SNS publish call. No email was sent. | Implement rules, scoped incidents, acknowledgment, durable publication state and a processor publisher. |
| DEMO | Separate deterministic local noise and gap archives. | Build the authenticated replay API, command schema, generator, isolated DEMO processing, run evidence and UI. Keep synthetic data out of LIVE. |
| Packaging | [`scripts/release.mjs`](../../scripts/release.mjs) builds per-instance bundles from `DEPLOY_*` in `.env`: the API with admin CLI, and the compiled Bun web server with `dist`. It also renders env files, the Nginx edge config, hardened systemd units and optional processor and IAM artifacts. [`scripts/deploy.mjs`](../../scripts/deploy.mjs) installs them over SSH with ProxyJump. See [deploy/README.md](../../deploy/README.md). | Add the collector Lambda, scheduler event handling, parameter lookup and S3 sink. |

## Source discovery

The 22 December OpenAQ metadata snapshot contained 14 locations and 167 distinct sensor IDs. Thirteen stations listed 12 instruments. Sanathnagar listed 11 and had no PM10 entry. Every station listed PM2.5. Of the 167 sensors, 161 had a last reported UTC date of 22 December. This count describes metadata timestamps only. It cannot establish current availability, station eligibility or full-hour coverage.

| Location | Older last reported UTC date | Instruments to investigate |
|---|---|---|
| Bollaram Industrial Area | 27 November 2026 | Temperature, humidity, wind speed and direction |
| Bollaram Industrial Area | 15 August 2026 | NOx |
| New Malakpet | 23 June 2026 | Temperature |

All 14 location responses returned null for `licenses`. Record the applicable provider terms, use permission and attribution separately. Keep permissions pending until reviewed. The draft preserves OpenAQ source parameter names, sensor IDs and native units. The provider's `relativehumidity` in percent maps to `humidity`. Temperature unit `c` is accepted as Celsius. [Location metadata](https://docs.openaq.org/resources/locations) and [sensor metadata](https://docs.openaq.org/api/operations/sensors_get_v3_locations__locations_id__sensors_get) describe the upstream fields.

## Implementation order and owners

1. **Data and backend** review the combined draft and evidence under `ingestion/out/review/`. Validate coordinates, source identity, usage terms, measurement flags, interval semantics, unit conversion and overlap on authorized probes. Preserve unavailable sensors as disabled. Choose an explicit reference instrument for each approved station metric. Set freshness, minimum coverage and hourly interval policy from evidence. Keep unknown wards pending. Obtain the approved boundary version before mapping any wards.
2. **Data, backend and controller** record a version and one actual collection start at a full IST hour, stored as UTC. Preserve all station identities even when only a subset is enabled. Save a separate reviewed catalog, use its path in the root `.env`, then run the local check and collect commands. Do not backfill before that start. Confirm a genuine accepted period and source timestamp. Inspect partial outcomes and lag before scheduling. Keep the underlying seed file unchanged.
3. **Backend and frontend** can implement login in parallel with metadata review. Public access stays anonymous. Add secure CLI account provisioning, login, session lookup, logout, role checks, session revocation and CSRF checks. Bind a ward operator to a verified assignment. Test anonymous, expired, disabled, cross-ward and admin cases. Replace the prototype role picker with server-backed sign-in. Never accept a client-selected role as evidence of authority.
4. **Backend** implement the rule and incident lifecycle and persist notification intent with the incident. Acknowledgment records who saw an alert. Recovery is a separate event. Validate the current ward binding, consent and confirmation at publish time. Use isolated LIVE and DEMO topics and an idempotency ledger. Suppress unmapped or unconfirmed routes. Record uncertain send outcomes for reconciliation. No blind retry after an ambiguous publish.
5. **Frontend and backend** wire assigned alerts, acknowledgments, masked notification state and administrator controls. Add bounded DEMO replay with notification off by default. Verify a duplicate event creates no second publish with a fake adapter. Test a real DEMO notification only with explicit approval and a confirmed consenting test recipient. Record SNS acceptance and inbox receipt separately.
6. **AWS teammate** retain the private API and same-origin edge. Confirm actual names, region, architecture, DNS, roles, budget and retention from the controller inventory. Keep automatic collection, simulated event routing and notifications off until their code and corresponding tests are ready. The current processor consumes `raw/live/` only. Rebuild from a selected revision using the [release guide](application-release.md) and verify replay, correction, queue failure and recovery before promotion. Use the [two-instance runbook](../../deploy/README.md) for the public edge and the private API. No cloud provisioning or deployment was performed in this review.

## APEX document crosswalk

| Input | How to interpret it for this branch |
|---|---|
| `backend-query-slice-integration.md` | Historical public-query milestone. The three routes remain. Durable LIVE adapters have since been added. |
| `Environmental_Ingestion_Batch_Schema.json` | Matches both pinned schema files byte for byte. Keep schema 1.0.0 and separate datasets. |
| `Environmental_Platform_Frontend_Design_Spec.md` | Public UI partly implemented. Login, ward, administrator, maps and notification sections remain acceptance targets. TV removed from scope. |
| `Environmental_Platform_Visual_Reference.html` | Illustrative values and interactions only. Do not use as proof of login or message delivery. |
| `Hyderabad_AWS_Administrator_Setup_and_Deployment_Spec.md` | Controller deployment proposal. The collector, authentication and notification paths require additional software. |
| `Hyderabad_Data_Ingestion_and_Simulation_Spec.md` | Network discovery and original measurements are separate steps. Scheduled noise and controlled replay have separate semantics. |
| `Hyderabad_Go_Backend_Implementation_Spec.md` | Section 16 phases 2–4 are partial. Sessions, rules, controlled demo and cloud acceptance in phases 5–8 remain open. |
| `Hyderabad_Station_Seed_Registry.json` | Matches the embedded reference registry byte for byte. Location identifiers alone cannot select instruments or confirm ward assignments. |
| `urbanpulse-backend-data-shared-responsibility.md` | Producer writes evidence. Backend owns canonical data, roles and publication. Joint test cases BD09–BD13 and BD16 still need real integration. |
| `urbanpulse-team-integration-standard.md` | Use the shared naming and route proposals for review. This checkout uses sibling modules. Reconcile actual controller inventory and runtime packaging before freezing a release. |
