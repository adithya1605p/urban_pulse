package catalog

import (
	"errors"
	"testing"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

func testInventory() (Station, Sensor) {

	station := Station{
		ID:                "OAQ:999999",
		SourceLocationID:  999999,
		Name:              "Fictional test station",
		Provider:          "OpenAQ",
		Enabled:           true,
		InventoryVerified: true,
		LicenceApproved:   true,
		MappingStatus:     MappingPending,
	}

	sensor := Sensor{
		ID:                  "OAQ-SENSOR:999999",
		StationID:           station.ID,
		SourceSensorID:      999999,
		SourceParameterID:   1,
		SourceParameterName: "pm25",
		Metric:              domain.MetricPM25,
		RawUnit:             "ug/m3",
		Enabled:             true,
		MetadataVerified:    true,
		LicenceApproved:     true,
	}

	return station, sensor
}

func TestResolveLive(t *testing.T) {

	station, sensor := testInventory()

	snapshot, err := NewSnapshot(
		"test-catalog",
		[]Station{station},
		[]Sensor{sensor},
	)

	if err != nil {
		t.Fatal(err)
	}

	resolvedStation, resolvedSensor, err :=
		snapshot.ResolveLive(station.ID, sensor.ID)

	if err != nil {
		t.Fatal(err)
	}

	if resolvedStation.ID != station.ID ||
		resolvedSensor.ID != sensor.ID {

		t.Error("incorrect catalog resolution")
	}
}

func TestBlockedStation(t *testing.T) {

	station, sensor := testInventory()

	station.InventoryVerified = false

	snapshot, err := NewSnapshot(
		"test-catalog",
		[]Station{station},
		[]Sensor{sensor},
	)

	if err != nil {
		t.Fatal(err)
	}

	_, _, err = snapshot.ResolveLive(station.ID, sensor.ID)

	if !errors.Is(err, ErrStationBlocked) {
		t.Errorf("expected blocked station, got %v", err)
	}
}

func TestBlockedSensor(t *testing.T) {

	station, sensor := testInventory()

	sensor.MetadataVerified = false

	snapshot, err := NewSnapshot(
		"test-catalog",
		[]Station{station},
		[]Sensor{sensor},
	)

	if err != nil {
		t.Fatal(err)
	}

	_, _, err = snapshot.ResolveLive(station.ID, sensor.ID)

	if !errors.Is(err, ErrSensorBlocked) {
		t.Errorf("expected blocked sensor, got %v", err)
	}
}

func TestDuplicateStation(t *testing.T) {

	station, _ := testInventory()

	_, err := NewSnapshot(
		"test-catalog",
		[]Station{station, station},
		nil,
	)

	if !errors.Is(err, ErrDuplicateID) {
		t.Errorf("expected duplicate ID error, got %v", err)
	}
}

func TestInvalidMapping(t *testing.T) {

	station, _ := testInventory()

	station.MappingStatus = MappingVerified

	_, err := NewSnapshot(
		"test-catalog",
		[]Station{station},
		nil,
	)

	if !errors.Is(err, ErrInvalidCatalog) {
		t.Errorf("expected invalid catalog, got %v", err)
	}
}

func TestHasVerifiedWard(t *testing.T) {
	pending, sensor := testInventory()
	verified := pending
	verified.ID, verified.SourceLocationID = "OAQ:888888", 888888
	verified.MappingStatus, verified.WardID, verified.BoundaryVersion = MappingVerified, "FICTIONAL-WARD-1", "test-boundary-v1"
	snapshot, err := NewSnapshot("test-v1", []Station{pending, verified}, []Sensor{sensor})
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.HasVerifiedWard("FICTIONAL-WARD-1") {
		t.Fatal("verified station ward must be recognized")
	}
	for _, ward := range []string{"", "FICTIONAL-WARD-2"} {
		if snapshot.HasVerifiedWard(ward) {
			t.Fatalf("ward %q must not be verified", ward)
		}
	}
}
