package aggregate

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

type RollingSummary struct {
	Value            *float64
	Reason           string
	CoverageFraction float64
	ValidSampleCount int
	LatestMeasuredAt *time.Time
	PolicyVersion    string
	InputFingerprint string
}

// Rollup combines eligible original coverage represented by consecutive hours.
// Missing hours still contribute to the requested duration.
func Rollup(metric domain.Metric, buckets []domain.HourBucket, expectedHours int, minimumCoverage float64) RollingSummary {
	if expectedHours <= 0 || len(buckets) == 0 {
		return RollingSummary{Reason: "NO_DATA"}
	}
	hash := sha256.New()
	summary := RollingSummary{}
	var covered float64
	var direction domain.DirectionVector
	intervals := make([]interval, 0, len(buckets))
	for _, bucket := range buckets {
		if bucket.Quality != domain.QualityValid || bucket.Value == nil || bucket.LatestMeasuredAt == nil ||
			bucket.CoveredSeconds <= 0 || bucket.CoveredSeconds > 3600 || !finite(*bucket.Value) ||
			!finite(bucket.CoveredSeconds) {
			continue
		}
		if summary.PolicyVersion != "" && summary.PolicyVersion != bucket.PolicyVersion {
			return RollingSummary{Reason: "MIXED_METHOD_VERSIONS"}
		}
		summary.PolicyVersion = bucket.PolicyVersion
		if metric == domain.MetricWindDirection && expectedHours > 1 {
			vector := bucket.Direction
			if vector == nil {
				return RollingSummary{Reason: "DIRECTION_STATISTICS_UNAVAILABLE"}
			}
			if direction.MinimumResultant != 0 && direction.MinimumResultant != vector.MinimumResultant {
				return RollingSummary{Reason: "MIXED_METHOD_VERSIONS"}
			}
			direction.MinimumResultant = vector.MinimumResultant
			direction.X += vector.X * bucket.CoveredSeconds
			direction.Y += vector.Y * bucket.CoveredSeconds
		}
		hash.Write([]byte(bucket.InputFingerprint))
		hash.Write([]byte{0})
		intervals = append(intervals, interval{value: *bucket.Value, seconds: bucket.CoveredSeconds})
		covered += bucket.CoveredSeconds
		summary.ValidSampleCount += bucket.ValidSampleCount
		if summary.LatestMeasuredAt == nil || bucket.LatestMeasuredAt.After(*summary.LatestMeasuredAt) {
			latest := bucket.LatestMeasuredAt.UTC()
			summary.LatestMeasuredAt = &latest
		}
	}
	expectedSeconds := float64(expectedHours) * time.Hour.Seconds()
	summary.CoverageFraction = covered / expectedSeconds
	if covered == 0 || summary.CoverageFraction < minimumCoverage {
		summary.Reason = "INSUFFICIENT_COVERAGE"
		return summary
	}
	var value float64
	var valid bool
	if metric == domain.MetricWindDirection && expectedHours > 1 {
		direction.X /= covered
		direction.Y /= covered
		value, valid = directionAngle(direction)
		if !valid {
			summary.Reason = "AMBIGUOUS_DIRECTION"
			return summary
		}
	} else {
		value, valid = aggregateIntervals(metric, intervals, covered)
	}
	if !valid || !finite(value) {
		summary.Reason = "INVALID_AGGREGATE"
		return summary
	}
	summary.Value = &value
	summary.InputFingerprint = hex.EncodeToString(hash.Sum(nil))
	if covered < expectedSeconds {
		summary.Reason = "PARTIAL_COVERAGE"
	}
	return summary
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
