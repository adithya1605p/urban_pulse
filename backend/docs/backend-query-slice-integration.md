# Backend query slice integration note

**Date:** 22 December 2026  
**Status:** Implemented local slice, proposed wire contract, no cloud or live-source integration

This note records the first local slice. See [the catalog and cloud handoff](backend-catalog-and-cloud-handoff.md) for the current API behavior, fixture instructions and release dependencies.

## What changed

The backend now exposes a repository-backed public query slice under `/api/v1`.

The overview field is wired as `station` because that is the exact frontend v2.1 DTO example. The handoff's prose uses “selected station” as a concept. The OpenAPI proposal and frontend fixtures should use the same `station` field during sign-off.

- `GET /api/v1/public/stations` returns the 14 supplied Hyderabad seed records.
- `GET /api/v1/public/overview` returns the bulk station list, nullable `station`, `stationMetrics`, coverage metadata, legend and empty public advisories.
- `GET /api/v1/public/stations/{stationId}/readings` returns bounded hourly points with explicit `NO_DATA`, `METADATA_PENDING` or `RECOMPUTATION_PENDING` gaps.
- The history route accepts either the bounded `window` values or an explicit UTC `from`/`to` pair on exact IST hour boundaries. The pair is exclusive at `to`, limited to seven days and cannot include future incomplete hours.
- `backend/contracts/openapi.yaml` records the implemented first-route DTO proposal. It is versioned as `0.1.0-proposed` and is not a joint approval record.
- `internal/contracts/httpdto` owns public response structs. Domain, ingestion and storage structs are not serialized directly.
- `internal/query` owns query validation, pending seed loading, public projections and LIVE/DEMO separation.
- `internal/ports.HourRead` and the memory adapter provide an atomic bucket plus dirty-generation status. A prior hour is never served as current while it is dirty.
- `internal/app` wires an in-memory query service for local development only. It contains no AWS SDK, credentials, provider calls or fallback observations.
- The exact supplied seed registry is embedded as `internal/query/seed_registry.json`. Coordinates are labelled `CPCB_REFERENCE_PENDING_VERIFICATION`, all records remain `PENDING_METADATA`, and no seed is treated as active.

## Current response behavior

- `dataset` defaults to `LIVE`. `DEMO` requires `runId`, and `LIVE` rejects a supplied `runId`.
- Overview `metric` defaults to `aqi`. AQI is returned as a nullable station metric with reason `METHOD_NOT_APPROVED`. The backend does not emit a regulatory AQI from a single pollutant or from fixtures.
- `window` accepts `1h`, `6h`, `24h` or `7d` and defaults to `1h`.
- No station is selected implicitly. `station` is `null` unless `stationId` is supplied.
- A pending seed is a known catalog item and is returned with `reading: null` and an explicit reason. Unknown station IDs return `404`.
- Public responses do not contain raw response bodies, source evidence, provider credentials, storage keys, internal revision history or private operational data.
- The local app has no canonical readings at startup. It returns pending metadata and honest no-data results until an approved ingestion/persistence path is wired.
- `/readyz` remains `503 NOT_READY` because the app has no verified dependency checker. The query slice does not change readiness semantics.

## Teammate plan changes

### Frontend

1. Use the route paths and DTO names in `backend/contracts/openapi.yaml` as the current local integration target.
2. Treat `station`, `reading`, `value`, `measuredAt`, `ingestedAt`, `wardId`, `t0` and `boundaryVersion` as nullable where the schema says so.
3. Render the 14 stations as reference seeds with `inventoryStatus=PENDING_METADATA`, `mappingStatus=PENDING` and `coordinateSource=CPCB_REFERENCE_PENDING_VERIFICATION`. Do not label them active or measured.
4. Keep the overview map bulk request as one request. Use `stationMetrics` for per-station marker state and render a neutral marker when `reading` is null.
5. Keep the AQI view unavailable until the backend publishes an approved AQI method and valid windows. Do not calculate AQI in the browser.
6. Keep LIVE and DEMO query keys separate. A DEMO request must include an approved `runId`. Scheduled noise and controlled simulation remain future work.
7. Treat `NO_DATA`, `METADATA_PENDING`, `METHOD_NOT_APPROVED` and `RECOMPUTATION_PENDING` as distinct UI states. Do not convert them to zero.
8. Use `X-Request-ID` and `requestId` for support diagnostics. The error envelope now also permits `fieldErrors`.

The OpenAPI file is a proposal pending the frontend and data-owner sign-off. If the frontend needs a field rename, nullability change or different history point wrapper, record that as a coordinated contract change and update the Go DTOs, OpenAPI and fixtures together.

### Data-ingestion developer

1. Continue publishing the existing canonical ingestion batch v1.0.0. This slice does not change `backend/contracts/ingestion-batch.schema.json`.
2. Supply the authenticated station/sensor catalog as a versioned adapter input when available. Do not overwrite `seed_registry.json` with unverified provider metadata.
3. Provide the approved mapping status, coordinate provenance, capabilities and sensor-to-metric IDs needed to replace the pending seed service. The query service expects a station sensor map and keeps all station IDs in the `OAQ:<locationId>` namespace.
4. Preserve `LIVE` without a run ID and `DEMO` with a run ID. Do not route synthetic records into the LIVE projection.
5. Keep source timestamps and interval boundaries authoritative. The query service uses completed IST hourly windows and does not manufacture measured times from poll time.

### AWS/controller

No AWS resources, credentials, S3, SQS, DynamoDB, SNS, schedules or deployment settings were changed. The next adapter work still requires the approved inventory, IAM roles, bucket/prefix/event configuration, retention policy, budget and T0. The local memory service must be replaced by an explicitly constructed persistent read adapter before any readiness claim or cloud deployment.

## Verification run

From `backend/`:

```text
gofmt -w internal/contracts/httpdto/public.go internal/query/public.go internal/query/seed.go internal/ports/hour.go internal/adapter/memory/hours.go internal/transport/http/response.go internal/transport/http/router.go internal/app/server.go
go test ./...
```

The complete test suite passed after the query slice was added. The result verifies local code and tests only. It does not verify provider access, actual station activity, ward geometry, AQI approval, AWS permissions or deployment.

## Next backend batch

The next implementation batch should add query-service tests for the exact approved DTO fixture, then implement the agreed catalog and persistence adapters. After that, add bounded `from`/`to` history filters, rolling windows and freshness from actual measured timestamps. Authentication, workspace scope, alerts, simulation command handling and AWS adapters remain separate milestones.
