package memory

import (
	"context"
	"sync"
	"time"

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
	ctx context.Context, descriptor ports.BatchDescriptor, now time.Time, lease time.Duration,
) (ports.BatchClaim, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return ports.BatchClaim{}, err
	}
	claim, err := ports.NextBatchClaim(l.entries[descriptor.BatchID], descriptor, now, lease)
	if err == nil && claim.Status == ports.ClaimAcquired {
		l.entries[descriptor.BatchID] = claim.Entry
	}
	return claim, err
}

func (l *BatchLedger) MarkReadingsStored(
	ctx context.Context, batchID string, token uint64, summary ports.BatchSummary, now time.Time,
) error {
	return l.updateBatch(ctx, batchID, token, &summary, now)
}

func (l *BatchLedger) Release(ctx context.Context, batchID string, token uint64, now time.Time) error {
	return l.updateBatch(ctx, batchID, token, nil, now)
}

func (l *BatchLedger) updateBatch(ctx context.Context, batchID string, token uint64, summary *ports.BatchSummary, now time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	entry, err := ports.NextBatchStage(l.entries[batchID], token, summary, now)
	if err == nil {
		l.entries[batchID] = entry
	}
	return err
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
