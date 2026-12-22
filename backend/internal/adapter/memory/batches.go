package memory

import (
	"context"
	"encoding/hex"
	"sync"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

type BatchLedger struct {
	mu      sync.RWMutex
	entries map[string]ports.BatchEntry
}

var _ ports.BatchLedger = (*BatchLedger)(nil)

func NewBatchLedger() *BatchLedger {

	return &BatchLedger{
		entries: make(map[string]ports.BatchEntry),
	}
}

func (l *BatchLedger) Claim(
	ctx context.Context,
	descriptor ports.BatchDescriptor,
	now time.Time,
	lease time.Duration,
) (ports.BatchClaim, error) {

	if err := ctx.Err(); err != nil {
		return ports.BatchClaim{}, err
	}

	if err := validateDescriptor(descriptor); err != nil {
		return ports.BatchClaim{}, err
	}

	if now.IsZero() || lease <= 0 {
		return ports.BatchClaim{}, ports.ErrInvalidBatchDescriptor
	}

	now = now.UTC()

	l.mu.Lock()
	defer l.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return ports.BatchClaim{}, err
	}

	entry, exists := l.entries[descriptor.BatchID]

	if !exists {

		entry = ports.BatchEntry{
			Descriptor: descriptor,
			Stage:      ports.BatchPending,
			CreatedAt:  now,
			UpdatedAt:  now,
		}

	} else {

		if !sameBatch(entry.Descriptor, descriptor) {

			return ports.BatchClaim{
				Status: ports.ClaimConflict,
				Entry:  entry,
			}, nil
		}

		if entry.Stage == ports.BatchReadingsStored {

			return ports.BatchClaim{
				Status: ports.ClaimAlreadyStored,
				Entry:  entry,
			}, nil
		}

		if entry.Stage == ports.BatchProcessing &&
			now.Before(entry.LeaseUntil) {

			return ports.BatchClaim{
				Status: ports.ClaimBusy,
				Entry:  entry,
			}, nil
		}
	}

	if now.Before(entry.UpdatedAt) {
		return ports.BatchClaim{}, ports.ErrBatchClaimLost
	}

	if entry.Attempt == ^uint64(0) {
		return ports.BatchClaim{}, ports.ErrSequenceLimit
	}

	entry.Attempt++
	entry.Stage = ports.BatchProcessing
	entry.LeaseUntil = now.Add(lease)
	entry.UpdatedAt = now

	l.entries[descriptor.BatchID] = entry

	return ports.BatchClaim{
		Status: ports.ClaimAcquired,
		Token:  entry.Attempt,
		Entry:  entry,
	}, nil
}

func (l *BatchLedger) MarkReadingsStored(
	ctx context.Context,
	batchID string,
	token uint64,
	summary ports.BatchSummary,
	now time.Time,
) error {

	if err := ctx.Err(); err != nil {
		return err
	}

	if !validSummary(summary) {
		return ports.ErrInvalidBatchSummary
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	entry, exists := l.entries[batchID]

	if !exists ||
		entry.Stage != ports.BatchProcessing ||
		entry.Attempt != token ||
		!now.Before(entry.LeaseUntil) ||
		now.Before(entry.UpdatedAt) {

		return ports.ErrBatchClaimLost
	}

	entry.Stage = ports.BatchReadingsStored
	entry.LeaseUntil = time.Time{}
	entry.UpdatedAt = now.UTC()
	entry.LastAttemptSummary = summary

	l.entries[batchID] = entry

	return nil
}

func (l *BatchLedger) Release(
	ctx context.Context,
	batchID string,
	token uint64,
	now time.Time,
) error {

	if err := ctx.Err(); err != nil {
		return err
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	entry, exists := l.entries[batchID]

	if !exists ||
		entry.Stage != ports.BatchProcessing ||
		entry.Attempt != token ||
		now.Before(entry.UpdatedAt) {

		return ports.ErrBatchClaimLost
	}

	entry.Stage = ports.BatchPending
	entry.LeaseUntil = time.Time{}
	entry.UpdatedAt = now.UTC()

	l.entries[batchID] = entry

	return nil
}

func (l *BatchLedger) GetBatch(
	ctx context.Context,
	batchID string,
) (ports.BatchEntry, bool, error) {

	if err := ctx.Err(); err != nil {
		return ports.BatchEntry{}, false, err
	}

	l.mu.RLock()
	defer l.mu.RUnlock()

	entry, exists := l.entries[batchID]

	return entry, exists, nil
}

func validateDescriptor(
	descriptor ports.BatchDescriptor,
) error {

	if descriptor.BatchID == "" ||
		descriptor.JobID == "" ||
		descriptor.CatalogVersion == "" ||
		descriptor.Bucket == "" ||
		descriptor.ObjectKey == "" ||
		descriptor.T0.IsZero() {

		return ports.ErrInvalidBatchDescriptor
	}

	if descriptor.Dataset != domain.DatasetLive &&
		descriptor.Dataset != domain.DatasetDemo {

		return ports.ErrInvalidBatchDescriptor
	}

	hashes := []string{
		descriptor.ContentSHA256,
		descriptor.CompressedSHA256,
	}

	for _, hash := range hashes {

		if len(hash) != 64 {
			return ports.ErrInvalidBatchDescriptor
		}

		if _, err := hex.DecodeString(hash); err != nil {
			return ports.ErrInvalidBatchDescriptor
		}
	}

	return nil
}

func sameBatch(
	a ports.BatchDescriptor,
	b ports.BatchDescriptor,
) bool {

	return a.BatchID == b.BatchID &&
		a.JobID == b.JobID &&
		a.Dataset == b.Dataset &&
		a.CatalogVersion == b.CatalogVersion &&
		a.T0.Equal(b.T0) &&
		a.ContentSHA256 == b.ContentSHA256
}

func validSummary(summary ports.BatchSummary) bool {

	remaining := summary.Total

	if remaining < 0 {
		return false
	}

	values := []int{
		summary.Inserted,
		summary.Duplicates,
		summary.Revisions,
		summary.Rejected,
		summary.Skipped,
		summary.StaleConflicts,
		summary.SameReceiptConflicts,
	}

	for _, value := range values {

		if value < 0 || value > remaining {
			return false
		}

		remaining -= value
	}

	return remaining == 0
}
