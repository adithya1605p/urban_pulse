package processing

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/memory"
	"github.com/adithya1605p/urban_pulse/internal/catalog"
	wire "github.com/adithya1605p/urban_pulse/internal/contracts/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ingestion"
)

func TestLivePipeline(t *testing.T) {

	ctx := context.Background()

	providerBody := `{
		"meta": {"page": 1},
		"results": [{
			"value": 25.5,
			"parameter": {
				"id": 1,
				"name": "pm25",
				"units": "ug/m3"
			},
			"flagInfo": {"hasFlags": false},
			"period": {
				"label": "30 minutes",
				"interval": "00:30:00",
				"datetimeFrom": {
					"utc": "2026-12-22T03:30:00Z",
					"local": "2026-12-22T09:00:00+05:30"
				},
				"datetimeTo": {
					"utc": "2026-12-22T04:00:00Z",
					"local": "2026-12-22T09:30:00+05:30"
				}
			},
			"coverage": null
		}]
	}`

	encodedBody, err := json.Marshal(providerBody)
	if err != nil {
		t.Fatal(err)
	}

	candidate := `{
		"stationId": "OAQ:999999",
		"sensorId": "OAQ-SENSOR:999999",
		"metric": "pm25",
		"dataset": "LIVE",
		"sourceKind": "OBSERVED",
		"provider": "OpenAQ",
		"value": 25.5,
		"unit": "ug/m3",
		"periodStart": "2026-12-22T03:30:00Z",
		"periodEnd": "2026-12-22T04:00:00Z",
		"measuredAt": "2026-12-22T04:00:00Z",
		"collectedAt": "2026-12-22T04:00:04Z",
		"scheduledAt": "2026-12-22T04:00:00Z",
		"sourceLocationId": 999999,
		"sourceSensorId": 999999,
		"sourceParameterId": 1,
		"sourceParameterName": "pm25",
		"responseRef": "test-response",
		"resultIndex": 0,
		"flags": false,
		"coverage": null,
		"candidateStatus": "EXTRACTED"
	}`

	invalidCandidate := strings.Replace(
		candidate,
		`"value": 25.5`,
		`"value": 30`,
		1,
	)

	raw := fmt.Sprintf(`{
		"schemaVersion": "1.0.0",
		"batchId": "test-batch",
		"jobId": "test-job",
		"jobType": "SCHEDULED_COLLECT",
		"dataset": "LIVE",
		"t0": "2026-12-22T03:30:00Z",
		"scheduledAt": "2026-12-22T04:00:00Z",
		"startedAt": "2026-12-22T04:00:01Z",
		"collectedAt": "2026-12-22T04:00:05Z",
		"catalogVersion": "test-catalog",
		"responses": [{
			"responseRef": "test-response",
			"locationId": 999999,
			"sensorId": 999999,
			"endpoint": "measurements",
			"windowStart": "2026-12-22T03:30:00Z",
			"windowEnd": "2026-12-22T04:00:00Z",
			"page": 1,
			"receivedAt": "2026-12-22T04:00:04Z",
			"httpStatus": 200,
			"body": %s,
			"bodyTruncated": false
		}],
		"outcomes": [],
		"records": [%s, %s, %s]
	}`,
		encodedBody,
		candidate,
		candidate,
		invalidCandidate,
	)

	decoder, err := wire.NewDecoder(1024 * 1024)

	if err != nil {
		t.Fatal(err)
	}

	batch, err := decoder.Decode([]byte(raw))

	if err != nil {
		t.Fatal(err)
	}

	station := catalog.Station{
		ID:                "OAQ:999999",
		SourceLocationID:  999999,
		Name:              "Fictional test station",
		Provider:          "OpenAQ",
		Enabled:           true,
		InventoryVerified: true,
		LicenceApproved:   true,
		MappingStatus:     catalog.MappingPending,
	}

	sensor := catalog.Sensor{
		ID:                  "OAQ-SENSOR:999999",
		StationID:           station.ID,
		SourceSensorID:      999999,
		SourceParameterID:   1,
		SourceParameterName: "pm25",
		Metric:              domain.MetricPM25,
		RawUnit:             "ug/m3",
		Enabled:             true,
		MetadataVerified:    true,
		LicenceApproved:     true,
	}

	snapshot, err := catalog.NewSnapshot(
		"test-catalog",
		[]catalog.Station{station},
		[]catalog.Sensor{sensor},
	)

	if err != nil {
		t.Fatal(err)
	}

	policy := ingestion.BatchPolicy{
		ExpectedDataset: domain.DatasetLive,
		T0: time.Date(
			2026, 12, 22, 3, 30, 0, 0, time.UTC,
		),
		CatalogVersion: "test-catalog",
		Cutoff: time.Date(
			2026, 12, 22, 4, 0, 0, 0, time.UTC,
		),
		Now: time.Date(
			2026, 12, 22, 4, 1, 0, 0, time.UTC,
		),
	}

	liveBatch, err := ingestion.NewLiveBatch(
		batch,
		policy,
		snapshot,
		ingestion.ArchiveRef{
			Bucket:    "fictional-test-bucket",
			ObjectKey: "raw/live/integration-test.json.gz",
		},
		1024*1024,
	)

	if err != nil {
		t.Fatal(err)
	}

	store, err := memory.NewReadingStore(48)

	if err != nil {
		t.Fatal(err)
	}

	report, err := ProcessLive(
		ctx,
		liveBatch,
		store,
		policy.Now,
	)

	if err != nil {
		t.Fatal(err)
	}

	if report.Total != 3 ||
		report.Inserted != 1 ||
		report.Duplicates != 1 ||
		report.Rejected != 1 {

		t.Fatalf("unexpected processing report: %+v", report)
	}

	readingID := report.Outcomes[0].ReadingID

	stored, exists, err := store.Get(
		ctx,
		readingID,
	)

	if err != nil || !exists {
		t.Fatal("canonical reading was not stored")
	}

	if *stored.Reading.Value != 25.5 ||
		stored.Reading.Revision != 1 {

		t.Error("incorrect stored measurement")
	}

	dirty, err := store.ListDirty(ctx, 10)

	if err != nil || len(dirty) != 1 {
		t.Fatal("expected one dirty hourly window")
	}

	t.Logf(
		"Pipeline result: inserted=%d duplicates=%d rejected=%d dirty=%d",
		report.Inserted,
		report.Duplicates,
		report.Rejected,
		len(dirty),
	)
}
