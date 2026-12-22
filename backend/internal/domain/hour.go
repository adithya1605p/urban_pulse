package domain

import "time"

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

	LatestMeasuredAt *time.Time
	ComputedAt       time.Time

	PolicyVersion    string
	InputFingerprint string
}
