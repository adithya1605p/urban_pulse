package aggregate

import (
	"math"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

func hourFixture(
	metric domain.Metric,
	dataset domain.Dataset,
) (domain.DirtyHour, HourlyPolicy, time.Time) {

	start := time.Date(
		2026, 12, 22, 3, 30, 0, 0, time.UTC,
	)

	window := domain.DirtyHour{
		Dataset:   dataset,
		SensorID:  "test-sensor",
		Metric:    metric,
		HourStart: start,
	}

	if dataset == domain.DatasetDemo {
		window.RunID = "test-run"
	}

	policy := HourlyPolicy{
		Version:         "test-policy-v1",
		T0:              start,
		MinimumCoverage: 0.75,

		AllowedIntervals: []time.Duration{
			15 * time.Minute,
			30 * time.Minute,
			45 * time.Minute,
			time.Hour,
		},

		NativeIntervalVerified: true,
		WindDirectionVerified:  true,
		MinDirectionResultant:  0.000001,
	}

	return window, policy, start.Add(2 * time.Hour)
}

func hourReading(
	window domain.DirtyHour,
	startOffset time.Duration,
	duration time.Duration,
	value float64,
) domain.NormalizedReading {

	start := window.HourStart.Add(startOffset)
	end := start.Add(duration)

	identity := domain.ReadingIdentity{
		Dataset:     window.Dataset,
		RunID:       window.RunID,
		SensorID:    window.SensorID,
		Metric:      window.Metric,
		PeriodStart: start,
		PeriodEnd:   end,
	}

	id, _ := identity.ID()

	unit, _ := window.Metric.CanonicalUnit()

	return domain.NormalizedReading{
		ID:         id,
		Identity:   identity,
		Value:      &value,
		Unit:       unit,
		Quality:    domain.QualityValid,
		MeasuredAt: end,
		Revision:   1,
	}
}

func TestDurationWeightedHour(t *testing.T) {

	window, policy, now := hourFixture(
		domain.MetricPM25,
		domain.DatasetLive,
	)

	readings := []domain.NormalizedReading{
		hourReading(window, 0, 15*time.Minute, 20),
		hourReading(
			window,
			15*time.Minute,
			45*time.Minute,
			40,
		),
	}

	bucket, err := CalculateHour(
		window, readings, policy, now,
	)

	if err != nil {
		t.Fatal(err)
	}

	if bucket.Value == nil ||
		math.Abs(*bucket.Value-35) > 0.000001 ||
		bucket.CoverageFraction != 1 {

		t.Errorf("unexpected hourly bucket: %+v", bucket)
	}
}

func TestPartialHour(t *testing.T) {

	window, policy, now := hourFixture(
		domain.MetricPM25,
		domain.DatasetLive,
	)

	readings := []domain.NormalizedReading{
		hourReading(window, 0, 45*time.Minute, 30),
	}

	bucket, err := CalculateHour(
		window, readings, policy, now,
	)

	if err != nil {
		t.Fatal(err)
	}

	if bucket.Value == nil ||
		!bucket.Partial ||
		bucket.CoverageFraction != 0.75 {

		t.Errorf("incorrect partial bucket: %+v", bucket)
	}
}

func TestInsufficientCoverage(t *testing.T) {

	window, policy, now := hourFixture(
		domain.MetricPM25,
		domain.DatasetLive,
	)

	bucket, err := CalculateHour(
		window,
		[]domain.NormalizedReading{
			hourReading(window, 0, 15*time.Minute, 30),
		},
		policy,
		now,
	)

	if err != nil {
		t.Fatal(err)
	}

	if bucket.Value != nil ||
		bucket.Reason != "INSUFFICIENT_COVERAGE" {

		t.Errorf("expected insufficient coverage")
	}
}

func TestOverlappingIntervals(t *testing.T) {

	window, policy, now := hourFixture(
		domain.MetricPM25,
		domain.DatasetLive,
	)

	bucket, err := CalculateHour(
		window,
		[]domain.NormalizedReading{
			hourReading(window, 0, 45*time.Minute, 20),
			hourReading(
				window,
				30*time.Minute,
				30*time.Minute,
				40,
			),
		},
		policy,
		now,
	)

	if err != nil {
		t.Fatal(err)
	}

	if bucket.Value != nil ||
		bucket.Reason != "OVERLAPPING_INTERVALS" {

		t.Error("overlapping intervals were not rejected")
	}
}

func TestUnknownCoverage(t *testing.T) {

	window, policy, now := hourFixture(
		domain.MetricPM25,
		domain.DatasetLive,
	)

	policy.NativeIntervalVerified = false

	bucket, err := CalculateHour(
		window,
		[]domain.NormalizedReading{
			hourReading(window, 0, time.Hour, 20),
		},
		policy,
		now,
	)

	if err != nil {
		t.Fatal(err)
	}

	if bucket.Value != nil ||
		!bucket.CoverageUnknown ||
		bucket.Reason != "COVERAGE_UNKNOWN" {

		t.Error("unknown coverage was treated as valid")
	}
}

func TestCircularWindDirection(t *testing.T) {

	window, policy, now := hourFixture(
		domain.MetricWindDirection,
		domain.DatasetLive,
	)

	bucket, err := CalculateHour(
		window,
		[]domain.NormalizedReading{
			hourReading(window, 0, 30*time.Minute, 359),
			hourReading(
				window,
				30*time.Minute,
				30*time.Minute,
				1,
			),
		},
		policy,
		now,
	)

	if err != nil {
		t.Fatal(err)
	}

	if bucket.Value == nil ||
		math.Abs(*bucket.Value) > 0.000001 {

		t.Error("incorrect circular mean")
	}
}

func TestEquivalentNoise(t *testing.T) {

	window, policy, now := hourFixture(
		domain.MetricNoise,
		domain.DatasetDemo,
	)

	bucket, err := CalculateHour(
		window,
		[]domain.NormalizedReading{
			hourReading(window, 0, 30*time.Minute, 60),
			hourReading(
				window,
				30*time.Minute,
				30*time.Minute,
				70,
			),
		},
		policy,
		now,
	)

	if err != nil {
		t.Fatal(err)
	}

	if bucket.Value == nil ||
		math.Abs(*bucket.Value-67.4036269) > 0.00001 {

		t.Error("incorrect equivalent noise calculation")
	}
}
