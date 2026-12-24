package query

import (
	"context"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

func TestSeedRegistryRemainsPending(t *testing.T) {
	stations, err := SeedStations()
	if err != nil {
		t.Fatal(err)
	}
	if len(stations) != 14 {
		t.Fatalf("expected 14 seed stations, got %d", len(stations))
	}
	for _, station := range stations {
		if station.Enabled || station.Verified || station.MappingStatus != "PENDING" || station.InventoryStatus != "PENDING_METADATA" {
			t.Fatalf("seed station was promoted without provider verification: %+v", station)
		}
		if station.CoordinateSource != "CPCB_REFERENCE_PENDING_VERIFICATION" {
			t.Fatalf("unexpected coordinate source: %s", station.CoordinateSource)
		}
	}
}

func TestOverviewHasNoImplicitStationOrObservation(t *testing.T) {
	now := time.Date(2026, 12, 22, 6, 15, 0, 0, time.UTC)
	service, err := NewSeedService(nil, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}

	response, err := service.Overview(context.Background(), domain.DatasetLive, "", domain.MetricAQI, time.Hour, "")
	if err != nil {
		t.Fatal(err)
	}
	if response.Selected != nil {
		t.Fatal("overview selected a station without a stationId")
	}
	if len(response.Stations) != 14 || len(response.StationMetrics) != 14 {
		t.Fatalf("unexpected station projection sizes: %d %d", len(response.Stations), len(response.StationMetrics))
	}
	for _, metric := range response.StationMetrics {
		if metric.Reading != nil || metric.Reason == nil || *metric.Reason != "METADATA_PENDING" {
			t.Fatalf("AQI must stay unavailable without verified stations: %+v", metric)
		}
	}
}

func TestDatasetRunSeparation(t *testing.T) {
	if err := validateDatasetRun(domain.DatasetLive, "run"); err != ErrRunRequired {
		t.Fatalf("LIVE run ID must be rejected, got %v", err)
	}
	if err := validateDatasetRun(domain.DatasetDemo, ""); err != ErrRunRequired {
		t.Fatalf("DEMO run ID must be required, got %v", err)
	}
}

func TestParseUTCRequiresZ(t *testing.T) {
	if _, err := ParseUTC("2026-12-22T04:30:00+05:30"); err != ErrInvalidTimestamp {
		t.Fatalf("offset timestamp must be rejected, got %v", err)
	}
	parsed, err := ParseUTC("2026-12-22T04:30:00Z")
	if err != nil || !parsed.Equal(time.Date(2026, 12, 22, 4, 30, 0, 0, time.UTC)) {
		t.Fatalf("UTC timestamp was not parsed: %v %v", parsed, err)
	}
}
