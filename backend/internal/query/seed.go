package query

import (
	_ "embed"
	"encoding/json"
	"errors"
	"time"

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
			Enabled: seed.Enabled, Verified: false, Sensors: nil,
		})
	}
	return result, nil
}

func NewSeedService(hours ports.HourlyRepository, now func() time.Time) (*Service, error) {
	stations, err := SeedStations()
	if err != nil {
		return nil, err
	}
	return NewService(stations, hours, now)
}
