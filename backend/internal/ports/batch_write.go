package ports

import (
	"encoding/hex"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

func NextBatchClaim(entry BatchEntry, descriptor BatchDescriptor, now time.Time, lease time.Duration) (BatchClaim, error) {
	if now.IsZero() || lease <= 0 || descriptor.BatchID == "" || descriptor.JobID == "" ||
		descriptor.CatalogVersion == "" || descriptor.Bucket == "" || descriptor.ObjectKey == "" ||
		descriptor.T0.IsZero() || (descriptor.Dataset != domain.DatasetLive && descriptor.Dataset != domain.DatasetDemo) {
		return BatchClaim{}, ErrInvalidBatchDescriptor
	}
	for _, hash := range []string{descriptor.ContentSHA256, descriptor.CompressedSHA256} {
		if len(hash) != 64 {
			return BatchClaim{}, ErrInvalidBatchDescriptor
		}
		if _, err := hex.DecodeString(hash); err != nil {
			return BatchClaim{}, ErrInvalidBatchDescriptor
		}
	}
	a := entry.Descriptor
	now = now.UTC()
	switch {
	case a.BatchID == "":
		entry = BatchEntry{Descriptor: descriptor, CreatedAt: now, UpdatedAt: now}
	case a.BatchID != descriptor.BatchID || a.JobID != descriptor.JobID || a.Dataset != descriptor.Dataset ||
		a.CatalogVersion != descriptor.CatalogVersion || !a.T0.Equal(descriptor.T0) || a.ContentSHA256 != descriptor.ContentSHA256:
		return BatchClaim{Status: ClaimConflict, Entry: entry}, nil
	case entry.Stage == BatchReadingsStored:
		return BatchClaim{Status: ClaimAlreadyStored, Entry: entry}, nil
	case entry.Stage == BatchProcessing && now.Before(entry.LeaseUntil):
		return BatchClaim{Status: ClaimBusy, Entry: entry}, nil
	}
	if now.Before(entry.UpdatedAt) {
		return BatchClaim{}, ErrBatchClaimLost
	}
	if entry.Attempt == ^uint64(0) {
		return BatchClaim{}, ErrSequenceLimit
	}
	entry.Attempt++
	entry.Stage = BatchProcessing
	entry.LeaseUntil, entry.UpdatedAt = now.Add(lease), now
	return BatchClaim{Status: ClaimAcquired, Token: entry.Attempt, Entry: entry}, nil
}

func NextBatchStage(entry BatchEntry, token uint64, summary *BatchSummary, now time.Time) (BatchEntry, error) {
	if summary != nil {
		remaining := summary.Total
		for _, count := range []int{summary.Inserted, summary.Duplicates, summary.Revisions, summary.Rejected,
			summary.Skipped, summary.StaleConflicts, summary.SameReceiptConflicts} {
			if count < 0 || count > remaining {
				return BatchEntry{}, ErrInvalidBatchSummary
			}
			remaining -= count
		}
		if remaining != 0 {
			return BatchEntry{}, ErrInvalidBatchSummary
		}
	}
	if entry.Stage != BatchProcessing || entry.Attempt != token || now.Before(entry.UpdatedAt) ||
		(summary != nil && !now.Before(entry.LeaseUntil)) {
		return BatchEntry{}, ErrBatchClaimLost
	}
	entry.Stage = BatchPending
	if summary != nil {
		entry.Stage, entry.LastAttemptSummary = BatchReadingsStored, *summary
	}
	entry.LeaseUntil, entry.UpdatedAt = time.Time{}, now.UTC()
	return entry, nil
}
