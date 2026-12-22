package domain

import (
	"testing"
	"time"
)

func testReadingIdentity() ReadingIdentity {

	return ReadingIdentity{
		Dataset:  DatasetLive,
		SensorID: "OAQ-SENSOR:999999",
		Metric:   MetricPM25,
		PeriodStart: time.Date(
			2026, 12, 22, 3, 30, 0, 0, time.UTC,
		),
		PeriodEnd: time.Date(
			2026, 12, 22, 4, 30, 0, 0, time.UTC,
		),
	}
}

func TestReadingIDDeterministic(t *testing.T) {

	reading := testReadingIdentity()

	first, err := reading.ID()
	if err != nil {
		t.Fatal(err)
	}

	second, err := reading.ID()
	if err != nil {
		t.Fatal(err)
	}

	if first != second {
		t.Error("reading identity is not deterministic")
	}

	if len(first) != 64 {
		t.Error("expected SHA-256 hexadecimal identifier")
	}
}

func TestReadingIDDatasetSeparation(t *testing.T) {

	reading := testReadingIdentity()

	liveID, err := reading.ID()
	if err != nil {
		t.Fatal(err)
	}

	reading.Dataset = DatasetDemo
	reading.RunID = "test-run"

	demoID, err := reading.ID()
	if err != nil {
		t.Fatal(err)
	}

	if liveID == demoID {
		t.Error("LIVE and DEMO reading IDs must differ")
	}
}

func TestReadingIDTimezoneNormalization(t *testing.T) {

	reading := testReadingIdentity()

	first, err := reading.ID()
	if err != nil {
		t.Fatal(err)
	}

	ist := time.FixedZone("IST", 19800)

	reading.PeriodStart = reading.PeriodStart.In(ist)
	reading.PeriodEnd = reading.PeriodEnd.In(ist)

	second, err := reading.ID()
	if err != nil {
		t.Fatal(err)
	}

	if first != second {
		t.Error("equivalent timestamps must produce the same ID")
	}
}

func TestInvalidReadingIdentity(t *testing.T) {

	reading := testReadingIdentity()

	reading.Dataset = DatasetDemo

	if _, err := reading.ID(); err == nil {
		t.Error("DEMO reading requires a run ID")
	}
}
