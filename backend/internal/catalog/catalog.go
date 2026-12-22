package catalog

import (
	"errors"
	"fmt"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

var (
	ErrInvalidCatalog = errors.New("invalid catalog")
	ErrDuplicateID    = errors.New("duplicate catalog identity")
	ErrUnknownStation = errors.New("unknown station")
	ErrUnknownSensor  = errors.New("unknown sensor")
	ErrSensorMismatch = errors.New("sensor belongs to another station")
	ErrStationBlocked = errors.New("station is not approved")
	ErrSensorBlocked  = errors.New("sensor is not approved")
)

type MappingStatus string

const (
	MappingPending   MappingStatus = "PENDING"
	MappingVerified  MappingStatus = "VERIFIED"
	MappingOutside   MappingStatus = "OUTSIDE"
	MappingAmbiguous MappingStatus = "AMBIGUOUS"
)

type Station struct {
	ID                string
	SourceLocationID  int64
	Name              string
	Provider          string
	Enabled           bool
	InventoryVerified bool
	LicenceApproved   bool

	MappingStatus   MappingStatus
	WardID          string
	BoundaryVersion string
}

type Sensor struct {
	ID                  string
	StationID           string
	SourceSensorID      int64
	SourceParameterID   int64
	SourceParameterName string
	Metric              domain.Metric
	RawUnit             string

	Enabled          bool
	MetadataVerified bool
	LicenceApproved  bool
}

type Snapshot struct {
	version  string
	stations map[string]Station
	sensors  map[string]Sensor
}

func NewSnapshot(
	version string,
	stations []Station,
	sensors []Sensor,
) (*Snapshot, error) {

	if version == "" {
		return nil, ErrInvalidCatalog
	}

	snapshot := &Snapshot{
		version:  version,
		stations: make(map[string]Station),
		sensors:  make(map[string]Sensor),
	}

	for _, station := range stations {

		expectedID := fmt.Sprintf(
			"OAQ:%d",
			station.SourceLocationID,
		)

		if station.SourceLocationID <= 0 ||
			station.ID != expectedID ||
			station.Provider != "OpenAQ" {

			return nil, ErrInvalidCatalog
		}

		switch station.MappingStatus {

		case MappingVerified:

			if station.WardID == "" ||
				station.BoundaryVersion == "" {

				return nil, ErrInvalidCatalog
			}

		case MappingPending, MappingOutside, MappingAmbiguous:

			if station.WardID != "" {
				return nil, ErrInvalidCatalog
			}

		default:
			return nil, ErrInvalidCatalog
		}

		if _, exists := snapshot.stations[station.ID]; exists {
			return nil, ErrDuplicateID
		}

		snapshot.stations[station.ID] = station
	}

	for _, sensor := range sensors {

		expectedID := fmt.Sprintf(
			"OAQ-SENSOR:%d",
			sensor.SourceSensorID,
		)

		if sensor.SourceSensorID <= 0 ||
			sensor.ID != expectedID {

			return nil, ErrInvalidCatalog
		}

		if _, exists := snapshot.stations[sensor.StationID]; !exists {
			return nil, ErrUnknownStation
		}

		if sensor.Enabled {

			if sensor.SourceParameterID <= 0 ||
				sensor.SourceParameterName == "" ||
				sensor.RawUnit == "" ||
				!sensor.Metric.IsRawMetric() ||
				sensor.Metric == domain.MetricNoise {

				return nil, ErrInvalidCatalog
			}
		}

		if _, exists := snapshot.sensors[sensor.ID]; exists {
			return nil, ErrDuplicateID
		}

		snapshot.sensors[sensor.ID] = sensor
	}

	return snapshot, nil
}

func (s *Snapshot) Version() string {

	return s.version
}

func (s *Snapshot) ResolveLive(
	stationID string,
	sensorID string,
) (Station, Sensor, error) {

	station, exists := s.stations[stationID]
	if !exists {
		return Station{}, Sensor{}, ErrUnknownStation
	}

	sensor, exists := s.sensors[sensorID]
	if !exists {
		return Station{}, Sensor{}, ErrUnknownSensor
	}

	if sensor.StationID != station.ID {
		return Station{}, Sensor{}, ErrSensorMismatch
	}

	if !station.Enabled ||
		!station.InventoryVerified ||
		!station.LicenceApproved {

		return Station{}, Sensor{}, ErrStationBlocked
	}

	if !sensor.Enabled ||
		!sensor.MetadataVerified ||
		!sensor.LicenceApproved {

		return Station{}, Sensor{}, ErrSensorBlocked
	}

	return station, sensor, nil
}
