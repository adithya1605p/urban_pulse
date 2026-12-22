package ingestion

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/catalog"
	wire "github.com/adithya1605p/urban_pulse/internal/contracts/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/domain"
)

var ErrInvalidArchive = errors.New("invalid raw archive reference")

type ArchiveRef struct {
	Bucket        string
	ObjectKey     string
	ObjectVersion string
}

type LiveBatch struct {
	batch       wire.Batch
	envelope    Envelope
	snapshot    *catalog.Snapshot
	evidence    *evidenceIndex
	archive     ArchiveRef
	processedAt time.Time
}

func NewLiveBatch(
	batch wire.Batch,
	policy BatchPolicy,
	snapshot *catalog.Snapshot,
	archive ArchiveRef,
	maxBodyBytes int,
) (*LiveBatch, error) {

	if policy.ExpectedDataset != domain.DatasetLive {
		return nil, ErrDatasetMismatch
	}

	if archive.Bucket == "" ||
		!strings.HasPrefix(archive.ObjectKey, "raw/live/") ||
		!strings.HasSuffix(archive.ObjectKey, ".json.gz") {

		return nil, ErrInvalidArchive
	}

	envelope, err := ValidateEnvelope(
		batch,
		policy,
	)

	if err != nil {
		return nil, err
	}

	if snapshot == nil ||
		snapshot.Version() != envelope.catalogVersion {

		return nil, ErrCatalogMismatch
	}

	evidence, err := newEvidenceIndex(
		batch.Responses,
		maxBodyBytes,
	)

	if err != nil {
		return nil, err
	}

	return &LiveBatch{
		batch:       batch,
		envelope:    envelope,
		snapshot:    snapshot,
		evidence:    evidence,
		archive:     archive,
		processedAt: policy.Now.UTC(),
	}, nil
}

func (b *LiveBatch) Len() int {

	return len(b.batch.Records)
}

func (b *LiveBatch) Reading(
	index int,
) (domain.NormalizedReading, error) {

	if index < 0 || index >= len(b.batch.Records) {
		return domain.NormalizedReading{}, ErrInvalidEvidence
	}

	candidate := b.batch.Records[index]

	prepared, err := PrepareLiveCandidate(
		b.snapshot,
		b.envelope,
		candidate,
	)

	if err != nil {
		return domain.NormalizedReading{}, err
	}

	sourceIndex, err := b.evidence.verifyLive(
		prepared,
		candidate,
	)

	if err != nil {
		return domain.NormalizedReading{}, err
	}

	value := prepared.NormalizedValue

	if value == 0 {
		value = 0
	}

	flags := *candidate.Flags

	reading := domain.NormalizedReading{
		ID:         prepared.ReadingID,
		Identity:   prepared.Identity,
		StationID:  prepared.Station.ID,
		SourceKind: domain.SourceObserved,
		Provider:   "OpenAQ",

		SourceLocationID: prepared.Station.SourceLocationID,
		SourceSensorID:   prepared.Sensor.SourceSensorID,

		SourceParameterID: prepared.Sensor.SourceParameterID,

		SourceParameterName: prepared.Sensor.SourceParameterName,

		Value:         &value,
		Unit:          prepared.NormalizedUnit,
		OriginalValue: prepared.OriginalValue,
		OriginalUnit:  prepared.OriginalUnit,

		MeasuredAt:  prepared.Facts.MeasuredAt,
		CollectedAt: prepared.Facts.CollectedAt,
		ProcessedAt: b.processedAt,

		Quality: domain.QualityValid,
		Flags:   &flags,

		Coverage: append(
			json.RawMessage(nil),
			candidate.Coverage...,
		),

		Evidence: domain.RawEvidence{
			Bucket:        b.archive.Bucket,
			ObjectKey:     b.archive.ObjectKey,
			ObjectVersion: b.archive.ObjectVersion,
			BatchID:       b.batch.BatchID,
			ResponseRef:   *candidate.ResponseRef,
			ResultIndex:   &sourceIndex,
		},

		CatalogVersion: prepared.CatalogVersion,

		BoundaryVersion: prepared.Station.BoundaryVersion,

		WardID: prepared.Station.WardID,

		NormalizationVersion: prepared.NormalizationVersion,
	}

	hash, err := payloadHash(
		reading,
		b.evidence.maxBytes,
	)

	if err != nil {
		return domain.NormalizedReading{}, err
	}

	reading.PayloadHash = hash

	return reading, nil
}

func payloadHash(
	reading domain.NormalizedReading,
	maxBytes int,
) (string, error) {

	originalValue, err := canonicalNumber(
		json.Number(reading.OriginalValue),
	)

	if err != nil {
		return "", err
	}

	coverage, err := wire.DecodeStrictJSON(
		reading.Coverage,
		maxBytes,
	)

	if err != nil {
		return "", err
	}

	canonicalCoverage, err := canonicalJSONBytes(coverage)

	if err != nil {
		return "", err
	}

	fingerprint := struct {
		ReadingID            string          `json:"readingId"`
		StationID            string          `json:"stationId"`
		Provider             string          `json:"provider"`
		SourceLocationID     int64           `json:"sourceLocationId"`
		SourceSensorID       int64           `json:"sourceSensorId"`
		SourceParameterID    int64           `json:"sourceParameterId"`
		SourceParameterName  string          `json:"sourceParameterName"`
		OriginalValue        json.Number     `json:"originalValue"`
		OriginalUnit         string          `json:"originalUnit"`
		Value                *float64        `json:"value"`
		Unit                 domain.Unit     `json:"unit"`
		Quality              domain.Quality  `json:"quality"`
		Flags                *bool           `json:"flags"`
		Coverage             json.RawMessage `json:"coverage"`
		NormalizationVersion string          `json:"normalizationVersion"`
	}{
		ReadingID:           reading.ID,
		StationID:           reading.StationID,
		Provider:            reading.Provider,
		SourceLocationID:    reading.SourceLocationID,
		SourceSensorID:      reading.SourceSensorID,
		SourceParameterID:   reading.SourceParameterID,
		SourceParameterName: reading.SourceParameterName,
		OriginalValue:       originalValue,
		OriginalUnit:        reading.OriginalUnit,
		Value:               reading.Value,
		Unit:                reading.Unit,
		Quality:             reading.Quality,
		Flags:               reading.Flags,
		Coverage:            canonicalCoverage,

		NormalizationVersion: reading.NormalizationVersion,
	}

	encoded, err := json.Marshal(fingerprint)

	if err != nil {
		return "", err
	}

	hash := sha256.Sum256(encoded)

	return hex.EncodeToString(hash[:]), nil
}
