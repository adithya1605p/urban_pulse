package processing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/memory"
	"github.com/adithya1605p/urban_pulse/internal/aggregate"
	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/contracts/httpdto"
	wire "github.com/adithya1605p/urban_pulse/internal/contracts/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/health"
	"github.com/adithya1605p/urban_pulse/internal/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/query"
	httptransport "github.com/adithya1605p/urban_pulse/internal/transport/http"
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

	input, err := json.Marshal(map[string]any{
		"catalogVersion": "test-catalog",
		"t0":             "2026-12-22T03:30:00Z",
		"stations": []catalog.ProjectStation{{
			Station: station,
			References: map[domain.Metric]catalog.Reference{
				domain.MetricPM25: {SensorID: sensor.ID, StaleAfterSeconds: 3600, MinimumWindowCoverage: 0.5},
			},
		}},
		"sensors": []catalog.Sensor{sensor},
	})
	if err != nil {
		t.Fatal(err)
	}
	project, err := catalog.LoadProject(bytes.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}

	policy := ingestion.BatchPolicy{
		ExpectedDataset: domain.DatasetLive,
		T0:              project.T0,
		CatalogVersion:  "test-catalog",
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
		project.Snapshot,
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

	now := time.Date(2026, 12, 22, 4, 40, 0, 0, time.UTC)
	public, err := query.NewCatalogService(project, store, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	router := httptransport.NewRouter(slog.New(slog.DiscardHandler), health.NewService(nil), public)
	overview := func(window string) httpdto.OverviewResponse {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet,
			"/api/v1/public/overview?metric=pm25&stationId=OAQ:999999&window="+window, nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		var body httpdto.OverviewResponse
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &body) != nil {
			t.Fatalf("overview failed: %d %s", response.Code, response.Body.String())
		}
		return body
	}
	point := func(body httpdto.OverviewResponse) httpdto.StationMetric {
		t.Helper()
		for _, metric := range body.StationMetrics {
			if metric.StationID == station.ID {
				return metric
			}
		}
		t.Fatal("fixture station missing")
		return httpdto.StationMetric{}
	}
	if pending := point(overview("1h")); pending.Reading != nil ||
		pending.Reason == nil || *pending.Reason != "RECOMPUTATION_PENDING" {
		t.Fatalf("expected pending hour: %+v", pending)
	}

	// The fictionally approved test interval makes half an hour eligible.
	_, err = RecomputeDirtyHours(ctx, store, func(context.Context, domain.DirtyHour) (aggregate.HourlyPolicy, error) {
		return aggregate.HourlyPolicy{
			Version: "fixture-hours-v1", T0: project.T0, MinimumCoverage: 0.5,
			NativeIntervalVerified: true, AllowedIntervals: []time.Duration{30 * time.Minute},
		}, nil
	}, now, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	body := overview("1h")
	derived := point(body).Reading
	if derived == nil || derived.Value == nil || *derived.Value != 25.5 ||
		derived.Quality != domain.QualityValid || derived.SourceKind != domain.SourceDerived ||
		derived.CoverageFraction == nil || *derived.CoverageFraction != 0.5 ||
		derived.PeriodStart == nil || !derived.PeriodStart.Equal(project.T0) ||
		derived.MeasuredAt == nil || !derived.MeasuredAt.Equal(policy.Cutoff) ||
		body.Coverage.T0 == nil || !body.Coverage.T0.Equal(project.T0) || len(body.Readings) != 1 {
		t.Fatalf("unexpected public derived reading: %+v", derived)
	}
	if longer := point(overview("6h")); longer.Reading != nil ||
		longer.Reason == nil || *longer.Reason != "INSUFFICIENT_HISTORY" {
		t.Fatalf("expected pre-T0 window to be unavailable: %+v", longer)
	}
	now = now.Add(30 * time.Minute)
	stale := point(overview("1h")).Reading
	if stale == nil || stale.Quality != domain.QualityStale {
		t.Fatalf("expected freshness to use source time: %+v", stale)
	}

	correction := stored.Reading
	correction.Revision, correction.IngestedAt = 0, time.Time{}
	correction.CollectedAt, correction.ProcessedAt = now, now
	revisedValue := 35.5
	correction.Value = &revisedValue
	correction.PayloadHash = strings.Repeat("a", 64)
	if _, err := store.Upsert(ctx, correction, now); err != nil {
		t.Fatal(err)
	}
	if pending := point(overview("1h")); pending.Reading != nil ||
		pending.Reason == nil || *pending.Reason != "RECOMPUTATION_PENDING" {
		t.Fatalf("corrected hour exposed superseded data: %+v", pending)
	}

	t.Logf(
		"Pipeline result: inserted=%d duplicates=%d rejected=%d dirty=%d",
		report.Inserted,
		report.Duplicates,
		report.Rejected,
		len(dirty),
	)
}
