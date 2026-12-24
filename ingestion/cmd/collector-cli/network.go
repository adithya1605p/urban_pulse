package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/adithya1605p/urban_pulse/ingestion/internal/archive"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/inventory"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/openaq"
)

type registryEntry struct {
	ID         string `json:"stationId"`
	LocationID int64  `json:"openaqLocationId"`
}

func loadRegistry(path string) ([]registryEntry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var seed struct {
		Stations     []registryEntry
		StationCount int
	}
	if json.Unmarshal(raw, &seed) != nil || len(seed.Stations) == 0 || len(seed.Stations) > 64 || seed.StationCount != len(seed.Stations) {
		return nil, errors.New("invalid station seed registry")
	}
	seen := map[int64]bool{}
	for _, entry := range seed.Stations {
		if entry.LocationID <= 0 || seen[entry.LocationID] || entry.ID != fmt.Sprintf("OAQ:%d", entry.LocationID) {
			return nil, errors.New("invalid or duplicate registry location")
		}
		seen[entry.LocationID] = true
	}
	return seed.Stations, nil
}

func cachedMetadata(root string, id int64) (openaq.LocationMetadata, string, error) {
	var metadata openaq.LocationMetadata
	files, err := filepath.Glob(filepath.Join(root, "metadata", "openaq", fmt.Sprintf("%d-*.json", id)))
	if err != nil || len(files) == 0 {
		return metadata, "", fmt.Errorf("no saved metadata for OAQ:%d", id)
	}
	latest := files[len(files)-1]
	raw, err := os.ReadFile(latest)
	if err != nil {
		return metadata, "", err
	}
	if json.Unmarshal(raw, &metadata) != nil || metadata.LocationID != id || len(metadata.SensorPages) == 0 {
		return metadata, "", fmt.Errorf("invalid saved metadata for OAQ:%d", id)
	}
	return metadata, filepath.Base(latest), nil
}

func network(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("network", flag.ContinueOnError)
	registry := flags.String("registry", "", "Hyderabad seed registry JSON")
	root := flags.String("output", "out", "metadata and review directory")
	cached := flags.Bool("cached", false, "use latest saved metadata per station without provider requests")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *registry == "" || *root == "" {
		return errors.New("network requires -registry and an output directory")
	}
	stations, err := loadRegistry(*registry)
	if err != nil {
		return err
	}
	var client *openaq.Client
	if !*cached {
		client, err = openaq.New(os.Getenv("OPENAQ_API_KEY"))
		if err != nil {
			return err
		}
	}
	var draft inventory.Draft
	seen := map[int64]bool{}
	evidence := map[string]string{}
	for i, st := range stations {
		var meta openaq.LocationMetadata
		var name string
		if *cached {
			meta, name, err = cachedMetadata(*root, st.LocationID)
		} else {
			if i > 0 {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(2 * time.Second):
				}
			}
			meta, err = client.Discover(ctx, st.LocationID)
			if err == nil {
				name = fmt.Sprintf("%d-%s.json", st.LocationID, time.Now().UTC().Format("20060102T150405.000000000Z"))
				_, err = saveReview(*root, "metadata/openaq/"+name, meta)
			}
		}
		if err != nil {
			return fmt.Errorf("%s: %w", st.ID, err)
		}
		item, err := inventory.NewDraft(st.LocationID, meta.Location, meta.SensorPages)
		if err != nil {
			return fmt.Errorf("%s: %w", st.ID, err)
		}
		for _, sensor := range item.Sensors {
			if seen[sensor.SourceSensorID] {
				return fmt.Errorf("sensor %s appears at multiple locations", sensor.ID)
			}
			seen[sensor.SourceSensorID] = true
		}
		draft.Stations = append(draft.Stations, item.Stations...)
		draft.Sensors = append(draft.Sensors, item.Sensors...)
		evidence[st.ID] = name
		fmt.Fprintf(out, "%s  %d sensors\n", st.ID, len(item.Sensors))
	}
	base := "review/hyderabad-" + time.Now().UTC().Format("20060102T150405.000000000Z")
	if _, err := saveReview(*root, base+".evidence.json", evidence); err != nil {
		return err
	}
	path, err := saveReview(*root, base+".draft.json", draft)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Hyderabad review draft at %s\n%d stations, %d sensors. All disabled pending review.\n", path, len(draft.Stations), len(draft.Sensors))
	return err
}

func saveReview(root, name string, value any) (string, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return "", err
	}
	path, created, err := archive.Write(root, name, data)
	if err != nil {
		return "", err
	}
	if !created {
		return "", errors.New("review file already exists")
	}
	return path, nil
}
