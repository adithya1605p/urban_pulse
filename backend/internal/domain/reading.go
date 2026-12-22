package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
)

var ErrInvalidReadingIdentity = errors.New("invalid reading identity")

type ReadingIdentity struct {
	Dataset     Dataset
	RunID       string
	SensorID    string
	Metric      Metric
	PeriodStart time.Time
	PeriodEnd   time.Time
}

func (r ReadingIdentity) ID() (string, error) {

	if r.SensorID == "" ||
		!r.Metric.IsRawMetric() ||
		r.PeriodStart.IsZero() ||
		r.PeriodEnd.IsZero() ||
		!r.PeriodStart.Before(r.PeriodEnd) {

		return "", ErrInvalidReadingIdentity
	}

	switch r.Dataset {

	case DatasetLive:

		if r.RunID != "" {
			return "", ErrInvalidReadingIdentity
		}

	case DatasetDemo:

		if r.RunID == "" {
			return "", ErrInvalidReadingIdentity
		}

	default:
		return "", ErrInvalidReadingIdentity
	}

	canonical := struct {
		Dataset     Dataset `json:"dataset"`
		RunID       string  `json:"runId"`
		SensorID    string  `json:"sensorId"`
		Metric      Metric  `json:"metric"`
		PeriodStart string  `json:"periodStart"`
		PeriodEnd   string  `json:"periodEnd"`
	}{
		Dataset:  r.Dataset,
		RunID:    r.RunID,
		SensorID: r.SensorID,
		Metric:   r.Metric,
		PeriodStart: r.PeriodStart.UTC().Format(
			time.RFC3339Nano,
		),
		PeriodEnd: r.PeriodEnd.UTC().Format(
			time.RFC3339Nano,
		),
	}

	encoded, err := json.Marshal(canonical)
	if err != nil {
		return "", err
	}

	hash := sha256.Sum256(encoded)

	return hex.EncodeToString(hash[:]), nil
}

type RawEvidence struct {
	Bucket        string
	ObjectKey     string
	ObjectVersion string
	BatchID       string
	ResponseRef   string
	ResultIndex   *int64
}

type NormalizedReading struct {
	ID         string
	Identity   ReadingIdentity
	StationID  string
	SourceKind SourceKind
	Provider   string

	SourceLocationID    int64
	SourceSensorID      int64
	SourceParameterID   int64
	SourceParameterName string

	Value         *float64
	Unit          Unit
	OriginalValue string
	OriginalUnit  string

	MeasuredAt  time.Time
	CollectedAt time.Time
	IngestedAt  time.Time
	ProcessedAt time.Time
	RevisedAt   *time.Time

	Quality Quality
	Reason  string

	Flags    *bool
	Coverage json.RawMessage
	Evidence RawEvidence

	CatalogVersion       string
	BoundaryVersion      string
	WardID               string
	NormalizationVersion string

	Scenario         string
	Seed             string
	GeneratorVersion string

	PayloadHash string
	Revision    int64
}
