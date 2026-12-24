package aggregate

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/clock"
	"github.com/adithya1605p/urban_pulse/internal/domain"
)

var ErrInvalidHourlyInput = errors.New("invalid hourly aggregation input")

type HourlyPolicy struct {
	Version string
	T0      time.Time

	MinimumCoverage  float64
	AllowedIntervals []time.Duration

	NativeIntervalVerified   bool
	ProviderCoverageVerified bool

	WindDirectionVerified bool
	MinDirectionResultant float64
}

type interval struct {
	value   float64
	start   time.Time
	end     time.Time
	seconds float64
}

func CalculateHour(
	window domain.DirtyHour,
	readings []domain.NormalizedReading,
	policy HourlyPolicy,
	now time.Time,
) (domain.HourBucket, error) {

	window.HourStart = window.HourStart.UTC()

	unit, exists := window.Metric.CanonicalUnit()

	if !exists ||
		!window.Metric.IsRawMetric() ||
		window.SensorID == "" ||
		policy.Version == "" ||
		policy.T0.IsZero() ||
		now.IsZero() ||
		math.IsNaN(policy.MinimumCoverage) ||
		policy.MinimumCoverage <= 0 ||
		policy.MinimumCoverage > 1 ||
		len(policy.AllowedIntervals) == 0 {

		return domain.HourBucket{}, ErrInvalidHourlyInput
	}

	switch window.Dataset {

	case domain.DatasetLive:

		if window.RunID != "" ||
			window.Metric == domain.MetricNoise {

			return domain.HourBucket{}, ErrInvalidHourlyInput
		}

	case domain.DatasetDemo:

		if window.RunID == "" {
			return domain.HourBucket{}, ErrInvalidHourlyInput
		}

	default:
		return domain.HourBucket{}, ErrInvalidHourlyInput
	}

	for _, duration := range policy.AllowedIntervals {

		if duration <= 0 || duration > time.Hour {
			return domain.HourBucket{}, ErrInvalidHourlyInput
		}
	}

	aligned, err := clock.IsISTHourBoundary(
		window.HourStart,
	)

	if err != nil || !aligned {
		return domain.HourBucket{}, ErrInvalidHourlyInput
	}

	t0Aligned, err := clock.IsISTHourBoundary(policy.T0)

	if err != nil ||
		!t0Aligned ||
		window.HourStart.Before(policy.T0) ||
		window.HourEnd().After(now) {

		return domain.HourBucket{}, ErrInvalidHourlyInput
	}

	bucket := domain.HourBucket{
		Window:          window,
		Unit:            unit,
		Quality:         domain.QualityMissing,
		ExpectedSeconds: 3600,
		Partial:         true,
		ComputedAt:      now.UTC(),
		PolicyVersion:   policy.Version,
	}

	ordered := append(
		[]domain.NormalizedReading(nil),
		readings...,
	)

	sort.Slice(ordered, func(i, j int) bool {

		a := ordered[i].Identity
		b := ordered[j].Identity

		if !a.PeriodStart.Equal(b.PeriodStart) {
			return a.PeriodStart.Before(b.PeriodStart)
		}

		if !a.PeriodEnd.Equal(b.PeriodEnd) {
			return a.PeriodEnd.Before(b.PeriodEnd)
		}

		return ordered[i].ID < ordered[j].ID
	})

	fingerprint, err := inputFingerprint(
		window,
		ordered,
		policy.Version,
	)

	if err != nil {
		return domain.HourBucket{}, err
	}

	bucket.InputFingerprint = fingerprint

	if window.Metric == domain.MetricWindDirection {

		if !policy.WindDirectionVerified {

			bucket.Reason = "METHOD_NOT_APPROVED"

			return bucket, nil
		}

		if math.IsNaN(policy.MinDirectionResultant) ||
			policy.MinDirectionResultant <= 0 ||
			policy.MinDirectionResultant > 1 {

			return domain.HourBucket{}, ErrInvalidHourlyInput
		}
	}

	accepted := make([]interval, 0)

	var covered time.Duration
	var previousEnd time.Time
	var latest time.Time

	for _, reading := range ordered {

		identity := reading.Identity

		if identity.Dataset != window.Dataset ||
			identity.RunID != window.RunID ||
			identity.SensorID != window.SensorID ||
			identity.Metric != window.Metric {

			return domain.HourBucket{}, ErrInvalidHourlyInput
		}

		start := identity.PeriodStart
		end := identity.PeriodEnd

		if reading.Quality != domain.QualityValid ||
			reading.Value == nil ||
			reading.Unit != unit ||
			math.IsNaN(*reading.Value) ||
			math.IsInf(*reading.Value, 0) ||
			!start.Before(end) ||
			!reading.MeasuredAt.Equal(end) {

			bucket.ExcludedCount++

			continue
		}

		if start.Before(window.HourStart) ||
			end.After(window.HourEnd()) {

			bucket.ExcludedCount++

			continue
		}

		duration := end.Sub(start)

		if !allowedInterval(
			duration,
			policy.AllowedIntervals,
		) {

			bucket.ExcludedCount++
			bucket.CoverageUnknown = true

			continue
		}

		eligible, unknown := fullCoverage(
			reading.Coverage,
			policy,
		)

		if !eligible {

			bucket.ExcludedCount++

			if unknown {
				bucket.CoverageUnknown = true
			}

			continue
		}

		if !previousEnd.IsZero() &&
			start.Before(previousEnd) {

			bucket.Quality = domain.QualityInvalid
			bucket.Reason = "OVERLAPPING_INTERVALS"
			bucket.CoverageUnknown = true
			bucket.ExcludedCount = len(ordered)

			return bucket, nil
		}

		accepted = append(
			accepted,
			interval{
				value:   *reading.Value,
				start:   start,
				end:     end,
				seconds: duration.Seconds(),
			},
		)

		covered += duration
		previousEnd = end

		if reading.MeasuredAt.After(latest) {
			latest = reading.MeasuredAt
		}
	}

	bucket.CoveredSeconds = covered.Seconds()

	bucket.CoverageFraction =
		bucket.CoveredSeconds / bucket.ExpectedSeconds

	bucket.ValidSampleCount = len(accepted)

	bucket.Partial =
		covered < time.Hour ||
			bucket.ExcludedCount > 0

	if !latest.IsZero() {
		bucket.LatestMeasuredAt = &latest
	}

	if len(accepted) == 0 {

		if bucket.CoverageUnknown {
			bucket.Reason = "COVERAGE_UNKNOWN"
		} else {
			bucket.Reason = "NO_VALID_INTERVALS"
		}

		return bucket, nil
	}

	if bucket.CoverageFraction < policy.MinimumCoverage {

		bucket.Reason = "INSUFFICIENT_COVERAGE"

		return bucket, nil
	}

	var value float64
	var valid bool
	if window.Metric == domain.MetricWindDirection {
		vector := directionVector(accepted, bucket.CoveredSeconds, policy.MinDirectionResultant)
		bucket.Direction = &vector
		value, valid = directionAngle(vector)
	} else {
		value, valid = aggregateIntervals(window.Metric, accepted, bucket.CoveredSeconds)
	}

	if !valid ||
		math.IsNaN(value) ||
		math.IsInf(value, 0) {

		bucket.Quality = domain.QualityInvalid

		if window.Metric == domain.MetricWindDirection {
			bucket.Reason = "AMBIGUOUS_DIRECTION"
		} else {
			bucket.Reason = "INVALID_AGGREGATE"
		}

		return bucket, nil
	}

	bucket.Value = &value
	bucket.Quality = domain.QualityValid

	if bucket.Partial {
		bucket.Reason = "PARTIAL_COVERAGE"
	}

	return bucket, nil
}

