// Package cloud runs one scheduled LIVE sweep inside the collector Lambda:
// validate the scheduler event, take a per-tick lease in S3, collect from
// OpenAQ with the catalog's approved sensors, and publish the archive under
// raw/live/ with a write that never overwrites an earlier attempt.
package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/adithya1605p/urban_pulse/ingestion/internal/archive"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/batch"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/inventory"
)

// LeaseDuration bounds how long a crashed attempt blocks its tick. It must
// exceed the function timeout so a live attempt is never taken over.
const LeaseDuration = 15 * time.Minute

// maxSweep matches the local collector's per-sweep work cap.
const maxSweep = 11*time.Minute + 30*time.Second

var (
	ErrInvalidEvent = errors.New("invalid scheduled sweep event")
	ErrSourceDenied = errors.New("OpenAQ denied access; available evidence was archived")
)

// Event is the EventBridge Scheduler payload agreed in the setup runbook.
type Event struct {
	Type        string `json:"type"`
	ScheduledAt string `json:"scheduledAt"`
	ScheduleARN string `json:"scheduleArn,omitempty"`
	ExecutionID string `json:"executionId,omitempty"`
	Attempt     string `json:"attempt,omitempty"`
}

// Result is returned to the invoker and logged; it carries no source data.
type Result struct {
	Status      string `json:"status"` // ARCHIVED or SKIPPED_DUPLICATE
	ScheduledAt string `json:"scheduledAt"`
	Key         string `json:"key,omitempty"`
	BatchID     string `json:"batchId,omitempty"`
	Records     int    `json:"records"`
	Outcomes    int    `json:"sensorOutcomes"`
	Incomplete  int    `json:"incomplete"`
}

