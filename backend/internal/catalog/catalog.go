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
	ID                string `json:"id"`
	SourceLocationID  int64  `json:"sourceLocationId"`
	Name              string `json:"name"`
	Provider          string `json:"provider"`
	Enabled           bool   `json:"enabled"`
	InventoryVerified bool   `json:"inventoryVerified"`
	LicenceApproved   bool   `json:"licenceApproved"`

	MappingStatus   MappingStatus `json:"mappingStatus"`
	WardID          string        `json:"wardId"`
	BoundaryVersion string        `json:"boundaryVersion"`
}

type Sensor struct {
	ID                  string        `json:"id"`
	StationID           string        `json:"stationId"`
	SourceSensorID      int64         `json:"sourceSensorId"`
	SourceParameterID   int64         `json:"sourceParameterId"`
	SourceParameterName string        `json:"sourceParameterName"`
	Metric              domain.Metric `json:"metric"`
	RawUnit             string        `json:"rawUnit"`

	Enabled          bool `json:"enabled"`
	MetadataVerified bool `json:"metadataVerified"`
	LicenceApproved  bool `json:"licenceApproved"`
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

// HasVerifiedWard reports whether wardID is the verified mapping of at least
// one catalog station. Only such wards may receive a WARD_OPERATOR account;
// pending, outside and ambiguous stations carry no ward.
func (s *Snapshot) HasVerifiedWard(wardID string) bool {
	if wardID == "" {
		return false
	}
	for _, station := range s.stations {
		if station.MappingStatus == MappingVerified && station.WardID == wardID {
			return true
		}
	}
	return false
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
