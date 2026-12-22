# UrbanPulse data ingestion

Use the [root launcher](../README.md) on Windows to load the private root `.env`. Run `node scripts/local.mjs discover` for all Hyderabad registry locations or `node scripts/local.mjs review` to rebuild the disabled draft offline. Each combined draft has a matching evidence index. A single-location probe is optional.

The collector runs locally and fetches original OpenAQ observations for the reviewed station and sensor catalog. It writes compressed candidate archives for the Go processor. A missing LIVE period stays unmeasured. The collector can generate fictional data for uncovered completed hours in a separate DEMO archive.

## Inputs

- Go 1.27 and a permitted OpenAQ API key in the local `OPENAQ_API_KEY` environment variable. Keep the key out of shell history, chat, source control, and archive files. [OpenAQ API authentication](https://docs.openaq.org/using-the-api/api-key)
- The same reviewed project catalog JSON used by the Go processor, supplied with `-catalog` or `LIVE_CATALOG_PATH`. It supplies the approved version, authorized stations and instruments, one reference per metric where approved, and the aligned UTC `T0`. The fictional file under `testdata/` is for automated verification.
- A local output directory. The collector uses a same-directory hard link to publish a complete archive without replacing earlier evidence. Use a filesystem with hard-link support, such as NTFS on Windows.

## Run one permitted sweep

From `ingestion/`, with the key and catalog path set in the shell:

```powershell
go run ./cmd/collector-cli network -registry ../backend/internal/query/seed_registry.json -output ./out
go run ./cmd/collector-cli collect -output ./out
```

Network discovery records location and sensor metadata for review. Collection is a separate step. It uses only instruments enabled and verified in the reviewed catalog. The root launcher's collect command validates that catalog before the sweep.

- `collect` uses the latest logical half-hour tick unless you pass `-scheduled-at <UTC RFC3339>`. Each sensor uses three hours of overlap, clipped to `T0`. One station in each of the first 14 local scheduler slots gets a 48-hour overlap for late observations.
- `watch` performs a sweep at the current eligible slot and then at each half-hour boundary. It runs sequentially until interrupted. Use one watcher per OpenAQ key and check account limits before increasing scope. [OpenAQ rate limits](https://docs.openaq.org/using-the-api/rate-limits)
- `reconcile -station <OAQ:id> -from <UTC timestamp> -scheduled-at <UTC tick>` requests a single station over an approved post-`T0` range of up to 24 hours.
- LIVE archives are written under `out/raw/live/`. Fetch outcomes distinguish completed requests, empty results, partial pagination, and errors. Accepted candidates retain raw values, units, periods, source flags, and the exact archived response reference. The collector calls the original measurements endpoint. [OpenAQ original sensor measurements](https://docs.openaq.org/api/operations/sensor_measurements_get_v3_sensors__sensors_id__measurements_get)

Coverage from the source is preserved as provided. The backend binds the source evidence and makes final acceptance, normalization, and aggregation decisions. A fetch outcome of `COMPLETE` means pagination completed for the requested interval.

## Automatic fictional data

`collect` and `watch` generate a DEMO sample for each approved reference sensor that lacks candidate coverage across the latest completed IST hour. The output lives under `out/raw/simulated/gaps/`. A seed-based model produces the same fictional value for the same station, metric, and hour. Retries preserve an existing archive for that slot. A later LIVE arrival keeps its original source timestamp and is processed independently.

Use `-demo-gaps=false` to skip gap generation. Use `-demo-noise` with `collect` or `watch` to produce hourly synthetic noise under `out/raw/simulated/noise/`. The `noise` command can generate that labelled dataset on its own. The current public frontend reads LIVE only. Treat DEMO output as a separate data source in any future dashboard or alert integration.

## Verify without cloud resources

```powershell
go test ./...
go run ./cmd/collector-cli verify <batch.json.gz>
```

From `backend/`, check a collected LIVE archive through the processor's evidence validation and an in-memory canonical store:

```powershell
go run ./cmd/adminctl verify-live-archive <catalog.json> <batch.json.gz>
```

Review the inserted, duplicate, rejected, and skipped counts. A zero count can be a valid source result. For a provider smoke test, confirm that an authorized post-`T0` measurement actually reaches the canonical store. The collector and backend pin the same ingestion schema bytes. The lock records the source revision and SHA-256.

When the local API is started through `node scripts/local.mjs api`, it watches `ingestion/out/raw/live/` and consumes completed archives into its temporary memory store. It never consumes `raw/simulated/`, and it loses temporary readings when stopped. This path is for local integration only.

## AWS handoff

This local executable writes files. During AWS integration, wire the same collector to the approved scheduler and private S3 writer, with the OpenAQ key supplied through the approved secret path. Verify one authorized station and the exact source archive before enabling the full cadence. Send the LIVE prefix to the current processor. The generated DEMO archives await their own processing and public display path. [Backend application release](../backend/docs/application-release.md)
