package ingestion

import (
	"errors"

	"github.com/adithya1605p/urban_pulse/internal/catalog"
	wire "github.com/adithya1605p/urban_pulse/internal/contracts/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/domain"
)

var (
	ErrSourceIdentityMismatch = errors.New("source identity mismatch")

	ErrSensorMetricMismatch = errors.New("sensor metric mismatch")

	ErrSensorUnitMismatch = errors.New("sensor source unit mismatch")
)

type PreparedLiveCandidate struct {
	Station catalog.Station
	Sensor  catalog.Sensor

	Facts CandidateFacts

	NormalizedValue float64
	NormalizedUnit  domain.Unit

	OriginalValue string
	OriginalUnit  string

	Identity  domain.ReadingIdentity
	ReadingID string

	CatalogVersion       string
	NormalizationVersion string
}

func PrepareLiveCandidate(
	snapshot *catalog.Snapshot,
	envelope Envelope,
	candidate wire.Candidate,
) (PreparedLiveCandidate, error) {

	if envelope.dataset != domain.DatasetLive {
		return PreparedLiveCandidate{}, ErrDatasetMismatch
	}

	if snapshot == nil ||
		snapshot.Version() != envelope.catalogVersion {

		return PreparedLiveCandidate{}, ErrCatalogMismatch
	}

	facts, err := ValidateCandidate(
		envelope,
		candidate,
	)

	if err != nil {
		return PreparedLiveCandidate{}, err
	}

	station, sensor, err := snapshot.ResolveLive(
		candidate.StationID,
		candidate.SensorID,
	)

	if err != nil {
		return PreparedLiveCandidate{}, err
	}

	if candidate.SourceLocationID == nil ||
		candidate.SourceSensorID == nil ||
		candidate.SourceParameterID == nil ||
		candidate.SourceParameterName == nil {

		return PreparedLiveCandidate{}, ErrSourceIdentityMismatch
	}

	locationID, err := candidate.SourceLocationID.Int64()
	if err != nil ||
		locationID != station.SourceLocationID {

		return PreparedLiveCandidate{}, ErrSourceIdentityMismatch
	}

	sensorID, err := candidate.SourceSensorID.Int64()
	if err != nil ||
		sensorID != sensor.SourceSensorID {

		return PreparedLiveCandidate{}, ErrSourceIdentityMismatch
	}

	parameterID, err := candidate.SourceParameterID.Int64()
	if err != nil ||
		parameterID != sensor.SourceParameterID ||
		*candidate.SourceParameterName != sensor.SourceParameterName {

		return PreparedLiveCandidate{}, ErrSourceIdentityMismatch
	}

	if facts.Metric != sensor.Metric {
		return PreparedLiveCandidate{}, ErrSensorMetricMismatch
	}

	if facts.RawUnit != sensor.RawUnit {
		return PreparedLiveCandidate{}, ErrSensorUnitMismatch
	}

	value, unit, err := NormalizeValue(
		facts.Metric,
		facts.RawValue,
		facts.RawUnit,
	)

	if err != nil {
		return PreparedLiveCandidate{}, err
	}

	identity := domain.ReadingIdentity{
		Dataset:     domain.DatasetLive,
		SensorID:    sensor.ID,
		Metric:      facts.Metric,
		PeriodStart: facts.PeriodStart,
		PeriodEnd:   facts.PeriodEnd,
	}

	readingID, err := identity.ID()
	if err != nil {
		return PreparedLiveCandidate{}, err
	}

	return PreparedLiveCandidate{
		Station: station,
		Sensor:  sensor,
		Facts:   facts,

		NormalizedValue: value,
		NormalizedUnit:  unit,

		OriginalValue: candidate.Value.String(),
		OriginalUnit:  facts.RawUnit,

		Identity:  identity,
		ReadingID: readingID,

		CatalogVersion:       snapshot.Version(),
		NormalizationVersion: NormalizationVersion,
	}, nil
}
