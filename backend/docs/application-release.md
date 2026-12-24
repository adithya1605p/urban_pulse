# UrbanPulse public application release

See the [Hyderabad integration audit](hyderabad-integration-audit.md) for the current scope, source verification findings and teammate checklist.

This release connects the frontend's overview, station locations, hour-by-hour history and common-window comparison to the Go public API. The Lambda processor validates LIVE gzip archives, records canonical readings and corrections in DynamoDB, and computes hourly projections. The public API uses the same reviewed catalog version and reads the projected hours. Public AQI, ward operations, account administration, advisories, notifications and controlled DEMO require their remaining application and approval work. The production frontend leaves those prototype actions out of its navigation.

## Two-instance EC2 deployment

For the public-edge plus private-API layout, use `node scripts/release.mjs` and `node scripts/deploy.mjs` with the `DEPLOY_*` settings in the root `.env`. They work on Linux, macOS and Windows. The [deployment runbook](../../deploy/README.md) describes the bundles, the Nginx edge, the systemd units and the first-administrator seeding. The PowerShell build below still produces the original flat artifact set.

Sign-in in `APP_ENV=dev` needs `AUTH_TABLE` (string `PK` and `SK`, TTL on `ttlEpoch`) and `TRUSTED_PROXY_CIDRS` set to the edge subnet. The API role needs `GetItem`, `PutItem`, `UpdateItem`, `DeleteItem`, `Query` and `ConditionCheckItem` on that table. Without `AUTH_TABLE`, sign-in answers 503.

## Build

Use Go 1.27 and Bun 1.3.14. On Windows PowerShell or PowerShell 7, run from the repository root.

```powershell
.\scripts\build-release.ps1 -Architecture amd64
```

Use `arm64` when both targets use Graviton. For mixed EC2 and Lambda architectures, run the script twice with separate `-OutputDirectory` values and take each Go artifact from the matching build. The output contains `urbanpulse-api`, `urbanpulse-admin`, `urbanpulse-processor.zip`, `urbanpulse-web.zip` and `SHA256SUMS`. The processor archive contains executable `bootstrap` at ZIP root for the `provided.al2023` runtime. The frontend archive contains the built static site.

## Shared catalog

The [data ingestion component](../../ingestion/README.md) uses this same catalog and can verify local producer archives against the processor before AWS staging.

Install the same reviewed, immutable JSON file on the API instance and in the Lambda package or an approved layer. `LIVE_CATALOG_PATH` points to its path on each runtime. Validate the file with `urbanpulse-admin validate-catalog <path>`. Keep the catalog version and `T0` equal to the collector settings. Catalog updates that remove a reference sensor need an empty dirty queue before the worker changes to the new version.

