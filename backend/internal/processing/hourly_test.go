package processing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/memory"
	"github.com/adithya1605p/urban_pulse/internal/aggregate"
	"github.com/adithya1605p/urban_pulse/internal/domain"
)

func aggregationReading(
	t *testing.T,
	start time.Time,
	value float64,
	payload string,
	collectedAt time.Time,
) domain.NormalizedReading {

	t.Helper()

	identity := domain.ReadingIdentity{
		Dataset:     domain.DatasetLive,
		SensorID:    "test-sensor",
		Metric:      domain.MetricPM25,
		PeriodStart: start,
		PeriodEnd:   start.Add(30 * time.Minute),
	}

	id, err := identity.ID()

	if err != nil {
		t.Fatal(err)
	}

	hash := sha256.Sum256([]byte(payload))

	return domain.NormalizedReading{
		ID:          id,
		Identity:    identity,
		StationID:   "fictional-station",
		Provider:    "OpenAQ",
		SourceKind:  domain.SourceObserved,
		Value:       &value,
		Unit:        domain.UnitMicrogramPerCubicMeter,
		Quality:     domain.QualityValid,
		MeasuredAt:  identity.PeriodEnd,
		CollectedAt: collectedAt,
		ProcessedAt: collectedAt,
		PayloadHash: hex.EncodeToString(hash[:]),
	}
}

func TestHourlyRecomputation(t *testing.T) {

	ctx := context.Background()

	store, err := memory.NewReadingStore(48)

	if err != nil {
		t.Fatal(err)
	}

	start := time.Date(
		2026, 12, 22, 3, 30, 0, 0, time.UTC,
	)

	now := start.Add(time.Hour + time.Minute)

	first := aggregationReading(
		t, start, 20, "first-reading", now,
	)

	second := aggregationReading(
		t,
		start.Add(30*time.Minute),
		40,
		"second-reading",
		now,
	)

	if _, err := store.Upsert(ctx, first, now); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Upsert(ctx, second, now); err != nil {
		t.Fatal(err)
	}

	resolver := func(
		ctx context.Context,
		window domain.DirtyHour,
	) (aggregate.HourlyPolicy, error) {

		return aggregate.HourlyPolicy{
			Version:         "test-policy",
			T0:              start,
			MinimumCoverage: 0.75,

			AllowedIntervals: []time.Duration{
				30 * time.Minute,
			},

			NativeIntervalVerified: true,
		}, nil
	}

	report, err := RecomputeDirtyHours(
		ctx,
		store,
		resolver,
		now,
		10,
		100,
	)

	if err != nil || report.Committed != 1 {
		t.Fatalf("hourly processing failed: %+v, %v", report, err)
	}

	window := domain.DirtyHour{
		Dataset:   domain.DatasetLive,
		SensorID:  "test-sensor",
		Metric:    domain.MetricPM25,
		HourStart: start,
	}

	bucket, exists, err := store.GetHour(
		ctx,
		window,
	)

	if err != nil ||
		!exists ||
		bucket.Value == nil ||
		*bucket.Value != 30 {

		t.Fatalf("incorrect original hourly bucket: %+v", bucket)
	}

	correctionTime := now.Add(time.Minute)

	corrected := aggregationReading(
		t,
		start,
		60,
		"corrected-reading",
		correctionTime,
	)

	if _, err := store.Upsert(
		ctx,
		corrected,
		correctionTime,
	); err != nil {

		t.Fatal(err)
	}

	status, err := store.GetHourStatus(ctx, window)
	if err != nil || !status.Found || !status.Dirty {
		t.Fatalf("corrected bucket must be marked dirty before recomputation: %+v, %v", status, err)
	}

	report, err = RecomputeDirtyHours(
		ctx,
		store,
		resolver,
		correctionTime,
		10,
		100,
	)

	if err != nil || report.Committed != 1 {
		t.Fatal("failed to recompute corrected hour")
	}

	updated, exists, err := store.GetHour(
		ctx,
		window,
	)

	if err != nil ||
		!exists ||
		updated.Value == nil ||
		*updated.Value != 50 {

		t.Fatalf("incorrect corrected bucket: %+v", updated)
	}

	if bucket.InputFingerprint == updated.InputFingerprint {
		t.Error("correction did not change input fingerprint")
	}

	pending, err := store.ListDirty(ctx, 10)

	if err != nil || len(pending) != 0 {
		t.Error("dirty work was not completed")
	}

	t.Log("Hourly aggregate calculated as 30 and recomputed as 50")
}
