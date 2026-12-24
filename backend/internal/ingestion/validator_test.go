package ingestion

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	wire "github.com/adithya1605p/urban_pulse/internal/contracts/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/domain"
)

func ptr[T any](value T) *T {

	return &value
}

func mustTime(t *testing.T, value string) time.Time {

	t.Helper()

	result, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}

	return result
}

func testBatchPolicy(t *testing.T) (wire.Batch, BatchPolicy) {

	t.Helper()

	batch := wire.Batch{
		SchemaVersion:  wire.SchemaVersion,
		BatchID:        "fictional-batch",
		JobID:          "fictional-job",
		JobType:        wire.JobScheduledCollect,
		Dataset:        wire.DatasetLive,
		T0:             "2026-12-22T03:30:00Z",
		ScheduledAt:    "2026-12-22T04:00:00Z",
		StartedAt:      "2026-12-22T04:00:01Z",
		CollectedAt:    "2026-12-22T04:00:05Z",
		CatalogVersion: "fictional-catalog",
	}

	policy := BatchPolicy{
		ExpectedDataset: domain.DatasetLive,
		T0: mustTime(
			t,
			"2026-12-22T03:30:00Z",
		),
		CatalogVersion: "fictional-catalog",
		Cutoff: mustTime(
			t,
			"2026-12-22T04:00:00Z",
		),
		Now: mustTime(
			t,
			"2026-12-22T04:01:00Z",
		),
	}

	return batch, policy
}

func testCandidate() wire.Candidate {

	return wire.Candidate{
		StationID:       "OAQ:999999",
		SensorID:        "OAQ-SENSOR:999999",
		Metric:          ptr("pm25"),
		Dataset:         wire.DatasetLive,
		SourceKind:      "OBSERVED",
		Provider:        "OpenAQ",
		Value:           ptr(json.Number("25.5")),
		Unit:            ptr("ug/m3"),
		PeriodStart:     ptr("2026-12-22T03:30:00Z"),
		PeriodEnd:       ptr("2026-12-22T04:00:00Z"),
		MeasuredAt:      ptr("2026-12-22T04:00:00Z"),
		CollectedAt:     "2026-12-22T04:00:04Z",
		ScheduledAt:     "2026-12-22T04:00:00Z",
		CandidateStatus: "EXTRACTED",
		Flags:           ptr(false),
	}
}

func TestValidEnvelope(t *testing.T) {

	batch, policy := testBatchPolicy(t)

	if _, err := ValidateEnvelope(batch, policy); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestInvalidEnvelope(t *testing.T) {

	tests := []struct {
		name    string
		modify  func(*wire.Batch)
		wantErr error
	}{
		{
			name: "wrong dataset",
			modify: func(batch *wire.Batch) {
				batch.Dataset = wire.DatasetDemo
			},
			wantErr: ErrDatasetMismatch,
		},
		{
			name: "wrong catalog",
			modify: func(batch *wire.Batch) {
				batch.CatalogVersion = "wrong-version"
			},
			wantErr: ErrCatalogMismatch,
		},
		{
			name: "wrong T0",
			modify: func(batch *wire.Batch) {
				batch.T0 = "2026-12-22T02:30:00Z"
			},
			wantErr: ErrT0Mismatch,
		},
		{
			name: "future collection",
			modify: func(batch *wire.Batch) {
				batch.CollectedAt = "2026-12-22T05:00:00Z"
			},
			wantErr: ErrInvalidTime,
		},
		{
			name: "invalid job type",
			modify: func(batch *wire.Batch) {
				batch.JobType = wire.JobSimulationReplay
			},
			wantErr: ErrInvalidBatch,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			batch, policy := testBatchPolicy(t)

			tt.modify(&batch)

			_, err := ValidateEnvelope(batch, policy)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}
		})
	}
}

func TestValidCandidate(t *testing.T) {

	batch, policy := testBatchPolicy(t)

	envelope, err := ValidateEnvelope(batch, policy)
	if err != nil {
		t.Fatal(err)
	}

	result, err := ValidateCandidate(
		envelope,
		testCandidate(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if result.Metric != domain.MetricPM25 ||
		result.RawValue != 25.5 {

		t.Error("unexpected candidate facts")
	}
}

func TestInvalidCandidate(t *testing.T) {

	batch, policy := testBatchPolicy(t)

	envelope, err := ValidateEnvelope(batch, policy)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		modify  func(*wire.Candidate)
		wantErr error
	}{
		{
			name: "mixed dataset",
			modify: func(c *wire.Candidate) {
				c.Dataset = wire.DatasetDemo
			},
			wantErr: ErrDatasetMismatch,
		},
		{
			name: "invalid provider",
			modify: func(c *wire.Candidate) {
				c.Provider = "SIMULATOR"
			},
			wantErr: ErrInvalidSource,
		},
		{
			name: "flagged measurement",
			modify: func(c *wire.Candidate) {
				c.Flags = ptr(true)
			},
			wantErr: ErrCandidateFlagged,
		},
		{
			name: "missing measurement",
			modify: func(c *wire.Candidate) {
				c.CandidateStatus = "MISSING_VALUE"
			},
			wantErr: ErrCandidateNotExtracted,
		},
		{
			name: "raw AQI",
			modify: func(c *wire.Candidate) {
				c.Metric = ptr("aqi")
			},
			wantErr: ErrInvalidMetric,
		},
		{
			name: "live synthetic noise",
			modify: func(c *wire.Candidate) {
				c.Metric = ptr("noise")
			},
			wantErr: ErrInvalidMetric,
		},
		{
			name: "missing value",
			modify: func(c *wire.Candidate) {
				c.Value = nil
			},
			wantErr: ErrInvalidValue,
		},
		{
			name: "invalid number",
			modify: func(c *wire.Candidate) {
				c.Value = ptr(json.Number("1e9999"))
			},
			wantErr: ErrInvalidValue,
		},
		{
			name: "pre-T0 observation",
			modify: func(c *wire.Candidate) {
				c.PeriodStart = ptr("2026-12-22T03:00:00Z")
			},
			wantErr: ErrInvalidTime,
		},
		{
			name: "reversed interval",
			modify: func(c *wire.Candidate) {
				c.PeriodStart = ptr("2026-12-22T04:01:00Z")
			},
			wantErr: ErrInvalidTime,
		},
		{
			name: "incorrect measuredAt",
			modify: func(c *wire.Candidate) {
				c.MeasuredAt = ptr("2026-12-22T03:45:00Z")
			},
			wantErr: ErrInvalidTime,
		},
		{
			name: "beyond approved cutoff",
			modify: func(c *wire.Candidate) {
				c.PeriodEnd = ptr("2026-12-22T04:00:01Z")
				c.MeasuredAt = ptr("2026-12-22T04:00:01Z")
			},
			wantErr: ErrInvalidTime,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			candidate := testCandidate()

			tt.modify(&candidate)

			_, err := ValidateCandidate(envelope, candidate)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}
		})
	}
}
