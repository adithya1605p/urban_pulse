package memory

import (
	"context"

	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

var _ ports.HourlyRepository = (*ReadingStore)(nil)
var _ ports.HourReader = (*ReadingStore)(nil)

func (s *ReadingStore) ReadDirtyHour(
	ctx context.Context,
	work ports.DirtyWork,
	maxReadings int,
) (ports.HourSnapshot, bool, error) {

	if err := ctx.Err(); err != nil {
		return ports.HourSnapshot{}, false, err
	}

	if maxReadings <= 0 {
		return ports.HourSnapshot{}, false, ports.ErrInvalidLimit
	}

	work.Window.HourStart = work.Window.HourStart.UTC()

	s.mu.RLock()
	defer s.mu.RUnlock()

	generation, exists := s.dirty[work.Window]

	if !exists || generation != work.Generation {
		return ports.HourSnapshot{}, false, nil
	}

	readings := make([]domain.NormalizedReading, 0)

	for _, record := range s.readings {

		reading := record.current.Reading
		identity := reading.Identity

		if identity.Dataset != work.Window.Dataset ||
			identity.RunID != work.Window.RunID ||
			identity.SensorID != work.Window.SensorID ||
			identity.Metric != work.Window.Metric {

			continue
		}

		if !identity.PeriodStart.Before(work.Window.HourEnd()) ||
			!identity.PeriodEnd.After(work.Window.HourStart) {

			continue
		}

		if len(readings) >= maxReadings {
			return ports.HourSnapshot{}, false, ports.ErrInvalidLimit
		}

		readings = append(
			readings,
			cloneReading(reading),
		)
	}

	return ports.HourSnapshot{
		Work:     work,
		Readings: readings,
	}, true, nil
}

func (s *ReadingStore) CommitHour(
	ctx context.Context,
	work ports.DirtyWork,
	bucket domain.HourBucket,
) (bool, error) {

	if err := ctx.Err(); err != nil {
		return false, err
	}

	work.Window.HourStart = work.Window.HourStart.UTC()

	bucket.Window.HourStart = bucket.Window.HourStart.UTC()

	if bucket.Window != work.Window ||
		bucket.InputFingerprint == "" ||
		bucket.ComputedAt.Before(work.Window.HourEnd()) {

		return false, ports.ErrInvalidReading
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return false, err
	}

	generation, exists := s.dirty[work.Window]

	if !exists || generation != work.Generation {
		return false, nil
	}

	s.hours[work.Window] = cloneHour(bucket)

	delete(s.dirty, work.Window)

	return true, nil
}

func (s *ReadingStore) GetHour(
	ctx context.Context,
	window domain.DirtyHour,
) (domain.HourBucket, bool, error) {

	if err := ctx.Err(); err != nil {
		return domain.HourBucket{}, false, err
	}

	window.HourStart = window.HourStart.UTC()

	s.mu.RLock()
	defer s.mu.RUnlock()

	bucket, exists := s.hours[window]

	if !exists {
		return domain.HourBucket{}, false, nil
	}

	return cloneHour(bucket), true, nil
}

func (s *ReadingStore) GetHourStatus(
	ctx context.Context,
	window domain.DirtyHour,
) (ports.HourRead, error) {
	if err := ctx.Err(); err != nil {
		return ports.HourRead{}, err
	}

	window.HourStart = window.HourStart.UTC()

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.hourStatus(window), nil
}

func (s *ReadingStore) ReadHours(ctx context.Context, windows []domain.DirtyHour) ([]ports.HourRead, error) {
	if len(windows) > ports.MaxHourReads {
		return nil, ports.ErrInvalidLimit
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	results := make([]ports.HourRead, len(windows))
	for i, window := range windows {
		window.HourStart = window.HourStart.UTC()
		results[i] = s.hourStatus(window)
	}
	return results, nil
}

func (s *ReadingStore) hourStatus(window domain.DirtyHour) ports.HourRead {
	bucket, exists := s.hours[window]
	_, dirty := s.dirty[window]
	if !exists {
		return ports.HourRead{Dirty: dirty}
	}

	return ports.HourRead{Bucket: cloneHour(bucket), Found: true, Dirty: dirty}
}

func cloneHour(
	bucket domain.HourBucket,
) domain.HourBucket {
	if bucket.Direction != nil {
		direction := *bucket.Direction
		bucket.Direction = &direction
	}

	if bucket.Value != nil {

		value := *bucket.Value

		bucket.Value = &value
	}

	if bucket.LatestMeasuredAt != nil {

		latest := *bucket.LatestMeasuredAt

		bucket.LatestMeasuredAt = &latest
	}

	return bucket
}
