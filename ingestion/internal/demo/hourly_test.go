package demo

import (
	"strings"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/ingestion/internal/archive"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/batch"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/inventory"
)

func TestGapDemoIsSeparateAndRepeatable(t *testing.T) {
	catalog, err := inventory.Load("../../testdata/catalog.fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	tick := catalog.T0.Add(time.Hour)
	live := batch.New("LIVE", "SCHEDULED_COLLECT", "fixture", catalog.Version, catalog.T0, tick, tick)
	live.CollectedAt = tick.Add(time.Second)
	first := GapHours(catalog, live, "fixture-seed")
	live.CollectedAt = live.CollectedAt.Add(time.Minute)
	again := GapHours(catalog, live, "fixture-seed")
	if first == nil || again == nil || first.Key != again.Key || len(first.Batch.Records) != 1 ||
		!strings.HasPrefix(first.Key, "raw/simulated/gaps/") || first.Batch.Dataset != "DEMO" ||
		first.Batch.Simulation.RequestNotification || len(live.Records) != 0 {
		t.Fatal("automatic gap generation contaminated LIVE or did not create an isolated DEMO")
	}
	demoRow := first.Batch.Records[0]
	if demoRow.Value == nil || *demoRow.Value != *again.Batch.Records[0].Value ||
		demoRow.SourceKind != "SIMULATED" || demoRow.MeasuredAt == nil || !demoRow.MeasuredAt.Equal(tick) {
		t.Fatalf("invalid simulated record: %+v", demoRow)
	}
	if _, err := archive.Encode(first.Batch); err != nil {
		t.Fatal(err)
	}
	live.Records = []batch.Candidate{{
		SensorID: "OAQ-SENSOR:999999", Status: "EXTRACTED", PeriodStart: &catalog.T0, PeriodEnd: &tick,
	}}
	if result := GapHours(catalog, live, "fixture-seed"); result != nil {
		t.Fatal("complete source evidence should not trigger a gap archive")
	}
	noise, err := ScheduledNoise(catalog, tick, live.CollectedAt, "fixture-seed")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := archive.Encode(noise.Batch); err != nil {
		t.Fatal(err)
	}
}
