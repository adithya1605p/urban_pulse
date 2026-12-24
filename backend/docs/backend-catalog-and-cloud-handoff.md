# UrbanPulse backend catalog, analytics and cloud handoff

This note records the catalog and transport milestone. See [the public application release](application-release.md) for the wired DynamoDB processor, frontend integration and AWS deployment inputs.

The backend can validate a versioned station and sensor catalog, apply its configured LIVE start time and reference sensors, and return readings over a common completed IST window. The Go tests exercise the public API with a fictional source batch. The S3 reader and SQS handler are implemented as reusable components and await a durable processor composition. The public API remains a local integration target.

## Backend behavior

| Area | Current behavior |
| --- | --- |
| Catalog | The admin CLI validates local inventory JSON. An optional local API startup file overlays the supplied seed registry. Stations absent from that inventory remain reference seeds. |
| LIVE time | The versioned catalog supplies `T0` as an RFC3339 UTC time ending in `Z` and aligned to an IST hour boundary. A window starting before `T0` reports `INSUFFICIENT_HISTORY`. |
| Reference instruments | Each station and metric has at most one explicit reference. The referenced sensor must belong to the station, match the metric and pass the existing LIVE inventory and licence gates. Additional instruments remain eligible for existing ingestion validation. |
| Overview | All stations share `coverage.windowStart` and `coverage.windowEnd`. The backend uses the requested 1h, 6h, 24h, or 7d interval and weights eligible results by covered seconds. `coverageFraction` and `sampleCount` describe the contributing evidence. |
| Metric policy | Each reference supplies its coverage floor and stale age. Low coverage yields a null projection. A qualifying value can carry `PARTIAL_COVERAGE` or `STALE`. Freshness uses the latest contributing source timestamp. |
| Corrections | Dirty hours cause `RECOMPUTATION_PENDING` for the affected projection. The memory adapter reads the indexed buckets and dirty status under one lock. |
| Specialized summaries | Wind direction uses vector statistics retained in newly computed buckets. Older wind buckets require recomputation for multi-hour rollups. The internal noise rollup combines acoustic energy. Public LIVE rejects noise, and public DEMO returns 503 after run ID validation until a run allowlist and read model exist. |
| Cloud mode | `APP_ENV=dev` serves liveness and returns 503 for public queries and readiness while durable dependencies are absent. The local catalog file is accepted only in `APP_ENV=local`. |

The proposed public OpenAPI version is `0.2.0-proposed`. AQI and advisory values remain unavailable pending approved methods and data. The in-memory overview uses bounded bulk hour reads as a local integration path. Production should materialize current rollups or use an approved bounded access pattern.

## Test the inventory path

From `backend/`, run the following with a reviewed local catalog file.

```powershell
go run ./cmd/adminctl validate-catalog C:/path/to/project-catalog.json
$env:APP_ENV = 'local'
$env:LOCAL_CATALOG_PATH = 'C:/path/to/project-catalog.json'
go run ./cmd/api
```

Open `http://127.0.0.1:8080/api/v1/public/stations` and `http://127.0.0.1:8080/api/v1/public/overview?metric=pm25&window=6h`. API startup with a catalog verifies the metadata projection against an empty memory store. Run `go test ./internal/processing -run TestLivePipeline -v` to exercise candidate validation, the canonical store, hour recomputation, and the HTTP projection with isolated test evidence. Opening the example below is sufficient for validating the file shape. Its identifiers, verification flags and timestamp are fictional test inputs.

```json
{
  "catalogVersion": "fixture-only",
  "t0": "2026-12-22T03:30:00Z",
  "stations": [{
    "id": "OAQ:999999",
    "sourceLocationId": 999999,
    "name": "Fictional station",
    "provider": "OpenAQ",
    "enabled": true,
    "inventoryVerified": true,
    "licenceApproved": true,
    "mappingStatus": "PENDING",
    "references": {
      "pm25": {
        "sensorId": "OAQ-SENSOR:999999",
        "staleAfterSeconds": 3600,
        "minimumWindowCoverage": 0.75
      }
    }
  }],
  "sensors": [{
    "id": "OAQ-SENSOR:999999",
    "stationId": "OAQ:999999",
    "sourceSensorId": 999999,
    "sourceParameterId": 1,
    "sourceParameterName": "pm25",
    "metric": "pm25",
    "rawUnit": "ug/m3",
    "enabled": true,
    "metadataVerified": true,
    "licenceApproved": true
  }]
}
```

