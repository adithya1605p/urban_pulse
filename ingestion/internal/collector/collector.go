package collector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/adithya1605p/urban_pulse/ingestion/internal/batch"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/inventory"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/openaq"
)

const (
	pageSize      = 100
	maxPages      = 5
	maxBatchParts = 6 * 1024 * 1024
)

type MeasurementSource interface {
	Measurements(context.Context, int64, time.Time, time.Time, int, int) openaq.Page
}

type Collector struct {
	source          MeasurementSource
	now             func() time.Time
	requestInterval time.Duration
	maxRequests     int
}

func New(source MeasurementSource) *Collector {
	return &Collector{source: source, now: time.Now, requestInterval: 2 * time.Second, maxRequests: 240}
}

type sweep struct {
	*Collector
	batch       batch.Batch
	calls       int
	bytes       int
	halt        string
	nextRequest time.Time
}

func (c *Collector) Collect(ctx context.Context, catalog inventory.Catalog, scheduledAt time.Time) (batch.Batch, error) {
	return c.collect(ctx, catalog, scheduledAt, "", time.Time{})
}

// Reconcile is an explicit, bounded recovery run targeting one station.
func (c *Collector) Reconcile(ctx context.Context, catalog inventory.Catalog, scheduledAt time.Time, station string, from time.Time) (batch.Batch, error) {
	if station == "" || from.IsZero() || from.Before(catalog.T0) ||
		!from.Before(scheduledAt) || scheduledAt.Sub(from) > 24*time.Hour {
		return batch.Batch{}, errors.New("recovery requires one station and a post-T0 window of at most 24 hours")
	}
	return c.collect(ctx, catalog, scheduledAt, station, from)
}

func (c *Collector) collect(ctx context.Context, catalog inventory.Catalog, scheduledAt time.Time, station string, from time.Time) (batch.Batch, error) {
	startedAt := c.now().UTC()
	scheduledAt = scheduledAt.UTC()
	if c.source == nil || !inventory.HalfHourBoundary(scheduledAt) || scheduledAt.After(startedAt) ||
		!scheduledAt.After(catalog.T0) {
		return batch.Batch{}, errors.New("scheduledAt must be a completed half-hour tick after T0")
	}
	jobType := "SCHEDULED_COLLECT"
	jobID := "live-" + scheduledAt.Format("20060102T150405Z")
	if station != "" {
		jobType = "RECONCILE"
		jobID = "reconcile-" + station + "-" + from.UTC().Format(time.RFC3339Nano) + "-" + scheduledAt.Format(time.RFC3339Nano)
	}
	run := &sweep{Collector: c, batch: batch.New("LIVE", jobType, jobID, catalog.Version, catalog.T0, scheduledAt, startedAt)}
	run.batch.BatchID = batch.AttemptID()
	recoveryID := recoveryStation(catalog, scheduledAt)
	for _, sensor := range catalog.Sensors {
		if station != "" && station != sensor.StationID {
			continue
		}
		windowStart := scheduledAt.Add(-3 * time.Hour)
		if sensor.StationID == recoveryID {
			windowStart = scheduledAt.Add(-48 * time.Hour)
		}
		if station != "" {
			windowStart = from.UTC()
		}
		if windowStart.Before(catalog.T0) {
			windowStart = catalog.T0
		}
		run.batch.Outcomes = append(run.batch.Outcomes, run.sensor(ctx, sensor, windowStart))
	}
	if len(run.batch.Outcomes) == 0 {
		return batch.Batch{}, errors.New("no enabled, approved OpenAQ sensors in the requested catalog scope")
	}
	run.batch.CollectedAt = c.now().UTC()
	return run.batch, nil
}

func recoveryStation(catalog inventory.Catalog, tick time.Time) string {
	ist := tick.In(inventory.IST)
	slot := ist.Hour()*2 + ist.Minute()/30
	index := 0
	last := ""
	for _, sensor := range catalog.Sensors {
		if sensor.StationID == last {
			continue
		}
		if index == slot && index < 14 {
			return sensor.StationID
		}
		last = sensor.StationID
		index++
	}
	return ""
}

func (s *sweep) sensor(ctx context.Context, sensor inventory.Sensor, start time.Time) batch.FetchOutcome {
	outcome := batch.FetchOutcome{
		LocationID: sensor.LocationID, SensorID: sensor.SourceSensorID,
		WindowStart: start, WindowEnd: s.batch.ScheduledAt, Status: "ERROR",
	}
	for page := 1; page <= maxPages; page++ {
		result, ref, failure := s.fetchPage(ctx, sensor, start, page)
		if failure != "" {
			if outcome.Pages > 0 {
				outcome.Status = "PARTIAL"
			}
			outcome.Reason = failure
			return outcome
		}
		records := make([]batch.Candidate, 0, len(result.Results))
		for index, raw := range result.Results {
			records = append(records, candidate(raw, sensor, ref, index, s.batch.T0, start, s.batch.ScheduledAt, result.Response.ReceivedAt))
		}
		if !s.reserve(records) {
			if outcome.Pages > 0 {
				outcome.Status = "PARTIAL"
			}
			outcome.Reason = s.halt
			return outcome
		}
		s.batch.Records = append(s.batch.Records, records...)
		outcome.Pages++
		outcome.Results += len(result.Results)
		if !result.HasNext {
			outcome.Status = "COMPLETE"
			if outcome.Results == 0 {
				outcome.Status = "NO_RESULTS"
			}
			return outcome
		}
	}
	outcome.Status, outcome.Reason = "PARTIAL", "PAGE_LIMIT"
	return outcome
}

