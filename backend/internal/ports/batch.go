package ports

import (
	"context"
	"errors"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

var (
	ErrInvalidBatchDescriptor = errors.New("invalid batch descriptor")
	ErrBatchClaimLost         = errors.New("batch claim lost")
	ErrInvalidBatchSummary    = errors.New("invalid batch summary")
)

type BatchStage string

const (
	BatchPending        BatchStage = "PENDING"
	BatchProcessing     BatchStage = "PROCESSING"
	BatchReadingsStored BatchStage = "READINGS_STORED"
)

type ClaimStatus string

const (
	ClaimAcquired      ClaimStatus = "ACQUIRED"
	ClaimBusy          ClaimStatus = "BUSY"
	ClaimConflict      ClaimStatus = "CONFLICT"
	ClaimAlreadyStored ClaimStatus = "ALREADY_STORED"
)

type BatchDescriptor struct {
	BatchID        string
	JobID          string
	Dataset        domain.Dataset
	CatalogVersion string
	T0             time.Time

	ContentSHA256    string
	CompressedSHA256 string

	Bucket        string
	ObjectKey     string
	ObjectVersion string
}

type BatchSummary struct {
	Total                int
	Inserted             int
	Duplicates           int
	Revisions            int
	Rejected             int
	Skipped              int
	StaleConflicts       int
	SameReceiptConflicts int
}

type BatchEntry struct {
	Descriptor BatchDescriptor
	Stage      BatchStage

	Attempt    uint64
	LeaseUntil time.Time

	CreatedAt time.Time
	UpdatedAt time.Time

	LastAttemptSummary BatchSummary
}

type BatchClaim struct {
	Status ClaimStatus
	Token  uint64
	Entry  BatchEntry
}

type BatchLedger interface {
	Claim(
		ctx context.Context,
		descriptor BatchDescriptor,
		now time.Time,
		lease time.Duration,
	) (BatchClaim, error)

	MarkReadingsStored(
		ctx context.Context,
		batchID string,
		token uint64,
		summary BatchSummary,
		now time.Time,
	) error

	Release(
		ctx context.Context,
		batchID string,
		token uint64,
		now time.Time,
	) error

	GetBatch(
		ctx context.Context,
		batchID string,
	) (BatchEntry, bool, error)
}
