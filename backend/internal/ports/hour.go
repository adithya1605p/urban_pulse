package ports

import (
	"context"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

type HourSnapshot struct {
	Work     DirtyWork
	Readings []domain.NormalizedReading
}

// HourRead is returned atomically with the dirty-generation state. A caller
// must not serve Bucket as current while Dirty is true.
type HourRead struct {
	Bucket domain.HourBucket
	Found  bool
	Dirty  bool
}

type HourlyRepository interface {
	ListDirty(
		ctx context.Context,
		limit int,
	) ([]DirtyWork, error)

	ReadDirtyHour(
		ctx context.Context,
		work DirtyWork,
		maxReadings int,
	) (HourSnapshot, bool, error)

	CommitHour(
		ctx context.Context,
		work DirtyWork,
		bucket domain.HourBucket,
	) (bool, error)

	GetHour(
		ctx context.Context,
		window domain.DirtyHour,
	) (domain.HourBucket, bool, error)

	GetHourStatus(
		ctx context.Context,
		window domain.DirtyHour,
	) (HourRead, error)
}
