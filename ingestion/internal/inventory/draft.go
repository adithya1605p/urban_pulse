package inventory

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Draft preserves provider identities without granting permission to collect.
// An unset T0 deliberately fails both project loaders until a review is complete.
type Draft struct {
	Version  string         `json:"catalogVersion"`
	T0       string         `json:"t0"`
	Stations []DraftStation `json:"stations"`
	Sensors  []Sensor       `json:"sensors"`
}

type DraftStation struct {
	station
	Name             string   `json:"name"`
	MappingStatus    string   `json:"mappingStatus"`
	Latitude         *float64 `json:"latitude"`
	Longitude        *float64 `json:"longitude"`
	CoordinateSource string   `json:"coordinateSource"`
}

func NewDraft(id int64, location json.RawMessage, pages []json.RawMessage) (Draft, error) {
	var data struct {
		Results []struct {
			ID          int64
			Name        string
			Coordinates struct{ Latitude, Longitude *float64 }
		}
	}
	if id <= 0 || json.Unmarshal(location, &data) != nil || len(data.Results) != 1 || data.Results[0].ID != id || strings.TrimSpace(data.Results[0].Name) == "" {
		return Draft{}, errors.New("location metadata does not identify the requested station")
	}
	source := data.Results[0]
	entry := DraftStation{
		station: station{ID: fmt.Sprintf("OAQ:%d", id), LocationID: id, Provider: "OpenAQ"},
		Name:    source.Name, MappingStatus: "PENDING",
		Latitude: source.Coordinates.Latitude, Longitude: source.Coordinates.Longitude,
		CoordinateSource: "OPENAQ_PENDING_VERIFICATION",
	}
	draft := Draft{Stations: []DraftStation{entry}, Sensors: []Sensor{}}
	seen := map[int64]bool{}
	for _, page := range pages {
		var sensors struct {
			Results []struct {
				ID        int64
				Parameter struct {
					ID          int64
					Name, Units string
				}
			}
		}
		if json.Unmarshal(page, &sensors) != nil || sensors.Results == nil {
			return Draft{}, errors.New("invalid sensor page for catalog review")
		}
		for _, item := range sensors.Results {
			if item.ID <= 0 || seen[item.ID] {
				return Draft{}, errors.New("missing or duplicate sensor identity in discovery")
			}
			seen[item.ID] = true
			p := item.Parameter
			sensor := Sensor{ID: fmt.Sprintf("OAQ-SENSOR:%d", item.ID), StationID: entry.ID, SourceSensorID: item.ID,
				ParameterID: p.ID, ParameterName: p.Name, RawUnit: p.Units}
			if LiveMetric(p.Name) {
				sensor.Metric = p.Name
			} else if p.Name == "relativehumidity" && p.Units == "%" {
				sensor.Metric = "humidity"
			}
			draft.Sensors = append(draft.Sensors, sensor)
		}
	}
	return draft, nil
}
