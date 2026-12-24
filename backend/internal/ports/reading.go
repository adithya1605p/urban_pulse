package ports

import (
	"context"
	"errors"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

var (
	ErrInvalidReading = errors.New("invalid canonical reading")
	ErrInvalidLimit   = errors.New("invalid repository limit")
	ErrSequenceLimit  = errors.New("repository sequence exhausted")
)

type UpsertStatus string

const (
	UpsertInserted            UpsertStatus = "INSERTED"
	UpsertDuplicate           UpsertStatus = "DUPLICATE"
	UpsertRevision            UpsertStatus = "REVISION"
	UpsertStaleConflict       UpsertStatus = "STALE_CONFLICT"
	UpsertSameReceiptConflict UpsertStatus = "SAME_RECEIPT_CONFLICT"
)

type UpsertResult struct {
	Status     UpsertStatus
	ReadingID  string
	Revision   int64
	DirtyCount int
}

type StoredReading struct {
	Reading         domain.NormalizedReading
	LatestReceiptAt time.Time
}

type DirtyWork struct {
	Window     domain.DirtyHour
	Generation uint64
}

type ReadingWriter interface {
	Upsert(
		ctx context.Context,
		reading domain.NormalizedReading,
		committedAt time.Time,
	) (UpsertResult, error)
}

type ReadingRepository interface {
	ReadingWriter

	Get(
		ctx context.Context,
		readingID string,
	) (StoredReading, bool, error)

	History(
		ctx context.Context,
		readingID string,
	) ([]domain.NormalizedReading, error)

	ListDirty(
		ctx context.Context,
		limit int,
	) ([]DirtyWork, error)

	CompleteDirty(
		ctx context.Context,
		work DirtyWork,
	) (bool, error)
}