func allowedInterval(
	duration time.Duration,
	allowed []time.Duration,
) bool {

	for _, item := range allowed {

		if duration == item {
			return true
		}
	}

	return false
}

func fullCoverage(
	raw json.RawMessage,
	policy HourlyPolicy,
) (eligible bool, unknown bool) {

	trimmed := bytes.TrimSpace(raw)

	if len(trimmed) == 0 ||
		bytes.Equal(trimmed, []byte("null")) {

		return policy.NativeIntervalVerified,
			!policy.NativeIntervalVerified
	}

	if !policy.ProviderCoverageVerified {
		return false, true
	}

	var coverage struct {
		PercentComplete *float64 `json:"percentComplete"`
		PercentCoverage *float64 `json:"percentCoverage"`
	}

	if err := json.Unmarshal(raw, &coverage); err != nil {
		return false, true
	}

	if coverage.PercentComplete == nil ||
		coverage.PercentCoverage == nil {

		return false, true
	}

	return *coverage.PercentComplete == 100 &&
		*coverage.PercentCoverage == 100, false
}

func aggregateIntervals(
	metric domain.Metric,
	intervals []interval,
	totalSeconds float64,
) (float64, bool) {

	switch metric {

	case domain.MetricNoise:

		maximum := intervals[0].value

		for _, item := range intervals {

			if item.value > maximum {
				maximum = item.value
			}
		}

		var energy float64

		for _, item := range intervals {

			weight := item.seconds / totalSeconds

			energy += weight * math.Pow(
				10,
				(item.value-maximum)/10,
			)
		}

		if energy <= 0 {
			return 0, false
		}

		return maximum + 10*math.Log10(energy), true

	default:

		var mean float64

		for _, item := range intervals {

			mean += item.value *
				(item.seconds / totalSeconds)
		}

		return mean, true
	}
}

func directionVector(intervals []interval, totalSeconds, minimum float64) domain.DirectionVector {
	vector := domain.DirectionVector{MinimumResultant: minimum}
	for _, item := range intervals {
		if item.value < 0 || item.value >= 360 {
			return domain.DirectionVector{MinimumResultant: minimum}
		}
		angle := item.value * math.Pi / 180
		weight := item.seconds / totalSeconds
		vector.X += math.Cos(angle) * weight
		vector.Y += math.Sin(angle) * weight
	}
	return vector
}

func directionAngle(vector domain.DirectionVector) (float64, bool) {
	if math.Hypot(vector.X, vector.Y) < vector.MinimumResultant {
		return 0, false
	}
	direction := math.Atan2(vector.Y, vector.X) * 180 / math.Pi
	if direction < 0 {
		direction += 360
	}
	if direction >= 360-1e-9 {
		direction = 0
	}
	return direction, true
}

func inputFingerprint(
	window domain.DirtyHour,
	readings []domain.NormalizedReading,
	policyVersion string,
) (string, error) {

	type input struct {
		ID          string
		Revision    int64
		PayloadHash string
	}

	inputs := make([]input, 0, len(readings))

	for _, reading := range readings {

		inputs = append(
			inputs,
			input{
				ID:          reading.ID,
				Revision:    reading.Revision,
				PayloadHash: reading.PayloadHash,
			},
		)
	}

	document := struct {
		Window        domain.DirtyHour
		PolicyVersion string
		Inputs        []input
	}{
		Window:        window,
		PolicyVersion: policyVersion,
		Inputs:        inputs,
	}

	encoded, err := json.Marshal(document)

	if err != nil {
		return "", err
	}

	hash := sha256.Sum256(encoded)

	return hex.EncodeToString(hash[:]), nil
}
