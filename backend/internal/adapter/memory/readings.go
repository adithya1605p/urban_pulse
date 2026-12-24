package memory

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

type readingRecord struct {
	current ports.StoredReading
	history []domain.NormalizedReading
}

type ReadingStore struct {
	mu sync.RWMutex

	readings map[string]*readingRecord
	dirty    map[domain.DirtyHour]uint64
	hours    map[domain.DirtyHour]domain.HourBucket

	sequence        uint64
	maxDirtyWindows int
}

var _ ports.ReadingRepository = (*ReadingStore)(nil)

func NewReadingStore(
	maxDirtyWindows int,
) (*ReadingStore, error) {

	if maxDirtyWindows <= 0 {
		return nil, ports.ErrInvalidLimit
	}

	return &ReadingStore{
		readings:        make(map[string]*readingRecord),
		dirty:           make(map[domain.DirtyHour]uint64),
		hours:           make(map[domain.DirtyHour]domain.HourBucket),
		maxDirtyWindows: maxDirtyWindows,
	}, nil
}

func (s *ReadingStore) Upsert(
	ctx context.Context,
	reading domain.NormalizedReading,
	committedAt time.Time,
) (ports.UpsertResult, error) {
	if err := ctx.Err(); err != nil {
		return ports.UpsertResult{}, err
	}
	if err := ports.ValidateCanonicalReading(reading, committedAt); err != nil {
		return ports.UpsertResult{}, err
	}
	windows, err := domain.DirtyHours(reading.Identity, s.maxDirtyWindows)
	if err != nil {
		return ports.UpsertResult{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return ports.UpsertResult{}, err
	}
	record := s.readings[reading.ID]
	var current *ports.StoredReading
	if record != nil {
		current = &record.current
	}
	next, result, err := ports.ReadingUpdate(current, reading, committedAt)
	if err != nil || next == nil {
		return result, err
	}
	if result.Status == ports.UpsertDuplicate {
		record.current.LatestReceiptAt = next.LatestReceiptAt
		return result, nil
	}
	if s.sequence == ^uint64(0) {
		return ports.UpsertResult{}, ports.ErrSequenceLimit
	}
	if record == nil {
		record = &readingRecord{}
		s.readings[reading.ID] = record
	}
	next.Reading = cloneReading(next.Reading)
	record.current = *next
	record.history = append(record.history, cloneReading(next.Reading))
	s.markDirty(windows)
	result.DirtyCount = len(windows)
	return result, nil
}

func (s *ReadingStore) markDirty(
	windows []domain.DirtyHour,
) {

	s.sequence++

	for _, window := range windows {

		s.dirty[window] = s.sequence
	}
}

func (s *ReadingStore) Get(
	ctx context.Context,
	readingID string,
) (ports.StoredReading, bool, error) {

	if err := ctx.Err(); err != nil {
		return ports.StoredReading{}, false, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	record, exists := s.readings[readingID]

	if !exists {
		return ports.StoredReading{}, false, nil
	}

	result := record.current

	result.Reading = cloneReading(result.Reading)

	return result, true, nil
}

func (s *ReadingStore) History(
	ctx context.Context,
	readingID string,
) ([]domain.NormalizedReading, error) {

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	record, exists := s.readings[readingID]

	if !exists {
		return nil, nil
	}

	result := make(
		[]domain.NormalizedReading,
		0,
		len(record.history),
	)

	for _, revision := range record.history {

		result = append(
			result,
			cloneReading(revision),
		)
	}

	return result, nil
}

func (s *ReadingStore) ListDirty(
	ctx context.Context,
	limit int,
) ([]ports.DirtyWork, error) {

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if limit <= 0 || limit > 1000 {
		return nil, ports.ErrInvalidLimit
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]ports.DirtyWork, 0, len(s.dirty))

	for window, generation := range s.dirty {

		result = append(
			result,
			ports.DirtyWork{
				Window:     window,
				Generation: generation,
			},
		)
	}

	sort.Slice(result, func(i, j int) bool {

		a := result[i].Window
		b := result[j].Window

		if !a.HourStart.Equal(b.HourStart) {
			return a.HourStart.Before(b.HourStart)
		}

		if a.Dataset != b.Dataset {
			return a.Dataset < b.Dataset
		}

		if a.RunID != b.RunID {
			return a.RunID < b.RunID
		}

		if a.SensorID != b.SensorID {
			return a.SensorID < b.SensorID
		}

		return a.Metric < b.Metric
	})

	if len(result) > limit {
		result = result[:limit]
	}

	return result, nil
}

func (s *ReadingStore) CompleteDirty(
	ctx context.Context,
	work ports.DirtyWork,
) (bool, error) {

	if err := ctx.Err(); err != nil {
		return false, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return false, err
	}

	work.Window.HourStart = work.Window.HourStart.UTC()

	generation, exists := s.dirty[work.Window]

	if !exists || generation != work.Generation {
		return false, nil
	}

	delete(s.dirty, work.Window)

	return true, nil
}

func cloneReading(
	reading domain.NormalizedReading,
) domain.NormalizedReading {

	if reading.Value != nil {

		value := *reading.Value
		reading.Value = &value
	}

	if reading.Flags != nil {

		flags := *reading.Flags
		reading.Flags = &flags
	}

	if reading.RevisedAt != nil {

		revisedAt := *reading.RevisedAt
		reading.RevisedAt = &revisedAt
	}

	if reading.Evidence.ResultIndex != nil {

		index := *reading.Evidence.ResultIndex
		reading.Evidence.ResultIndex = &index
	}

	reading.Coverage = append(
		[]byte(nil),
		reading.Coverage...,
	)

	return reading
}
