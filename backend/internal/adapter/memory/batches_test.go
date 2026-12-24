package memory

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

func testDescriptor() ports.BatchDescriptor {

	return ports.BatchDescriptor{
		BatchID:        "test-batch",
		JobID:          "test-job",
		Dataset:        domain.DatasetLive,
		CatalogVersion: "test-catalog",
		T0: time.Date(
			2026, 12, 22, 3, 30, 0, 0, time.UTC,
		),
		ContentSHA256:    strings.Repeat("a", 64),
		CompressedSHA256: strings.Repeat("b", 64),
		Bucket:           "fictional-bucket",
		ObjectKey:        "raw/live/test.json.gz",
	}
}

func TestBatchReplay(t *testing.T) {

	ctx := context.Background()

	ledger := NewBatchLedger()

	descriptor := testDescriptor()

	now := time.Date(
		2026, 12, 22, 5, 0, 0, 0, time.UTC,
	)

	claim, err := ledger.Claim(
		ctx,
		descriptor,
		now,
		time.Minute,
	)

	if err != nil || claim.Status != ports.ClaimAcquired {
		t.Fatal("failed to acquire claim")
	}

	err = ledger.MarkReadingsStored(
		ctx,
		descriptor.BatchID,
		claim.Token,
		ports.BatchSummary{
			Total:    2,
			Inserted: 1,
			Rejected: 1,
		},
		now.Add(time.Second),
	)

	if err != nil {
		t.Fatal(err)
	}

	replay, err := ledger.Claim(
		ctx,
		descriptor,
		now.Add(2*time.Second),
		time.Minute,
	)

	if err != nil ||
		replay.Status != ports.ClaimAlreadyStored {

		t.Fatal("processed batch was not recognized")
	}
}

func TestBatchContentConflict(t *testing.T) {

	ctx := context.Background()
	ledger := NewBatchLedger()

	descriptor := testDescriptor()
	now := time.Now().UTC()

	first, err := ledger.Claim(
		ctx,
		descriptor,
		now,
		time.Minute,
	)

	if err != nil || first.Status != ports.ClaimAcquired {
		t.Fatal("failed to acquire first claim")
	}

	descriptor.ContentSHA256 = strings.Repeat("c", 64)

	conflict, err := ledger.Claim(
		ctx,
		descriptor,
		now,
		time.Minute,
	)

	if err != nil || conflict.Status != ports.ClaimConflict {
		t.Fatal("conflicting content was not rejected")
	}
}

func TestBatchClaimExpiration(t *testing.T) {

	ctx := context.Background()
	ledger := NewBatchLedger()

	descriptor := testDescriptor()
	now := time.Now().UTC()

	first, err := ledger.Claim(
		ctx,
		descriptor,
		now,
		time.Minute,
	)

	if err != nil {
		t.Fatal(err)
	}

	busy, err := ledger.Claim(
		ctx,
		descriptor,
		now.Add(time.Second),
		time.Minute,
	)

	if err != nil || busy.Status != ports.ClaimBusy {
		t.Fatal("expected a busy batch")
	}

	second, err := ledger.Claim(
		ctx,
		descriptor,
		now.Add(2*time.Minute),
		time.Minute,
	)

	if err != nil ||
		second.Status != ports.ClaimAcquired ||
		second.Token == first.Token {

		t.Fatal("failed to reclaim expired batch")
	}

	err = ledger.MarkReadingsStored(
		ctx,
		descriptor.BatchID,
		first.Token,
		ports.BatchSummary{},
		now.Add(2*time.Minute),
	)

	if !errors.Is(err, ports.ErrBatchClaimLost) {
		t.Error("expired worker must not complete newer claim")
	}
}

func TestBatchRelease(t *testing.T) {

	ctx := context.Background()
	ledger := NewBatchLedger()

	descriptor := testDescriptor()
	now := time.Now().UTC()

	first, err := ledger.Claim(
		ctx,
		descriptor,
		now,
		time.Minute,
	)

	if err != nil {
		t.Fatal(err)
	}

	err = ledger.Release(
		ctx,
		descriptor.BatchID,
		first.Token,
		now.Add(time.Second),
	)

	if err != nil {
		t.Fatal(err)
	}

	second, err := ledger.Claim(
		ctx,
		descriptor,
		now.Add(2*time.Second),
		time.Minute,
	)

	if err != nil ||
		second.Status != ports.ClaimAcquired ||
		second.Token == first.Token {

		t.Error("released batch could not be reclaimed")
	}
}
