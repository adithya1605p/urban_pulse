package memory

import (
	"context"
	"encoding/hex"
	"math"
	"sort"
	"strings"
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

	if err := validateReading(reading, committedAt); err != nil {
		return ports.UpsertResult{}, err
	}

	windows, err := domain.DirtyHours(
		reading.Identity,
		s.maxDirtyWindows,
	)

	if err != nil {
		return ports.UpsertResult{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return ports.UpsertResult{}, err
	}

	committedAt = committedAt.UTC()

	record, exists := s.readings[reading.ID]

	if !exists {

		if s.sequence == ^uint64(0) {
			return ports.UpsertResult{}, ports.ErrSequenceLimit
		}

		stored := cloneReading(reading)

		stored.IngestedAt = committedAt
		stored.Revision = 1

		s.readings[reading.ID] = &readingRecord{
			current: ports.StoredReading{
				Reading:         stored,
				LatestReceiptAt: reading.CollectedAt,
			},
			history: []domain.NormalizedReading{
				cloneReading(stored),
			},
		}

		s.markDirty(windows)

		return ports.UpsertResult{
			Status:     ports.UpsertInserted,
			ReadingID:  reading.ID,
			Revision:   1,
			DirtyCount: len(windows),
		}, nil
	}

	current := record.current.Reading

	result := ports.UpsertResult{
		ReadingID: reading.ID,
		Revision:  current.Revision,
	}

	if reading.PayloadHash == current.PayloadHash {

		if reading.CollectedAt.After(
			record.current.LatestReceiptAt,
		) {

			record.current.LatestReceiptAt =
				reading.CollectedAt
		}

		result.Status = ports.UpsertDuplicate

		return result, nil
	}

	if reading.CollectedAt.Before(
		record.current.LatestReceiptAt,
	) {

		result.Status = ports.UpsertStaleConflict

		return result, nil
	}

	if reading.CollectedAt.Equal(
		record.current.LatestReceiptAt,
	) {

		result.Status = ports.UpsertSameReceiptConflict

		return result, nil
	}

	if committedAt.Before(current.IngestedAt) ||
		(current.RevisedAt != nil &&
			committedAt.Before(*current.RevisedAt)) {

		return ports.UpsertResult{}, ports.ErrInvalidReading
	}

	if s.sequence == ^uint64(0) ||
		current.Revision == math.MaxInt64 {

		return ports.UpsertResult{}, ports.ErrSequenceLimit
	}

	revised := cloneReading(reading)

	revised.IngestedAt = current.IngestedAt
	revised.Revision = current.Revision + 1
	revised.RevisedAt = &committedAt

	record.current = ports.StoredReading{
		Reading:         revised,
		LatestReceiptAt: reading.CollectedAt,
	}

	record.history = append(
		record.history,
		cloneReading(revised),
	)

	s.markDirty(windows)

	return ports.UpsertResult{
		Status:     ports.UpsertRevision,
		ReadingID:  revised.ID,
		Revision:   revised.Revision,
		DirtyCount: len(windows),
	}, nil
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

func validateReading(
	reading domain.NormalizedReading,
	committedAt time.Time,
) error {

	expectedID, err := reading.Identity.ID()

	if err != nil || expectedID != reading.ID {
		return ports.ErrInvalidReading
	}

	if len(reading.PayloadHash) != 64 ||
		strings.ToLower(reading.PayloadHash) != reading.PayloadHash {

		return ports.ErrInvalidReading
	}

	if _, err := hex.DecodeString(reading.PayloadHash); err != nil {
		return ports.ErrInvalidReading
	}

	expectedUnit, exists :=
		reading.Identity.Metric.CanonicalUnit()

	if !exists ||
		reading.Unit != expectedUnit ||
		reading.Value == nil ||
		math.IsNaN(*reading.Value) ||
		math.IsInf(*reading.Value, 0) ||
		reading.Quality != domain.QualityValid {

		return ports.ErrInvalidReading
	}

	if reading.Identity.Dataset == domain.DatasetLive &&
		reading.SourceKind != domain.SourceObserved {

		return ports.ErrInvalidReading
	}

	if reading.Identity.Dataset == domain.DatasetDemo &&
		reading.SourceKind != domain.SourceSimulated {

		return ports.ErrInvalidReading
	}

	if !reading.MeasuredAt.Equal(reading.Identity.PeriodEnd) ||
		reading.CollectedAt.IsZero() ||
		reading.ProcessedAt.IsZero() ||
		committedAt.IsZero() ||
		reading.ProcessedAt.Before(reading.CollectedAt) ||
		committedAt.Before(reading.ProcessedAt) {

		return ports.ErrInvalidReading
	}

	if reading.Revision != 0 ||
		!reading.IngestedAt.IsZero() ||
		reading.RevisedAt != nil {

		return ports.ErrInvalidReading
	}

	return nil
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
