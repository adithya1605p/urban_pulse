package aggregate

import (
	"math"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

func TestRollup(t *testing.T) {
	measuredAt := time.Date(2026, 12, 22, 5, 30, 0, 0, time.UTC)
	makeHour := func(value, coveredSeconds float64) domain.HourBucket {
		return domain.HourBucket{
			Value: &value, Quality: domain.QualityValid, CoveredSeconds: coveredSeconds,
			LatestMeasuredAt: &measuredAt, ValidSampleCount: 1, PolicyVersion: "fixture",
		}
	}

	t.Run("missing duration and unequal weights", func(t *testing.T) {
		hours := []domain.HourBucket{makeHour(20, 3600), makeHour(80, 1800)}
		result := Rollup(domain.MetricPM25, hours, 3, 0.5)
		if result.Value == nil || *result.Value != 40 || result.CoverageFraction != 0.5 ||
			result.Reason != "PARTIAL_COVERAGE" || result.ValidSampleCount != 2 {
			t.Fatalf("unexpected weighted result: %+v", result)
		}
		if result := Rollup(domain.MetricPM25, hours, 3, 0.51); result.Value != nil ||
			result.Reason != "INSUFFICIENT_COVERAGE" {
			t.Fatalf("expected an ineligible result: %+v", result)
		}
	})

	t.Run("noise combines acoustic energy", func(t *testing.T) {
		hours := []domain.HourBucket{makeHour(60, 3600), makeHour(70, 3600)}
		result := Rollup(domain.MetricNoise, hours, 2, 1)
		want := 10 * math.Log10((1e6+1e7)/2)
		if result.Value == nil || math.Abs(*result.Value-want) > 1e-9 {
			t.Fatalf("expected %f, got %+v", want, result)
		}
	})

	t.Run("direction preserves resultant strength", func(t *testing.T) {
		hours := []domain.HourBucket{makeHour(0, 3600), makeHour(90, 3600)}
		hours[0].Direction = &domain.DirectionVector{X: 0.5, MinimumResultant: 0.1}
		hours[1].Direction = &domain.DirectionVector{Y: 1, MinimumResultant: 0.1}
		result := Rollup(domain.MetricWindDirection, hours, 2, 1)
		want := math.Atan2(1, 0.5) * 180 / math.Pi
		if result.Value == nil || math.Abs(*result.Value-want) > 1e-9 {
			t.Fatalf("expected %f, got %+v", want, result)
		}
		hours[1].Direction = nil
		if result := Rollup(domain.MetricWindDirection, hours, 2, 1); result.Value != nil ||
			result.Reason != "DIRECTION_STATISTICS_UNAVAILABLE" {
			t.Fatalf("older wind bucket must require recomputation: %+v", result)
		}
	})
}
