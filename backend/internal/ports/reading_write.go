package ports

import (
	"encoding/hex"
	"math"
	"strings"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

func ValidateCanonicalReading(reading domain.NormalizedReading, committedAt time.Time) error {
	expectedID, err := reading.Identity.ID()
	if err != nil || expectedID != reading.ID ||
		len(reading.PayloadHash) != 64 || strings.ToLower(reading.PayloadHash) != reading.PayloadHash {
		return ErrInvalidReading
	}
	if _, err := hex.DecodeString(reading.PayloadHash); err != nil {
		return ErrInvalidReading
	}
	unit, exists := reading.Identity.Metric.CanonicalUnit()
	if !exists || reading.Unit != unit || reading.Value == nil || math.IsNaN(*reading.Value) ||
		math.IsInf(*reading.Value, 0) || reading.Quality != domain.QualityValid {
		return ErrInvalidReading
	}
	if (reading.Identity.Dataset == domain.DatasetLive && reading.SourceKind != domain.SourceObserved) ||
		(reading.Identity.Dataset == domain.DatasetDemo && reading.SourceKind != domain.SourceSimulated) {
		return ErrInvalidReading
	}
	if !reading.MeasuredAt.Equal(reading.Identity.PeriodEnd) || reading.CollectedAt.IsZero() ||
		reading.ProcessedAt.IsZero() || committedAt.IsZero() || reading.ProcessedAt.Before(reading.CollectedAt) ||
		committedAt.Before(reading.ProcessedAt) || reading.Revision != 0 ||
		!reading.IngestedAt.IsZero() || reading.RevisedAt != nil {
		return ErrInvalidReading
	}
	return nil
}

// ReadingUpdate computes the same conditional upsert for process-local and
// durable stores. A nil next value requires no write.
func ReadingUpdate(current *StoredReading, input domain.NormalizedReading, committedAt time.Time) (*StoredReading, UpsertResult, error) {
	committedAt = committedAt.UTC()
	result := UpsertResult{ReadingID: input.ID}
	next := StoredReading{Reading: input, LatestReceiptAt: input.CollectedAt}
	if current == nil {
		next.Reading.IngestedAt = committedAt
		next.Reading.Revision = 1
		result.Revision, result.Status = 1, UpsertInserted
		return &next, result, nil
	}
	result.Revision = current.Reading.Revision
	if input.PayloadHash == current.Reading.PayloadHash {
		result.Status = UpsertDuplicate
		if input.CollectedAt.After(current.LatestReceiptAt) {
			next.Reading = current.Reading
			return &next, result, nil
		}
		return nil, result, nil
	}
	if input.CollectedAt.Before(current.LatestReceiptAt) {
		result.Status = UpsertStaleConflict
		return nil, result, nil
	}
	if input.CollectedAt.Equal(current.LatestReceiptAt) {
		result.Status = UpsertSameReceiptConflict
		return nil, result, nil
	}
	if committedAt.Before(current.Reading.IngestedAt) ||
		(current.Reading.RevisedAt != nil && committedAt.Before(*current.Reading.RevisedAt)) {
		return nil, UpsertResult{}, ErrInvalidReading
	}
	if result.Revision == math.MaxInt64 {
		return nil, UpsertResult{}, ErrSequenceLimit
	}
	next.Reading.IngestedAt = current.Reading.IngestedAt
	next.Reading.RevisedAt = &committedAt
	next.Reading.Revision = result.Revision + 1
	result.Revision, result.Status = next.Reading.Revision, UpsertRevision
	return &next, result, nil
}
