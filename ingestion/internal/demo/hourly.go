package demo

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/adithya1605p/urban_pulse/ingestion/internal/batch"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/inventory"
)

const Version = "1.0.0"

type Artifact struct {
	Key   string
	Batch batch.Batch
}

// GapHours uses extracted source candidates as evidence of coverage. Final
// observation quality and all LIVE values remain the backend's responsibility.
func GapHours(catalog inventory.Catalog, observed batch.Batch, seed string) *Artifact {
	end := inventory.HourStart(observed.ScheduledAt)
	start := end.Add(-time.Hour)
	if seed == "" || observed.Dataset != "LIVE" || start.Before(catalog.T0) {
		return nil
	}
	id := versionedID("gap-hour", catalog, seed, start)
	b := newHour(catalog, id, "NORMAL", "SIMULATION_REPLAY", seed, start, end, observed.CollectedAt)
	b.Simulation.RunID = modelRunID("local-gap-demo", catalog, seed)
	b.Simulation.Reason = "DEMO_FOR_MISSING_SOURCE_WINDOW"
	for _, sensor := range catalog.Sensors {
		if !sensor.Reference || coversHour(observed.Records, sensor.ID, start, end) {
			continue
		}
		unit, value := example(sensor.Metric, seed, sensor.StationID, start)
		b.Records = append(b.Records, synthetic(b, sensor.StationID, "DEMO:RUN:"+b.Simulation.RunID+":"+sensor.StationID,
			sensor.Metric, unit, value, start, end))
	}
	if len(b.Records) == 0 {
		return nil
	}
	b.Simulation.ExpectedSampleCount = len(b.Records)
	return &Artifact{Key: "raw/simulated/gaps/" + id + "/batch.json.gz", Batch: b}
}

func ScheduledNoise(catalog inventory.Catalog, tick, collectedAt time.Time, seed string) (Artifact, error) {
	if seed == "" || !inventory.HourBoundary(tick) || tick.After(collectedAt) || tick.Add(-time.Hour).Before(catalog.T0) {
		return Artifact{}, errors.New("noise requires a completed IST hour after T0 and a model seed")
	}
	start := tick.UTC().Add(-time.Hour)
	id := versionedID("noise-hour", catalog, seed, start)
	b := newHour(catalog, id, "NORMAL_NOISE", "SCHEDULED_NOISE", seed, start, tick.UTC(), collectedAt)
	b.Simulation.RunID = modelRunID("scheduled-noise", catalog, seed)
	seen := make(map[string]bool)
	for _, sensor := range catalog.Sensors {
		if seen[sensor.StationID] {
			continue
		}
		seen[sensor.StationID] = true
		stationID := "DEMO:NOISE:" + sensor.StationID
		value := noise(seed, stationID, start)
		b.Records = append(b.Records, synthetic(b, sensor.StationID, stationID, "noise", "dBA", value, start, tick.UTC()))
	}
	if len(b.Records) == 0 {
		return Artifact{}, errors.New("noise requires at least one approved station")
	}
	b.Simulation.ExpectedSampleCount = len(b.Records)
	return Artifact{Key: "raw/simulated/noise/" + start.Format("2006/01/02/") + id + ".json.gz", Batch: b}, nil
}

func newHour(catalog inventory.Catalog, id, scenario, jobType, seed string, start, end, collectedAt time.Time) batch.Batch {
	b := batch.New("DEMO", jobType, id, catalog.Version, catalog.T0, end, collectedAt)
	b.BatchID, b.CollectedAt = id, collectedAt.UTC()
	b.Simulation = &batch.Manifest{
		RunID: id, Scenario: scenario, Seed: seed, GeneratorVersion: Version,
		PeriodStart: start, PeriodEnd: end, IntervalSeconds: 3600, GenerationStatus: "GENERATED",
	}
	return b
}

