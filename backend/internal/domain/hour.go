package domain

import "time"

// DirectionVector retains the covered-duration mean unit-vector components.
// An angle alone drops the concentration needed for another aggregation.
type DirectionVector struct {
	X, Y             float64
	MinimumResultant float64
}

type HourBucket struct {
	Window DirtyHour

	Value *float64
	Unit  Unit

	Quality Quality
	Reason  string

	CoveredSeconds   float64
	ExpectedSeconds  float64
	CoverageFraction float64

	ValidSampleCount int
	ExcludedCount    int

	Partial         bool
	CoverageUnknown bool
	Direction       *DirectionVector

	LatestMeasuredAt *time.Time
	ComputedAt       time.Time

	PolicyVersion    string
	InputFingerprint string
}