The optional station fields `latitude`, `longitude` and `coordinateSource` capture coordinate provenance. A `VERIFIED` station mapping requires `wardId`, coordinates, and a station `boundaryVersion` matching the project boundary version. `OUTSIDE` likewise needs verified coordinates and the matching boundary version. `PENDING` and `AMBIGUOUS` have no ward ID. Catalog validation checks structure and relationships. The approved evidence and activation decision come from the project owners.

## Teammate plan

### Data ingestion

- Deliver the versioned station and sensor inventory with metadata, licence evidence, coordinates and actual native intervals. Coordinate with backend on one reference sensor per station and supported metric, the minimum analytical coverage, freshness policy and the real `T0`.
- Share sanitized examples from the authorized provider response alongside an ingestion batch and a duplicate or correction example. Preserve the v1.0.0 ingestion envelope, stable IDs and existing storage prefixes. The CLI catalog JSON is backend input for local verification.
- Keep DEMO archives under `raw/simulated/` with a run ID in the envelope. Keep scheduled noise and controlled runs separate from LIVE.

### Frontend

- Use relative `/api/v1` calls for the public slice. Use `station`, `stations`, `stationMetrics`, `coverage.windowStart` and `coverage.windowEnd` from the proposed OpenAPI. Handle a null `reading`, null coverage evidence, `PARTIAL_COVERAGE`, `STALE`, `INSUFFICIENT_HISTORY` and `RECOMPUTATION_PENDING` distinctly.
- Keep seed markers neutral. Retain the source timestamp and selected window when a value is stale. Present a service-unavailable state for 503.
- The current frontend on `main` imports bundled fixture data. Replace those public data hooks with API reads and keep fixture-only auth, operator and simulator actions out of the release until their backend routes exist. Pin a Bun version that can install the committed lockfile or regenerate the lockfile with the team's pinned version, then verify the frozen install, TypeScript and production build on a clean checkout.
- A temporary export of `main` at `7903422` failed `bun install --frozen-lockfile --ignore-scripts` with Bun 1.3.14 because the checked-in lockfile uses `lockfileVersion: 2`. Regenerating the lockfile in that export let TypeScript and the Vite production build pass. The team should review the dependency resolution before publishing a replacement lockfile.

### AWS controller

- Provide the approved region, bucket name and owner account ID, standard raw SQS queue ARN, versioning policy, execution roles, table inventory, retention and DLQ settings. Share configuration identifiers through the team handoff. The production runtime uses service roles.
- Configure the two raw prefixes on the approved S3 notification and restrict the queue to that source. Enable `ReportBatchItemFailures` on the Lambda event source mapping when the durable consumer is ready. The handler keeps failed message IDs for retry and acknowledges a matching S3 test notification. A failed multi-object message can replay an earlier successfully processed object, so storage and checkpoints must remain idempotent. [AWS S3 notification format](https://docs.aws.amazon.com/AmazonS3/latest/userguide/notification-content-structure.html), [AWS partial batch responses](https://docs.aws.amazon.com/lambda/latest/dg/services-sqs-errorhandling.html)
- Scope object reads to the approved bucket and archive prefixes. The Go reader checks expected bucket ownership, event ETag, byte length and version when present. Versioned reads use `s3:GetObjectVersion`. The deployed client and role still require validation in the controller's environment. [AWS GetObject](https://docs.aws.amazon.com/AmazonS3/latest/API/API_GetObject.html)
- Plan the public frontend TLS edge and private Go listener. The edge must forward `/api/v1/*` intact to the backend. Use separate health and readiness checks and a same-origin browser smoke test on the integration branch.

### Backend release gates

1. Agree the DynamoDB item and transactional checkpoint layout. Implement and test durable imports, idempotent batch claims, reading revisions, dirty work, recomputation, bounded reads and dependency readiness. Wire these adapters and the archive consumer into the processor executable after the durable completion semantics are defined.
2. Complete the approved analytics, geography, account and session, ward scope, incidents, notifications and controlled DEMO work for whichever release scope the team agrees. Provider access, real `T0`, ward geometry, alert methods and notification recipients require project evidence.
3. Test both components together on a separate integration branch. Verify clean builds, same-origin public requests, auth and role behavior for exposed routes, the queue-to-read path against authorized fixtures, failover and deployment rollback. Merge and publish with the frontend and AWS controller after that gate.
