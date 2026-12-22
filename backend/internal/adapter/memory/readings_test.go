package memory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

func testTime(t *testing.T, value string) time.Time {

	t.Helper()

	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}

	return parsed
}

func testReading(
	t *testing.T,
	value float64,
	payload string,
	collectedAt string,
) domain.NormalizedReading {

	t.Helper()

	identity := domain.ReadingIdentity{
		Dataset:  domain.DatasetLive,
		SensorID: "OAQ-SENSOR:999999",
		Metric:   domain.MetricPM25,
		PeriodStart: testTime(
			t,
			"2026-12-22T03:45:00Z",
		),
		PeriodEnd: testTime(
			t,
			"2026-12-22T04:45:00Z",
		),
	}

	id, err := identity.ID()

	if err != nil {
		t.Fatal(err)
	}

	hash := sha256.Sum256([]byte(payload))

	receipt := testTime(t, collectedAt)

	return domain.NormalizedReading{
		ID:          id,
		Identity:    identity,
		StationID:   "OAQ:999999",
		SourceKind:  domain.SourceObserved,
		Provider:    "OpenAQ",
		Value:       &value,
		Unit:        domain.UnitMicrogramPerCubicMeter,
		Quality:     domain.QualityValid,
		MeasuredAt:  identity.PeriodEnd,
		CollectedAt: receipt,
		ProcessedAt: receipt.Add(time.Second),
		PayloadHash: hex.EncodeToString(hash[:]),
	}
}

func newTestStore(t *testing.T) *ReadingStore {

	t.Helper()

	store, err := NewReadingStore(48)
	if err != nil {
		t.Fatal(err)
	}

	return store
}

func TestInsertDuplicateAndRevision(t *testing.T) {

	ctx := context.Background()

	store := newTestStore(t)

	commitAt := testTime(
		t,
		"2026-12-22T06:00:00Z",
	)

	first := testReading(
		t, 25, "payload-a",
		"2026-12-22T05:00:00Z",
	)

	result, err := store.Upsert(ctx, first, commitAt)

	if err != nil ||
		result.Status != ports.UpsertInserted ||
		result.Revision != 1 ||
		result.DirtyCount != 2 {

		t.Fatalf("unexpected insertion: %+v, %v", result, err)
	}

	duplicate := testReading(
		t, 25, "payload-a",
		"2026-12-22T05:03:00Z",
	)

	result, err = store.Upsert(ctx, duplicate, commitAt)

	if err != nil ||
		result.Status != ports.UpsertDuplicate ||
		result.Revision != 1 ||
		result.DirtyCount != 0 {

		t.Fatalf("unexpected duplicate: %+v, %v", result, err)
	}

	stale := testReading(
		t, 27, "payload-b",
		"2026-12-22T05:02:00Z",
	)

	result, err = store.Upsert(ctx, stale, commitAt)

	if err != nil ||
		result.Status != ports.UpsertStaleConflict {

		t.Fatalf("stale conflict was not rejected: %+v", result)
	}

	conflicting := testReading(
		t, 29, "payload-c",
		"2026-12-22T05:03:00Z",
	)

	result, err = store.Upsert(
		ctx,
		conflicting,
		commitAt,
	)

	if err != nil ||
		result.Status != ports.UpsertSameReceiptConflict {

		t.Fatalf("same-receipt conflict was not rejected")
	}

	corrected := testReading(
		t, 28, "payload-d",
		"2026-12-22T05:04:00Z",
	)

	result, err = store.Upsert(
		ctx,
		corrected,
		commitAt.Add(time.Minute),
	)

	if err != nil ||
		result.Status != ports.UpsertRevision ||
		result.Revision != 2 {

		t.Fatalf("unexpected revision: %+v, %v", result, err)
	}

	stored, exists, err := store.Get(ctx, first.ID)

	if err != nil || !exists {
		t.Fatal("reading not found")
	}

	if *stored.Reading.Value != 28 ||
		stored.Reading.Revision != 2 {

		t.Error("incorrect current revision")
	}

	if !stored.Reading.IngestedAt.Equal(commitAt) {
		t.Error("first ingestion timestamp was not preserved")
	}

	history, err := store.History(ctx, first.ID)

	if err != nil || len(history) != 2 {
		t.Fatal("expected two historical revisions")
	}

	if *history[0].Value != 25 ||
		*history[1].Value != 28 {

		t.Error("revision history was not preserved")
	}
}

func TestDirtyGenerationProtection(t *testing.T) {

	ctx := context.Background()
	store := newTestStore(t)

	commitAt := testTime(
		t,
		"2026-12-22T06:00:00Z",
	)

	first := testReading(
		t, 25, "payload-a",
		"2026-12-22T05:00:00Z",
	)

	if _, err := store.Upsert(ctx, first, commitAt); err != nil {
		t.Fatal(err)
	}

	initial, err := store.ListDirty(ctx, 10)

	if err != nil || len(initial) != 2 {
		t.Fatal("expected two dirty hourly windows")
	}

	corrected := testReading(
		t, 28, "payload-b",
		"2026-12-22T05:01:00Z",
	)

	if _, err := store.Upsert(
		ctx,
		corrected,
		commitAt,
	); err != nil {

		t.Fatal(err)
	}

	completed, err := store.CompleteDirty(
		ctx,
		initial[0],
	)

	if err != nil || completed {
		t.Error("stale work must not clear a newer generation")
	}

	current, err := store.ListDirty(ctx, 10)

	if err != nil || len(current) != 2 {
		t.Fatal("dirty work was incorrectly removed")
	}

	for _, work := range current {

		completed, err := store.CompleteDirty(
			ctx,
			work,
		)

		if err != nil || !completed {
			t.Error("failed to complete current dirty work")
		}
	}

	remaining, err := store.ListDirty(ctx, 10)

	if err != nil || len(remaining) != 0 {
		t.Error("expected all dirty work to be cleared")
	}
}

func TestReadingDefensiveCopy(t *testing.T) {

	ctx := context.Background()
	store := newTestStore(t)

	reading := testReading(
		t, 25, "payload-a",
		"2026-12-22T05:00:00Z",
	)

	commitAt := testTime(
		t,
		"2026-12-22T06:00:00Z",
	)

	if _, err := store.Upsert(ctx, reading, commitAt); err != nil {
		t.Fatal(err)
	}

	*reading.Value = 999

	stored, exists, err := store.Get(ctx, reading.ID)

	if err != nil || !exists {
		t.Fatal("reading not found")
	}

	if *stored.Reading.Value != 25 {
		t.Error("caller modified stored data")
	}

	*stored.Reading.Value = 500

	again, exists, err := store.Get(ctx, reading.ID)

	if err != nil || !exists ||
		*again.Reading.Value != 25 {

		t.Error("returned value modified stored data")
	}
}