func synthetic(b batch.Batch, target, station, metric, unit string, value float64, start, end time.Time) batch.Candidate {
	number := json.Number(strconv.FormatFloat(value, 'f', 1, 64))
	return batch.Candidate{
		StationID: station, SensorID: "DEMO-SENSOR:" + station + ":" + metric,
		Metric: &metric, Dataset: "DEMO", SourceKind: "SIMULATED", Provider: "SIMULATOR",
		Value: &number, Unit: &unit, PeriodStart: &start, PeriodEnd: &end, MeasuredAt: &end,
		CollectedAt: b.CollectedAt, ScheduledAt: b.ScheduledAt, RunID: b.Simulation.RunID,
		Scenario: b.Simulation.Scenario, Seed: b.Simulation.Seed, GeneratorVersion: Version,
		TargetStationID: &target, Status: "EXTRACTED",
	}
}

func coversHour(records []batch.Candidate, sensor string, start, end time.Time) bool {
	var intervals []batch.Candidate
	for _, row := range records {
		if row.SensorID == sensor && row.Status == "EXTRACTED" && row.PeriodStart != nil && row.PeriodEnd != nil &&
			!row.PeriodStart.Before(start) && !row.PeriodEnd.After(end) {
			intervals = append(intervals, row)
		}
	}
	slices.SortFunc(intervals, func(a, b batch.Candidate) int { return a.PeriodStart.Compare(*b.PeriodStart) })
	coveredUntil := start
	for _, row := range intervals {
		if row.PeriodStart.After(coveredUntil) {
			return false
		}
		if row.PeriodEnd.After(coveredUntil) {
			coveredUntil = *row.PeriodEnd
		}
	}
	return coveredUntil.Equal(end)
}

func versionedID(kind string, catalog inventory.Catalog, seed string, slot time.Time) string {
	return modelRunID(kind, catalog, seed) + "-" + slot.Format("20060102T150405Z")
}

func modelRunID(kind string, catalog inventory.Catalog, seed string) string {
	hash := sha256.Sum256([]byte(Version + "\x00" + catalog.Version + "\x00" + catalog.T0.Format(time.RFC3339) + "\x00" + seed))
	return kind + "-" + hex.EncodeToString(hash[:8])
}

type profile struct {
	unit             string
	baseline, spread float64
}

var profiles = map[string]profile{
	"pm25": {"ug/m3", 32, 13}, "pm10": {"ug/m3", 72, 18}, "co": {"ug/m3", 600, 160},
	"no": {"ug/m3", 11, 6}, "no2": {"ug/m3", 25, 9}, "nox": {"ppb", 32, 10},
	"o3": {"ug/m3", 44, 13}, "so2": {"ug/m3", 11, 5}, "temperature": {"degC", 26, 5},
	"humidity": {"percent", 56, 18}, "wind_speed": {"m/s", 2.8, 2}, "wind_direction": {"deg", 190, 150},
}

func example(metric, seed, station string, hour time.Time) (string, float64) {
	profile := profiles[metric]
	cycle := math.Sin((float64(hour.In(inventory.IST).Hour()) - 7) * math.Pi / 12)
	variation := 0.7*cycle + 0.3*jitter(seed, station, metric, hour)
	return profile.unit, math.Round((profile.baseline+profile.spread*variation)*10) / 10
}

func jitter(seed, station, metric string, hour time.Time) float64 {
	digest := sha256.Sum256([]byte(Version + "\x00" + seed + "\x00" + station + "\x00" + metric + "\x00" + hour.Format(time.RFC3339)))
	return 2*float64(binary.BigEndian.Uint32(digest[:4]))/float64(math.MaxUint32) - 1
}

func noise(seed, station string, hour time.Time) float64 {
	anchors := []struct{ hour, value float64 }{{0, 49}, {5, 48}, {8, 64}, {12, 59}, {18, 67}, {22, 54}, {24, 49}}
	local := hour.In(inventory.IST)
	h := float64(local.Hour())
	baseline := anchors[0].value
	for i := 1; i < len(anchors); i++ {
		before, after := anchors[i-1], anchors[i]
		if h <= after.hour {
			baseline = before.value + (after.value-before.value)*(h-before.hour)/(after.hour-before.hour)
			break
		}
	}
	if local.Weekday() == time.Saturday || local.Weekday() == time.Sunday {
		baseline -= 2
	}
	variation := 2 * (0.6*jitter(seed, station, "noise", hour) + 0.3*jitter(seed, station, "noise", hour.Add(-time.Hour)) +
		0.1*jitter(seed, station, "noise", hour.Add(-2*time.Hour)))
	return math.Round(min(95, max(35, baseline+variation))*10) / 10
}
