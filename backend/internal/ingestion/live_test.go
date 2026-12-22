package ingestion

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/adithya1605p/urban_pulse/internal/catalog"
	wire "github.com/adithya1605p/urban_pulse/internal/contracts/ingestion"
)

const testProviderBody = `{
	"meta": {"page": 1},
	"results": [
		{
			"value": 25.50,
			"flagInfo": {
				"hasFlags": false
			},
			"parameter": {
				"id": 1,
				"name": "pm25",
				"units": "ug/m3"
			},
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
		}
	]
}`

func evidenceFixture(
	t *testing.T,
) (
	wire.Batch,
	BatchPolicy,
	*catalog.Snapshot,
	ArchiveRef,
) {

	t.Helper()

	batch, policy := testBatchPolicy(t)

	snapshot, _, candidate := bindingFixture(t)

	candidate.ResponseRef = ptr("response-001")
	candidate.ResultIndex = ptr(json.Number("0"))
	candidate.Coverage = json.RawMessage("null")

	batch.Records = []wire.Candidate{candidate}

	hash := sha256.Sum256([]byte(testProviderBody))

	batch.Responses = []wire.RawResponse{
		{
			ResponseRef:   "response-001",
			LocationID:    json.Number("999999"),
			SensorID:      json.Number("999999"),
			Endpoint:      "measurements",
			WindowStart:   "2026-12-22T03:30:00Z",
			WindowEnd:     "2026-12-22T04:00:00Z",
			Page:          json.Number("1"),
			ReceivedAt:    candidate.CollectedAt,
			HTTPStatus:    ptr(json.Number("200")),
			Body:          ptr(testProviderBody),
			BodyTruncated: false,
			BodySHA256:    ptr(hex.EncodeToString(hash[:])),
		},
	}

	archive := ArchiveRef{
		Bucket:    "fictional-test-bucket",
		ObjectKey: "raw/live/test-batch.json.gz",
	}

	return batch, policy, snapshot, archive
}

func TestConstructLiveReading(t *testing.T) {

	batch, policy, snapshot, archive :=
		evidenceFixture(t)

	liveBatch, err := NewLiveBatch(
		batch,
		policy,
		snapshot,
		archive,
		1024*1024,
	)

	if err != nil {
		t.Fatal(err)
	}

	reading, err := liveBatch.Reading(0)

	if err != nil {
		t.Fatal(err)
	}

	if reading.Value == nil || *reading.Value != 25.5 {
		t.Error("incorrect normalized value")
	}

	if len(reading.ID) != 64 ||
		len(reading.PayloadHash) != 64 {

		t.Error("invalid reading identity or payload hash")
	}

	if reading.Evidence.ResponseRef != "response-001" {
		t.Error("missing source evidence")
	}

	if !reading.IngestedAt.IsZero() ||
		reading.Revision != 0 {

		t.Error("storage attributes must not be assigned yet")
	}
}

func TestLiveReadingEvidenceFailures(t *testing.T) {

	tests := []struct {
		name    string
		modify  func(*wire.Batch)
		wantErr error
	}{
		{
			name: "missing response reference",
			modify: func(batch *wire.Batch) {
				batch.Records[0].ResponseRef = ptr("unknown")
			},
			wantErr: ErrMissingEvidence,
		},
		{
			name: "invalid result index",
			modify: func(batch *wire.Batch) {
				batch.Records[0].ResultIndex =
					ptr(json.Number("99"))
			},
			wantErr: ErrInvalidEvidence,
		},
		{
			name: "invalid raw body hash",
			modify: func(batch *wire.Batch) {
				batch.Responses[0].BodySHA256 =
					ptr(strings.Repeat("0", 64))
			},
			wantErr: ErrEvidenceHashMismatch,
		},
		{
			name: "truncated raw body",
			modify: func(batch *wire.Batch) {
				batch.Responses[0].BodyTruncated = true
			},
			wantErr: ErrMissingEvidence,
		},
		{
			name: "candidate value differs from source",
			modify: func(batch *wire.Batch) {
				batch.Records[0].Value =
					ptr(json.Number("50"))
			},
			wantErr: ErrEvidenceMismatch,
		},
		{
			name: "incorrect source coverage",
			modify: func(batch *wire.Batch) {
				batch.Records[0].Coverage =
					json.RawMessage(`{"percentCoverage":100}`)
			},
			wantErr: ErrEvidenceMismatch,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			batch, policy, snapshot, archive :=
				evidenceFixture(t)

			tt.modify(&batch)

			liveBatch, err := NewLiveBatch(
				batch,
				policy,
				snapshot,
				archive,
				1024*1024,
			)

			if err != nil {
				t.Fatal(err)
			}

			_, err = liveBatch.Reading(0)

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

func TestCanonicalNumber(t *testing.T) {

	values := []json.Number{
		"25.5",
		"25.50",
		"2.55e1",
	}

	expected, err := canonicalNumber(values[0])
	if err != nil {
		t.Fatal(err)
	}

	for _, value := range values {

		result, err := canonicalNumber(value)

		if err != nil || result != expected {
			t.Errorf(
				"unexpected canonical value for %s",
				value,
			)
		}
	}
}

func TestReadingHashDuplicateAndCorrection(t *testing.T) {

	batch, policy, snapshot, archive :=
		evidenceFixture(t)

	firstBatch, err := NewLiveBatch(
		batch,
		policy,
		snapshot,
		archive,
		1024*1024,
	)

	if err != nil {
		t.Fatal(err)
	}

	first, err := firstBatch.Reading(0)
	if err != nil {
		t.Fatal(err)
	}

	batch.BatchID = "another-collection-attempt"

	batch.Records[0].Value = ptr(json.Number("25.50"))

	secondBatch, err := NewLiveBatch(
		batch,
		policy,
		snapshot,
		archive,
		1024*1024,
	)

	if err != nil {
		t.Fatal(err)
	}

	second, err := secondBatch.Reading(0)
	if err != nil {
		t.Fatal(err)
	}

	if first.ID != second.ID ||
		first.PayloadHash != second.PayloadHash {

		t.Error("same observation must retain both hashes")
	}

	correctedBody := strings.Replace(
		testProviderBody,
		"25.50",
		"27.0",
		1,
	)

	hash := sha256.Sum256([]byte(correctedBody))

	batch.Responses[0].Body = ptr(correctedBody)

	batch.Responses[0].BodySHA256 =
		ptr(hex.EncodeToString(hash[:]))

	batch.Records[0].Value = ptr(json.Number("27.0"))

	correctedBatch, err := NewLiveBatch(
		batch,
		policy,
		snapshot,
		archive,
		1024*1024,
	)

	if err != nil {
		t.Fatal(err)
	}

	corrected, err := correctedBatch.Reading(0)
	if err != nil {
		t.Fatal(err)
	}

	if first.ID != corrected.ID {
		t.Error("correction must retain the reading identity")
	}

	if first.PayloadHash == corrected.PayloadHash {
		t.Error("corrected payload must have a different hash")
	}
}
