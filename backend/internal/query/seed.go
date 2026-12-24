package query

import (
	_ "embed"
	"encoding/json"
	"errors"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

// The registry is reference metadata supplied by the project. Its records are
// deliberately kept pending until authenticated provider metadata is imported.
//
//go:embed seed_registry.json
var seedRegistry []byte

type seedDocument struct {
	RegistryVersion string        `json:"registryVersion"`
	Stations        []seedStation `json:"stations"`
}

type seedStation struct {
	StationID     string  `json:"stationId"`
	Name          string  `json:"name"`
	Latitude      float64 `json:"latitude"`
	Longitude     float64 `json:"longitude"`
	MappingStatus string  `json:"mappingStatus"`
	Enabled       bool    `json:"enabled"`
	Status        string  `json:"status"`
}

func SeedStations() ([]Station, error) {
	var document seedDocument
	if err := json.Unmarshal(seedRegistry, &document); err != nil {
		return nil, err
	}
	if document.RegistryVersion == "" || len(document.Stations) == 0 {
		return nil, errors.New("invalid station seed registry")
	}
	result := make([]Station, 0, len(document.Stations))
	for _, seed := range document.Stations {
		if seed.StationID == "" || seed.Name == "" || seed.Latitude == 0 || seed.Longitude == 0 {
			return nil, errors.New("invalid station seed")
		}
		latitude, longitude := seed.Latitude, seed.Longitude
		result = append(result, Station{
			ID: seed.StationID, Name: seed.Name, Provider: "OpenAQ",
			Latitude: &latitude, Longitude: &longitude,
			CoordinateSource: "CPCB_REFERENCE_PENDING_VERIFICATION",
			MappingStatus:    seed.MappingStatus, InventoryStatus: seed.Status,
			Enabled: seed.Enabled,
		})
	}
	return result, nil
}

func NewSeedService(hours ports.HourReader, now func() time.Time) (*Service, error) {
	stations, err := SeedStations()
	if err != nil {
		return nil, err
	}
	return NewService(stations, hours, now)
}

func NewCatalogService(project *catalog.Project, hours ports.HourReader, now func() time.Time) (*Service, error) {
	if project == nil || project.Snapshot == nil || project.T0.IsZero() || hours == nil {
		return nil, errors.New("catalog query requires a validated project and hour reader")
	}
	seeds, err := SeedStations()
	if err != nil {
		return nil, err
	}
	stations := make(map[string]Station, len(seeds))
	for _, seed := range seeds {
		stations[seed.ID] = seed
	}
	for _, entry := range project.Stations {
		station := stations[entry.ID]
		station.ID, station.Name, station.Provider = entry.ID, entry.Name, entry.Provider
		station.Verified = entry.InventoryVerified && entry.LicenceApproved
		station.Enabled = entry.Enabled
		station.InventoryStatus = "PENDING_METADATA"
		if station.Verified {
			station.InventoryStatus = "VERIFIED"
		}
		if entry.Latitude != nil {
			station.Latitude, station.Longitude = entry.Latitude, entry.Longitude
			station.CoordinateSource = entry.CoordinateSource
		}
		station.MappingStatus, station.WardID = string(entry.MappingStatus), entry.WardID
		station.BoundaryVersion = entry.BoundaryVersion
		station.References = entry.References
		stations[station.ID] = station
	}
	all := make([]Station, 0, len(stations))
	for _, station := range stations {
		all = append(all, station)
	}
	service, err := NewService(all, hours, now)
	if err != nil {
		return nil, err
	}
	service.t0, service.boundaryVersion = project.T0, project.BoundaryVersion
	service.seedCount = len(seeds)
	return service, nil
}
