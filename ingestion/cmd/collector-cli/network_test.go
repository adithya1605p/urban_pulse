package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/adithya1605p/urban_pulse/ingestion/internal/inventory"
)

func TestNetworkReviewRequiresAllLocationsAndDistinctSensors(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) string {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	registry := write("seed.json", `{"stationCount":2,"stations":[{"stationId":"OAQ:41","openaqLocationId":41},{"stationId":"OAQ:42","openaqLocationId":42}]}`)
	metadata := func(id, sensor int) {
		write(fmt.Sprintf("metadata/openaq/%d-1.json", id), fmt.Sprintf(`{"locationId":%d,"location":{"results":[{"id":%d,"name":"Fixture"}]},"sensorPages":[{"results":[{"id":%d}]}]}`, id, id, sensor))
	}
	check := func() error {
		return run(t.Context(), []string{"network", "-registry", registry, "-output", root, "-cached"}, io.Discard)
	}
	metadata(41, 1)
	if check() == nil {
		t.Fatal("published incomplete network")
	}
	metadata(42, 1)
	if check() == nil {
		t.Fatal("accepted sensor at two locations")
	}
	metadata(42, 2)
	if err := check(); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "review", "*.draft.json"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	content, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var draft inventory.Draft
	if err := json.Unmarshal(content, &draft); err != nil {
		t.Fatal(err)
	}
	if len(draft.Stations) != 2 || len(draft.Sensors) != 2 || draft.Stations[1].ID != "OAQ:42" || draft.T0 != "" || draft.Sensors[0].Enabled {
		t.Fatal("unexpected review draft")
	}
}