func (s *sweep) fetchPage(ctx context.Context, sensor inventory.Sensor, from time.Time, page int) (openaq.Page, string, string) {
	for attempt := 1; attempt <= 2; attempt++ {
		if reason := s.beforeRequest(ctx); reason != "" {
			return openaq.Page{}, "", reason
		}
		ref := fmt.Sprintf("%d-%d-%d", sensor.SourceSensorID, page, attempt)
		result := s.source.Measurements(ctx, sensor.SourceSensorID, from, s.batch.ScheduledAt, page, pageSize)
		source := result.Response
		evidence := batch.RawResponse{
			ResponseRef: ref, LocationID: sensor.LocationID, SensorID: sensor.SourceSensorID, Endpoint: "measurements",
			WindowStart: from, WindowEnd: s.batch.ScheduledAt, Page: page, ReceivedAt: source.ReceivedAt.UTC(),
			HTTPStatus: source.Status, Body: source.Body, BodySHA256: source.BodySHA256,
			BodyTruncated: source.BodyTruncated, Headers: source.Headers, ErrorCode: source.ErrorCode,
		}
		if !s.reserve(evidence) {
			// Preserve the request and status with explicit omitted evidence.
			evidence.Body, evidence.BodySHA256, evidence.BodyTruncated = nil, "", true
			evidence.ErrorCode = s.halt
			s.batch.Responses = append(s.batch.Responses, evidence)
			return result, ref, s.halt
		}
		s.batch.Responses = append(s.batch.Responses, evidence)
		providerDelay, quotaKnown := quotaDelay(source)
		if quotaKnown {
			s.nextRequest = maxTime(s.nextRequest, source.ReceivedAt.Add(providerDelay))
		}
		if source.ErrorCode == "" {
			return result, ref, ""
		}
		status := 0
		if source.Status != nil {
			status = *source.Status
		}
		if status == 401 || status == 403 {
			s.halt = "SOURCE_ACCESS_DENIED"
			return result, ref, s.halt
		}
		if status == 429 && (!quotaKnown || providerDelay > 20*time.Second || attempt == 2) {
			s.halt = "SOURCE_RATE_LIMITED"
			return result, ref, s.halt
		}
		retry := status == 429 || status == 408 || status >= 500 || source.ErrorCode == "SOURCE_TRANSPORT" ||
			source.ErrorCode == "SOURCE_BODY_UNAVAILABLE"
		if attempt == 2 || !retry {
			return result, ref, source.ErrorCode
		}
	}
	panic("unreachable page retry")
}

func (s *sweep) beforeRequest(ctx context.Context) string {
	if s.halt != "" {
		return s.halt
	}
	if s.calls >= s.maxRequests {
		s.halt = "REQUEST_LIMIT"
		return s.halt
	}
	now := s.now()
	if ctx.Err() != nil || s.nextRequest.Sub(now) > 20*time.Second {
		s.halt = "SWEEP_PAUSED"
		return s.halt
	}
	if delay := s.nextRequest.Sub(now); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			s.halt = "SWEEP_PAUSED"
			return s.halt
		case <-timer.C:
		}
	}
	s.calls++
	s.nextRequest = s.now().Add(s.requestInterval)
	return ""
}

func (s *sweep) reserve(value any) bool {
	encoded, err := json.Marshal(value)
	if err != nil || len(encoded) > maxBatchParts-s.bytes {
		s.halt = "ARCHIVE_BUDGET"
		return false
	}
	s.bytes += len(encoded)
	return true
}

func quotaDelay(source openaq.Response) (time.Duration, bool) {
	if delay := source.Headers["retry-after"]; delay != "" {
		if seconds, err := strconv.Atoi(delay); err == nil && seconds >= 0 && seconds <= 86400 {
			return time.Duration(seconds) * time.Second, true
		}
		if until, err := http.ParseTime(delay); err == nil && until.After(source.ReceivedAt) {
			return until.Sub(source.ReceivedAt), true
		}
	}
	if source.Status == nil || (*source.Status != 429 && source.Headers["x-ratelimit-remaining"] != "0") {
		return 0, false
	}
	if seconds, err := strconv.ParseInt(source.Headers["x-ratelimit-reset"], 10, 64); err == nil {
		if until := time.Unix(seconds, 0); until.After(source.ReceivedAt) {
			return until.Sub(source.ReceivedAt), true
		}
	}
	return 0, false
}

func maxTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return b
	}
	return a
}
