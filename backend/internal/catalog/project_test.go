package catalog

import (
	"strings"
	"testing"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

func TestLoadProject(t *testing.T) {
	input := `{
	  "catalogVersion":"fixture-only",
	  "t0":"2026-12-22T03:30:00Z",
	  "stations":[{
	    "id":"OAQ:999999","sourceLocationId":999999,"name":"Fictional fixture station",
	    "provider":"OpenAQ","mappingStatus":"PENDING",
	    "enabled":true,"inventoryVerified":true,"licenceApproved":true,
	    "references":{"pm25":{"sensorId":"OAQ-SENSOR:999999","staleAfterSeconds":3600,"minimumWindowCoverage":0.75}}
	  }],
	  "sensors":[{
	    "id":"OAQ-SENSOR:999999","stationId":"OAQ:999999","sourceSensorId":999999,
	    "sourceParameterId":1,"sourceParameterName":"pm25","metric":"pm25","rawUnit":"ug/m3",
	    "enabled":true,"metadataVerified":true,"licenceApproved":true
	  }]
	}`
	project, err := LoadProject(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	ref := project.Stations[0].References[domain.MetricPM25]
	if project.Snapshot.Version() != "fixture-only" || ref.SensorID != "OAQ-SENSOR:999999" {
		t.Fatalf("unexpected project: %+v", project)
	}
	for _, change := range []struct{ name, from, to string }{
		{"unaligned T0", "03:30:00Z", "03:15:00Z"},
		{"unverified reference", `"metadataVerified":true`, `"metadataVerified":false`},
		{"wrong reference metric", `"metric":"pm25"`, `"metric":"pm10"`},
		{"unknown reference", `"sensorId":"OAQ-SENSOR:999999"`, `"sensorId":"OAQ-SENSOR:1"`},
		{"invalid coverage", `"minimumWindowCoverage":0.75`, `"minimumWindowCoverage":2`},
		{"unknown property", `"catalogVersion":`, `"ignored":1,"catalogVersion":`},
		{"duplicate key", `"catalogVersion":`, `"catalogVersion":"other","catalogVersion":`},
		{"mapping without version and coordinates", `"mappingStatus":"PENDING"`, `"mappingStatus":"OUTSIDE"`},
	} {
		t.Run(change.name, func(t *testing.T) {
			invalid := strings.Replace(input, change.from, change.to, 1)
			if _, err := LoadProject(strings.NewReader(invalid)); err == nil {
				t.Fatal("accepted invalid project")
			}
		})
	}
}