// Lease is the JSON body of leases/live/<tick>.json.
type Lease struct {
	ScheduledAt string    `json:"scheduledAt"`
	Holder      string    `json:"holder"`
	AcquiredAt  time.Time `json:"acquiredAt"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

// Store is the S3 surface the sweep needs.
type Store interface {
	// PutIfAbsent writes only when the key does not exist; created is false
	// when it already did.
	PutIfAbsent(ctx context.Context, key string, body []byte, contentType string) (created bool, err error)
	// Get returns the object body and its ETag; found is false when missing.
	Get(ctx context.Context, key string) (body []byte, etag string, found bool, err error)
	// PutIfMatch replaces an object only while its ETag is unchanged.
	PutIfMatch(ctx context.Context, key string, body []byte, contentType, etag string) (replaced bool, err error)
}

// Collector runs one LIVE sweep for a tick.
type Collector interface {
	Collect(ctx context.Context, catalog inventory.Catalog, scheduledAt time.Time) (batch.Batch, error)
}

type Sweeper struct {
	Store     Store
	Catalog   inventory.Catalog
	Collector func(ctx context.Context) (Collector, error)
	Now       func() time.Time
	Logger    *slog.Logger
}

// ParseEvent validates the payload and returns the logical tick in UTC.
func ParseEvent(raw json.RawMessage, now time.Time) (Event, time.Time, error) {
	var event Event
	if err := json.Unmarshal(raw, &event); err != nil || event.Type != "scheduled-sweep" {
		return Event{}, time.Time{}, ErrInvalidEvent
	}
	tick, err := time.Parse(time.RFC3339, event.ScheduledAt)
	if err != nil {
		return Event{}, time.Time{}, fmt.Errorf("%w: scheduledAt must be RFC3339", ErrInvalidEvent)
	}
	tick = tick.UTC()
	if !inventory.HalfHourBoundary(tick) {
		return Event{}, time.Time{}, fmt.Errorf("%w: scheduledAt must be a half-hour tick", ErrInvalidEvent)
	}
	if tick.After(now) {
		return Event{}, time.Time{}, fmt.Errorf("%w: scheduledAt is in the future", ErrInvalidEvent)
	}
	if now.Sub(tick) > 6*time.Hour {
		// Stale deliveries must not become silent backfill.
		return Event{}, time.Time{}, fmt.Errorf("%w: scheduledAt is older than 6 hours", ErrInvalidEvent)
	}
	return event, tick, nil
}

func leaseKey(tick time.Time) string {
	return "leases/live/" + tick.Format("20060102T150405Z") + ".json"
}

// acquire takes the tick's lease, or takes over one that has expired.
func (s *Sweeper) acquire(ctx context.Context, tick time.Time, holder string) (bool, error) {
	now := s.Now().UTC()
	body, err := json.Marshal(Lease{ScheduledAt: tick.Format(time.RFC3339), Holder: holder, AcquiredAt: now, ExpiresAt: now.Add(LeaseDuration)})
	if err != nil {
		return false, err
	}
	key := leaseKey(tick)
	created, err := s.Store.PutIfAbsent(ctx, key, body, "application/json")
	if err != nil || created {
		return created, err
	}
	existing, etag, found, err := s.Store.Get(ctx, key)
	if err != nil {
		return false, err
	}
	if !found {
		// Lifecycle removed it between the two calls; try once more.
		return s.Store.PutIfAbsent(ctx, key, body, "application/json")
	}
	var current Lease
	if json.Unmarshal(existing, &current) == nil && now.Before(current.ExpiresAt) {
		return false, nil
	}
	return s.Store.PutIfMatch(ctx, key, body, "application/json", etag)
}

// Run executes one sweep. Duplicate deliveries for a tick whose lease is
// held return SKIPPED_DUPLICATE without contacting the source.
func (s *Sweeper) Run(ctx context.Context, raw json.RawMessage, requestID string) (Result, error) {
	event, tick, err := ParseEvent(raw, s.Now().UTC())
	if err != nil {
		return Result{}, err
	}
	if !tick.After(s.Catalog.T0) {
		return Result{}, fmt.Errorf("%w: tick is not after the catalog T0", ErrInvalidEvent)
	}
	holder := requestID
	if event.ExecutionID != "" {
		holder = event.ExecutionID + "/" + event.Attempt
	}
	log := s.Logger.With("scheduledAt", tick.Format(time.RFC3339), "executionId", event.ExecutionID, "attempt", event.Attempt)
	acquired, err := s.acquire(ctx, tick, holder)
	if err != nil {
		return Result{}, fmt.Errorf("acquire tick lease: %w", err)
	}
	if !acquired {
		log.Info("Sweep skipped: tick lease is held by another attempt")
		return Result{Status: "SKIPPED_DUPLICATE", ScheduledAt: tick.Format(time.RFC3339)}, nil
	}

	collector, err := s.Collector(ctx)
	if err != nil {
		return Result{}, err
	}
	job, cancel := context.WithTimeout(ctx, sweepBudget(ctx))
	defer cancel()
	b, err := collector.Collect(job, s.Catalog, tick)
	if err != nil {
		return Result{}, fmt.Errorf("collect: %w", err)
	}
	content, err := archive.Encode(b)
	if err != nil {
		return Result{}, fmt.Errorf("encode archive: %w", err)
	}
	key := archive.LiveKey(b)
	created, err := s.Store.PutIfAbsent(ctx, key, content, "application/gzip")
	if err != nil {
		return Result{}, fmt.Errorf("publish archive: %w", err)
	}
	if !created {
		return Result{}, errors.New("archive attempt key already exists")
	}
	result := Result{Status: "ARCHIVED", ScheduledAt: tick.Format(time.RFC3339), Key: key, BatchID: b.BatchID,
		Records: len(b.Records), Outcomes: len(b.Outcomes)}
	denied := false
	for _, outcome := range b.Outcomes {
		if outcome.Status == "ERROR" || outcome.Status == "PARTIAL" {
			result.Incomplete++
		}
		denied = denied || outcome.Reason == "SOURCE_ACCESS_DENIED"
	}
	log.Info("LIVE archive published", "key", key, "batchId", b.BatchID, "records", result.Records,
		"sensorOutcomes", result.Outcomes, "incomplete", result.Incomplete)
	if denied {
		return result, ErrSourceDenied
	}
	return result, nil
}

// sweepBudget leaves time after collection to encode and upload.
func sweepBudget(ctx context.Context) time.Duration {
	budget := maxSweep
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline) - 45*time.Second; remaining < budget {
			budget = remaining
		}
	}
	if budget < 10*time.Second {
		budget = 10 * time.Second
	}
	return budget
}
