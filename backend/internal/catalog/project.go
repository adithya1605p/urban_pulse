package catalog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/clock"
	wire "github.com/adithya1605p/urban_pulse/internal/contracts/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/domain"
)

const (
	MaxProjectStations = 64
	maxProjectBytes    = 1024 * 1024
)

// Project is a validated, versioned local input for the processor and reader.
type Project struct {
	Snapshot        *Snapshot
	T0              time.Time
	BoundaryVersion string
	Stations        []ProjectStation
}

type ProjectStation struct {
	Station
	Latitude         *float64                    `json:"latitude"`
	Longitude        *float64                    `json:"longitude"`
	CoordinateSource string                      `json:"coordinateSource"`
	References       map[domain.Metric]Reference `json:"references"`
}

type Reference struct {
	SensorID              string      `json:"sensorId"`
	StaleAfterSeconds     int         `json:"staleAfterSeconds"`
	MinimumWindowCoverage float64     `json:"minimumWindowCoverage"`
	Hourly                *HourPolicy `json:"hourly"`
}

type HourPolicy struct {
	Version                  string  `json:"version"`
	AllowedIntervalsSeconds  []int   `json:"allowedIntervalsSeconds"`
	MinimumCoverage          float64 `json:"minimumCoverage"`
	NativeIntervalVerified   bool    `json:"nativeIntervalVerified"`
	ProviderCoverageVerified bool    `json:"providerCoverageVerified"`
	WindDirectionVerified    bool    `json:"windDirectionVerified"`
	MinDirectionResultant    float64 `json:"minDirectionResultant"`
}

type projectDocument struct {
	Version         string           `json:"catalogVersion"`
	T0              string           `json:"t0"`
	BoundaryVersion string           `json:"boundaryVersion"`
	Stations        []ProjectStation `json:"stations"`
	Sensors         []Sensor         `json:"sensors"`
}

// LoadProject validates the supplied input. Approval and provenance come from
// the catalog owner and deployment controller who supply it.
func LoadProject(source io.Reader) (*Project, error) {
	raw, err := io.ReadAll(io.LimitReader(source, maxProjectBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read project catalog: %w", err)
	}
	if _, err := wire.DecodeStrictJSON(raw, maxProjectBytes); err != nil {
		return nil, fmt.Errorf("%w: invalid project JSON", ErrInvalidCatalog)
	}
	var input projectDocument
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidCatalog, err)
	}
	if strings.TrimSpace(input.Version) == "" || len(input.Stations) == 0 || len(input.Stations) > MaxProjectStations {
		return nil, fmt.Errorf("%w: version or station count", ErrInvalidCatalog)
	}
	t0, err := clock.ParseUTC(input.T0)
	if err != nil || t0.IsZero() {
		return nil, fmt.Errorf("%w: t0 must be a UTC timestamp", ErrInvalidCatalog)
	}
	aligned, err := clock.IsISTHourBoundary(t0)
	if err != nil || !aligned {
		return nil, fmt.Errorf("%w: t0 must be an IST hour boundary", ErrInvalidCatalog)
	}
	stations := make([]Station, 0, len(input.Stations))
	for _, station := range input.Stations {
		if err := validateProjectStation(station, input.BoundaryVersion); err != nil {
			return nil, err
		}
		stations = append(stations, station.Station)
	}
	snapshot, err := NewSnapshot(input.Version, stations, input.Sensors)
	if err != nil {
		return nil, fmt.Errorf("validate project snapshot: %w", err)
	}
	for _, station := range input.Stations {
		for metric, reference := range station.References {
			_, sensor, err := snapshot.ResolveLive(station.ID, reference.SensorID)
			if err != nil || sensor.Metric != metric || reference.StaleAfterSeconds < 1 ||
				reference.StaleAfterSeconds > 7*24*60*60 ||
				reference.MinimumWindowCoverage <= 0 || reference.MinimumWindowCoverage > 1 {
				return nil, fmt.Errorf("%w: invalid reference for %s/%s", ErrInvalidCatalog, station.ID, metric)
			}
			if config := reference.Hourly; config != nil && !config.valid(metric) {
				return nil, fmt.Errorf("%w: invalid hourly policy for %s/%s", ErrInvalidCatalog, station.ID, metric)
			}
		}
	}
	return &Project{
		Snapshot: snapshot, T0: t0, BoundaryVersion: input.BoundaryVersion, Stations: input.Stations,
	}, nil
}

func LoadProjectFile(path string) (*Project, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return LoadProject(file)
}

func (p HourPolicy) valid(metric domain.Metric) bool {
	if strings.TrimSpace(p.Version) == "" || p.MinimumCoverage <= 0 || p.MinimumCoverage > 1 ||
		len(p.AllowedIntervalsSeconds) == 0 || (!p.NativeIntervalVerified && !p.ProviderCoverageVerified) {
		return false
	}
	for _, seconds := range p.AllowedIntervalsSeconds {
		if seconds < 1 || seconds > 3600 {
			return false
		}
	}
	return !p.WindDirectionVerified || (metric == domain.MetricWindDirection &&
		p.MinDirectionResultant > 0 && p.MinDirectionResultant <= 1)
}

func validateProjectStation(station ProjectStation, boundaryVersion string) error {
	if strings.TrimSpace(station.Name) == "" ||
		(station.Enabled && (!station.InventoryVerified || !station.LicenceApproved)) {
		return fmt.Errorf("%w: station %s is missing inventory or licence evidence", ErrInvalidCatalog, station.ID)
	}
	if (station.Latitude == nil) != (station.Longitude == nil) ||
		(station.Latitude != nil && (*station.Latitude < -90 || *station.Latitude > 90 ||
			*station.Longitude < -180 || *station.Longitude > 180 || strings.TrimSpace(station.CoordinateSource) == "")) {
		return fmt.Errorf("%w: invalid coordinates for %s", ErrInvalidCatalog, station.ID)
	}
	if station.MappingStatus == MappingVerified || station.MappingStatus == MappingOutside {
		if boundaryVersion == "" || station.BoundaryVersion != boundaryVersion ||
			station.Latitude == nil || !station.InventoryVerified ||
			station.CoordinateSource == "CPCB_REFERENCE_PENDING_VERIFICATION" {
			return fmt.Errorf("%w: mapping evidence for %s", ErrInvalidCatalog, station.ID)
		}
	}
	return nil
}
