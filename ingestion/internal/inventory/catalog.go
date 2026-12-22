package inventory

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
)

const maxCatalogBytes = 1024 * 1024

type Catalog struct {
	Version string
	T0      time.Time
	Sensors []Sensor
}

type Sensor struct {
	ID               string `json:"id"`
	StationID        string `json:"stationId"`
	SourceSensorID   int64  `json:"sourceSensorId"`
	ParameterID      int64  `json:"sourceParameterId"`
	ParameterName    string `json:"sourceParameterName"`
	Metric           string `json:"metric"`
	RawUnit          string `json:"rawUnit"`
	Enabled          bool   `json:"enabled"`
	MetadataVerified bool   `json:"metadataVerified"`
	LicenceApproved  bool   `json:"licenceApproved"`

	LocationID int64 `json:"-"`
	Reference  bool  `json:"-"`
}

type station struct {
	ID                string `json:"id"`
	LocationID        int64  `json:"sourceLocationId"`
	Provider          string `json:"provider"`
	Enabled           bool   `json:"enabled"`
	InventoryVerified bool   `json:"inventoryVerified"`
	LicenceApproved   bool   `json:"licenceApproved"`
	References        map[string]struct {
		SensorID string `json:"sensorId"`
	} `json:"references"`
}

func Load(path string) (Catalog, error) {
	file, err := os.Open(path)
	if err != nil {
		return Catalog{}, err
	}
	defer file.Close()
	return Decode(file)
}

func Decode(source io.Reader) (Catalog, error) {
	raw, err := io.ReadAll(io.LimitReader(source, maxCatalogBytes+1))
	if err != nil {
		return Catalog{}, err
	}
	if len(raw) > maxCatalogBytes {
		return Catalog{}, errors.New("catalog exceeds byte limit")
	}
	var input struct {
		Version  string    `json:"catalogVersion"`
		T0       string    `json:"t0"`
		Stations []station `json:"stations"`
		Sensors  []Sensor  `json:"sensors"`
	}
	if err := json.Unmarshal(raw, &input); err != nil {
		return Catalog{}, errors.New("invalid project catalog JSON")
	}
	t0, err := ParseUTC(input.T0)
	if err != nil || !HourBoundary(t0) {
		return Catalog{}, errors.New("catalog T0 must be a UTC Z timestamp on an IST hour boundary")
	}
	if strings.TrimSpace(input.Version) == "" || len(input.Version) > 160 || len(input.Stations) == 0 ||
		len(input.Stations) > 64 || len(input.Sensors) > 1000 {
		return Catalog{}, errors.New("invalid catalog version or inventory size")
	}
	stations := make(map[string]station, len(input.Stations))
	for _, entry := range input.Stations {
		if entry.LocationID <= 0 || entry.ID != fmt.Sprintf("OAQ:%d", entry.LocationID) || entry.Provider != "OpenAQ" ||
			stations[entry.ID].ID != "" || (entry.Enabled && (!entry.InventoryVerified || !entry.LicenceApproved)) {
			return Catalog{}, errors.New("invalid OpenAQ station identity or approval")
		}
		stations[entry.ID] = entry
	}
	catalog := Catalog{Version: input.Version, T0: t0}
	sensors := make(map[string]Sensor, len(input.Sensors))
	for _, sensor := range input.Sensors {
		parent, exists := stations[sensor.StationID]
		if !exists || sensor.SourceSensorID <= 0 || sensor.ID != fmt.Sprintf("OAQ-SENSOR:%d", sensor.SourceSensorID) ||
			sensors[sensor.ID].ID != "" {
			return Catalog{}, errors.New("invalid OpenAQ sensor identity")
		}
		if sensor.Enabled && (!LiveMetric(sensor.Metric) || sensor.ParameterID <= 0 ||
			strings.TrimSpace(sensor.ParameterName) == "" || strings.TrimSpace(sensor.RawUnit) == "") {
			return Catalog{}, fmt.Errorf("invalid enabled sensor %s", sensor.ID)
		}
		sensor.Reference = parent.References[sensor.Metric].SensorID == sensor.ID
		sensor.LocationID = parent.LocationID
		sensors[sensor.ID] = sensor
		if parent.Enabled && sensor.Enabled && sensor.MetadataVerified && sensor.LicenceApproved {
			catalog.Sensors = append(catalog.Sensors, sensor)
		}
	}
	for _, parent := range stations {
		for metric, ref := range parent.References {
			sensor := sensors[ref.SensorID]
			if !parent.Enabled || sensor.StationID != parent.ID || sensor.Metric != metric ||
				!sensor.Enabled || !sensor.MetadataVerified || !sensor.LicenceApproved {
				return Catalog{}, fmt.Errorf("invalid reference for %s/%s", parent.ID, metric)
			}
		}
	}
	slices.SortFunc(catalog.Sensors, func(a, b Sensor) int {
		if order := strings.Compare(a.StationID, b.StationID); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	return catalog, nil
}

func LiveMetric(metric string) bool {
	switch metric {
	case "pm25", "pm10", "co", "no", "no2", "nox", "o3", "so2", "temperature", "humidity", "wind_speed", "wind_direction":
		return true
	default:
		return false
	}
}

var IST = time.FixedZone("IST", 5*3600+30*60)

func ParseUTC(raw string) (time.Time, error) {
	if !strings.HasSuffix(raw, "Z") {
		return time.Time{}, errors.New("expected RFC3339 UTC ending in Z")
	}
	return time.Parse(time.RFC3339Nano, raw)
}

func HalfHourBoundary(value time.Time) bool {
	return !value.IsZero() && value.Equal(value.Truncate(30*time.Minute))
}

func HourBoundary(value time.Time) bool {
	return HalfHourBoundary(value) && value.In(IST).Minute() == 0
}

func HourStart(value time.Time) time.Time {
	local := value.In(IST)
	return time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), 0, 0, 0, IST).UTC()
}
