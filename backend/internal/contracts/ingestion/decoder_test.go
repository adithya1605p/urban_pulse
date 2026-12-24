package ingestion

import (
	"errors"
	"strings"
	"testing"
)

const validLiveBatch = `{
	"schemaVersion": "1.0.0",
	"batchId": "test-batch-001",
	"jobId": "test-job-001",
	"jobType": "SCHEDULED_COLLECT",
	"dataset": "LIVE",
	"t0": "2026-12-22T03:30:00Z",
	"scheduledAt": "2026-12-22T04:00:00Z",
	"startedAt": "2026-12-22T04:00:01Z",
	"collectedAt": "2026-12-22T04:00:05Z",
	"catalogVersion": "test-catalog",
	"responses": [],
	"outcomes": [],
	"records": []
}`

const validDemoBatch = `{
	"schemaVersion": "1.0.0",
	"batchId": "test-demo-batch",
	"jobId": "test-demo-job",
	"jobType": "SIMULATION_REPLAY",
	"dataset": "DEMO",
	"t0": "2026-12-22T03:30:00Z",
	"scheduledAt": "2026-12-22T04:00:00Z",
	"startedAt": "2026-12-22T04:00:01Z",
	"collectedAt": "2026-12-22T04:00:05Z",
	"catalogVersion": "test-catalog",
	"responses": [],
	"outcomes": [],
	"records": [],
	"simulation": {
		"runId": "test-run",
		"scenario": "MISSING",
		"seed": "test-seed",
		"generatorVersion": "test-generator",
		"periodStart": "2026-12-22T03:55:00Z",
		"periodEnd": "2026-12-22T04:00:00Z",
		"intervalSeconds": 60,
		"expectedSampleCount": 0,
		"generationStatus": "GENERATED",
		"requestNotification": false
	}
}`

func testDecoder(t *testing.T) *Decoder {

	t.Helper()

	decoder, err := NewDecoder(1024 * 1024)

	if err != nil {
		t.Fatalf("create decoder: %v", err)
	}

	return decoder
}

func TestDecodeLiveBatch(t *testing.T) {

	decoder := testDecoder(t)

	batch, err := decoder.Decode([]byte(validLiveBatch))
	if err != nil {
		t.Fatalf("unexpected decoding error: %v", err)
	}

	if batch.Dataset != DatasetLive {
		t.Errorf("unexpected dataset: %s", batch.Dataset)
	}

	if batch.SchemaVersion != SchemaVersion {
		t.Errorf("unexpected schema version: %s", batch.SchemaVersion)
	}

	if batch.BatchID != "test-batch-001" {
		t.Errorf("unexpected batch ID: %s", batch.BatchID)
	}
}

func TestDecodeDemoBatch(t *testing.T) {

	decoder := testDecoder(t)

	batch, err := decoder.Decode([]byte(validDemoBatch))
	if err != nil {
		t.Fatalf("unexpected decoding error: %v", err)
	}

	if batch.Dataset != DatasetDemo {
		t.Errorf("unexpected dataset: %s", batch.Dataset)
	}

	if batch.Simulation == nil {
		t.Fatal("simulation manifest is missing")
	}

	if batch.Simulation.RunID != "test-run" {
		t.Error("incorrect simulation run ID")
	}
}

func TestDecodeInvalidBatch(t *testing.T) {

	decoder := testDecoder(t)

	tests := []struct {
		name    string
		raw     string
		wantErr error
	}{
		{
			name: "unsupported schema version",
			raw: strings.Replace(
				validLiveBatch,
				`"1.0.0"`,
				`"2.0.0"`,
				1,
			),
			wantErr: ErrSchemaViolation,
		},
		{
			name: "invalid dataset",
			raw: strings.Replace(
				validLiveBatch,
				`"LIVE"`,
				`"UNKNOWN"`,
				1,
			),
			wantErr: ErrSchemaViolation,
		},
		{
			name: "invalid timestamp",
			raw: strings.Replace(
				validLiveBatch,
				`2026-12-22T03:30:00Z`,
				`not-a-timestampZ`,
				1,
			),
			wantErr: ErrSchemaViolation,
		},
		{
			name: "unknown field",
			raw: strings.Replace(
				validLiveBatch,
				`"records": []`,
				`"records": [], "unexpectedField": true`,
				1,
			),
			wantErr: ErrSchemaViolation,
		},
		{
			name: "demo missing manifest",
			raw: strings.Replace(
				validLiveBatch,
				`"LIVE"`,
				`"DEMO"`,
				1,
			),
			wantErr: ErrSchemaViolation,
		},
		{
			name: "duplicate key",
			raw: strings.Replace(
				validLiveBatch,
				`"dataset": "LIVE"`,
				`"dataset": "LIVE", "dataset": "DEMO"`,
				1,
			),
			wantErr: ErrDuplicateKey,
		},
		{
			name:    "malformed JSON",
			raw:     `{"batchId":`,
			wantErr: ErrMalformedJSON,
		},
		{
			name:    "multiple documents",
			raw:     validLiveBatch + `{}`,
			wantErr: ErrMalformedJSON,
		},
		{
			name: "excessive nesting",
			raw: strings.Repeat("[", 70) +
				"null" +
				strings.Repeat("]", 70),
			wantErr: ErrExcessiveDepth,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			_, err := decoder.Decode([]byte(tt.raw))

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

func TestDecodeOversizedBatch(t *testing.T) {

	decoder, err := NewDecoder(10)
	if err != nil {
		t.Fatal(err)
	}

	_, err = decoder.Decode([]byte(validLiveBatch))

	if !errors.Is(err, ErrBatchTooLarge) {
		t.Errorf("expected ErrBatchTooLarge, got %v", err)
	}
}

func TestDecodeInvalidUTF8(t *testing.T) {

	decoder := testDecoder(t)

	_, err := decoder.Decode([]byte{0xff, 0xfe})

	if !errors.Is(err, ErrMalformedJSON) {
		t.Errorf("expected ErrMalformedJSON, got %v", err)
	}
}