Use the shape in the [catalog handoff](backend-catalog-and-cloud-handoff.md#test-the-inventory-path) and add a reviewed `hourly` object to each processor reference. Example for a fictional one-hour instrument whose provider omits coverage.

```json
{
  "version": "fixture-hours-v1",
  "allowedIntervalsSeconds": [3600],
  "minimumCoverage": 1,
  "nativeIntervalVerified": true,
  "providerCoverageVerified": false
}
```

Set these values from actual provider evidence. Wind direction additionally needs an approved `windDirectionVerified` value of true and its `minDirectionResultant` threshold. Keep method versions distinct when eligibility or processing changes.

## API instance and HTTPS frontend edge

Set `APP_ENV=dev`, `HTTP_ADDR=0.0.0.0:8080` on the private instance, `APP_ORIGIN` to the public HTTPS origin, and supply `AWS_REGION`, `TELEMETRY_TABLE`, and `LIVE_CATALOG_PATH`. The API uses the EC2 instance role. Allow the approved frontend edge or health-check network to reach port 8080. The edge serves the contents of `urbanpulse-web.zip` and forwards the original browser path under `/api/v1/`. For an Nginx edge, use the following inside the controller's HTTPS server block, replacing the placeholder with the approved private listener.

```nginx
location /api/v1/ {
    proxy_pass http://urbanpulse-api.internal:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
}

location / {
    try_files $uri $uri/ /index.html;
}
```

The upstream URL has no URI suffix, so the API receives the full path. Keep `/healthz` and `/readyz` on the private listener for probes. `/readyz` checks that the API role can read the configured telemetry table. A ready service can still have no observations for a given window. [Nginx proxy_pass](https://nginx.org/en/docs/http/ngx_http_proxy_module.html#proxy_pass)

## Processor and durable state

- Use the region supplied by the Lambda runtime. Set `DATA_BUCKET`, `DATA_BUCKET_OWNER`, `RAW_QUEUE_ARN`, `TELEMETRY_TABLE`, `OPS_TABLE`, and `LIVE_CATALOG_PATH`. Use the Lambda execution role and the approved SQS event mapping with partial batch responses. Match Lambda architecture to the ZIP. Use a timeout below the five-minute batch claim lease and size the queue visibility timeout for the deployed Lambda.
- Send only `raw/live/` object-created events to this deployment. The current worker only consumes LIVE batches. Give the worker object read and versioned-object read as applicable on that prefix. Supply a DLQ for malformed archives, mismatched inventory, and repeated infrastructure failures.
- Configure a maintenance invocation with `{"kind":"RECOMPUTE_DIRTY_HOURS"}` at the collector cadence. Work is bounded to 100 completed dirty hours per drain. The durable pending queue allows work to survive a restart and lets completed hours be recomputed when collection pauses. Monitor backlog before increasing processing concurrency.
- Use the existing telemetry and ops tables with string `PK` and `SK`. DynamoDB items store a `document` binary attribute with UTF-8 JSON and separate CAS attributes. Telemetry uses `RAW#LIVE#-#<stationId>#<metric>#<sensorId>#<YYYYMM>` and `HOUR#LIVE#-#<stationId>#<metric>#<YYYYMM>`, partitioned by the UTC period end. Sort time strings use `20060102T150405.000000000Z`. Revision rows use `REV#LIVE#<readingId>`. Ops rows use `BATCH#<batchId>/META` and `WORK#PENDING/HOUR#<endKey>#<stationId>#<metric>`. The active inventory file is the release input for both services. Existing cloud table layouts with different attribute representations require coordination before enabling the processor.
- The worker uses strongly consistent reads and DynamoDB transactions for originals, revisions, dirty state and publication. Its role needs `GetItem`, `Query`, and the actions used by the transactions: `PutItem`, `UpdateItem`, and `DeleteItem` on the named tables as applicable. The API role needs `BatchGetItem` on telemetry only. The API role needs no S3 or SQS access for this release. [DynamoDB batch reads](https://docs.aws.amazon.com/amazondynamodb/latest/APIReference/API_BatchGetItem.html)

## Verification and cutover

1. Check the artifact hashes and run the private liveness and readiness probes.
2. Fetch `/api/v1/public/overview?metric=pm25&window=1h` from the public HTTPS origin and open the frontend. Verify the selected period, station identity, and honest unavailable states before any observed data arrives.
3. Feed a team-approved post-`T0` LIVE batch to staging. Verify SQS delivery, the processor ledger and DynamoDB hour, then confirm the matching value, source time and coverage in the browser. Replay the archive and deliver a correction. The browser should see the latest committed result and pending recomputation when applicable.
4. Keep the previous API, processor and frontend artifacts available for rollback. Revert application versions and their catalog together if an integration check fails. The deployment owner coordinates queue redrive and the return to an active catalog version.

The automated backend integration test uses DynamoDB Local and a fictional S3 fixture. Set `TEST_DYNAMODB_ENDPOINT` to a disposable numeric loopback endpoint and run `go test -count=1 ./internal/processing -run TestDynamoLiveArchiveToPublicAPI -v` from `backend/`. The test sends SQS events through the Lambda handler, stores a batch, processes a correction and verifies the result through the public API. [DynamoDB Local](https://docs.aws.amazon.com/amazondynamodb/latest/developerguide/DynamoDBLocal.DownloadingAndRunning.html)
