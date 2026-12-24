package domain

import (
	"testing"
	"time"
)

func TestDirtyHours(t *testing.T) {

	identity := ReadingIdentity{
		Dataset:  DatasetLive,
		SensorID: "OAQ-SENSOR:999999",
		Metric:   MetricPM25,
		PeriodStart: time.Date(
			2026, 12, 22, 3, 45, 0, 0, time.UTC,
		),
		PeriodEnd: time.Date(
			2026, 12, 22, 4, 45, 0, 0, time.UTC,
		),
	}

	windows, err := DirtyHours(identity, 10)

	if err != nil {
		t.Fatal(err)
	}

	if len(windows) != 2 {
		t.Fatalf("expected two windows, got %d", len(windows))
	}

	if windows[0].HourStart.Format(time.RFC3339) !=
		"2026-12-22T03:30:00Z" {

		t.Error("incorrect first window")
	}

	if windows[1].HourStart.Format(time.RFC3339) !=
		"2026-12-22T04:30:00Z" {

		t.Error("incorrect second window")
	}
}

func TestDirtyHourExactBoundary(t *testing.T) {

	identity := testReadingIdentity()

	windows, err := DirtyHours(identity, 10)

	if err != nil {
		t.Fatal(err)
	}

	if len(windows) != 1 {
		t.Errorf("expected one window, got %d", len(windows))
	}
}

func TestDirtyWindowLimit(t *testing.T) {

	identity := testReadingIdentity()

	identity.PeriodEnd = identity.PeriodStart.Add(
		3 * time.Hour,
	)

	if _, err := DirtyHours(identity, 1); err == nil {
		t.Error("expected dirty-window limit error")
	}
}
