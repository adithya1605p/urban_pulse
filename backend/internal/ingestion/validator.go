package ingestion

import (
	"errors"
	"math"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/clock"
	wire "github.com/adithya1605p/urban_pulse/internal/contracts/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/domain"
)

var (
	ErrInvalidPolicy         = errors.New("invalid validation policy")
	ErrInvalidBatch          = errors.New("invalid batch envelope")
	ErrDatasetMismatch       = errors.New("dataset mismatch")
	ErrCatalogMismatch       = errors.New("catalog version mismatch")
	ErrT0Mismatch            = errors.New("T0 mismatch")
	ErrInvalidTime           = errors.New("invalid measurement time")
	ErrInvalidSource         = errors.New("invalid measurement source")
	ErrInvalidMetric         = errors.New("invalid metric")
	ErrInvalidValue          = errors.New("invalid numeric value")
	ErrCandidateNotExtracted = errors.New("candidate is not extracted")
	ErrCandidateFlagged      = errors.New("candidate is flagged")
	ErrInvalidLineage        = errors.New("invalid simulation lineage")
)

type BatchPolicy struct {
	ExpectedDataset domain.Dataset
	T0              time.Time
	CatalogVersion  string
	Cutoff          time.Time
	Now             time.Time
}

type Envelope struct {
	dataset        domain.Dataset
	catalogVersion string
	t0             time.Time
	cutoff         time.Time
	scheduledAt    time.Time
	startedAt      time.Time
	collectedAt    time.Time
	simulation     *wire.SimulationManifest
}

type CandidateFacts struct {
	Metric      domain.Metric
	RawValue    float64
	RawUnit     string
	PeriodStart time.Time
	PeriodEnd   time.Time
	MeasuredAt  time.Time
	CollectedAt time.Time
}

func ValidateEnvelope(
	batch wire.Batch,
	policy BatchPolicy,
) (Envelope, error) {

	if policy.ExpectedDataset != domain.DatasetLive &&
		policy.ExpectedDataset != domain.DatasetDemo {

		return Envelope{}, ErrInvalidPolicy
	}

	if policy.T0.IsZero() ||
		policy.Now.IsZero() ||
		policy.Cutoff.IsZero() ||
		policy.CatalogVersion == "" ||
		policy.Cutoff.Before(policy.T0) ||
		policy.Cutoff.After(policy.Now) {

		return Envelope{}, ErrInvalidPolicy
	}

	aligned, err := clock.IsISTHourBoundary(policy.T0)
	if err != nil || !aligned {
		return Envelope{}, ErrInvalidPolicy
	}

	if batch.SchemaVersion != wire.SchemaVersion ||
		batch.BatchID == "" ||
		batch.JobID == "" {

		return Envelope{}, ErrInvalidBatch
	}

	if domain.Dataset(batch.Dataset) != policy.ExpectedDataset {
		return Envelope{}, ErrDatasetMismatch
	}

	if batch.CatalogVersion != policy.CatalogVersion {
		return Envelope{}, ErrCatalogMismatch
	}

	t0, err := clock.ParseUTC(batch.T0)
	if err != nil || !t0.Equal(policy.T0) {
		return Envelope{}, ErrT0Mismatch
	}

	scheduledAt, err := clock.ParseUTC(batch.ScheduledAt)
	if err != nil {
		return Envelope{}, ErrInvalidTime
	}

	startedAt, err := clock.ParseUTC(batch.StartedAt)
	if err != nil {
		return Envelope{}, ErrInvalidTime
	}

	collectedAt, err := clock.ParseUTC(batch.CollectedAt)
	if err != nil {
		return Envelope{}, ErrInvalidTime
	}

	if scheduledAt.Before(t0) ||
		startedAt.Before(scheduledAt) ||
		collectedAt.Before(startedAt) ||
		collectedAt.After(policy.Now) {

		return Envelope{}, ErrInvalidTime
	}

	switch policy.ExpectedDataset {

	case domain.DatasetLive:

		if batch.Simulation != nil ||
			(batch.JobType != wire.JobScheduledCollect &&
				batch.JobType != wire.JobReconcile) {

			return Envelope{}, ErrInvalidBatch
		}

	case domain.DatasetDemo:

		if batch.Simulation == nil ||
			(batch.JobType != wire.JobScheduledNoise &&
				batch.JobType != wire.JobSimulationReplay) {

			return Envelope{}, ErrInvalidBatch
		}

		if len(batch.Responses) != 0 ||
			len(batch.Outcomes) != 0 {

			return Envelope{}, ErrInvalidBatch
		}
	}

	var simulation *wire.SimulationManifest

	if batch.Simulation != nil {

		copyOfManifest := *batch.Simulation
		simulation = &copyOfManifest
	}

	return Envelope{
		dataset:        policy.ExpectedDataset,
		catalogVersion: batch.CatalogVersion,
		t0:             t0,
		cutoff:         policy.Cutoff,
		scheduledAt:    scheduledAt,
		startedAt:      startedAt,
		collectedAt:    collectedAt,
		simulation:     simulation,
	}, nil
}

func ValidateCandidate(
	envelope Envelope,
	candidate wire.Candidate,
) (CandidateFacts, error) {

	if domain.Dataset(candidate.Dataset) != envelope.dataset {
		return CandidateFacts{}, ErrDatasetMismatch
	}

	switch envelope.dataset {

	case domain.DatasetLive:

		if candidate.SourceKind != string(domain.SourceObserved) ||
			candidate.Provider != "OpenAQ" {

			return CandidateFacts{}, ErrInvalidSource
		}

	case domain.DatasetDemo:

		if candidate.SourceKind != string(domain.SourceSimulated) ||
			candidate.Provider != "SIMULATOR" {

			return CandidateFacts{}, ErrInvalidSource
		}

		manifest := envelope.simulation

		if manifest == nil ||
			manifest.GenerationStatus != "GENERATED" ||
			candidate.RunID != manifest.RunID ||
			candidate.Scenario != manifest.Scenario ||
			candidate.Seed != manifest.Seed ||
			candidate.GeneratorVersion != manifest.GeneratorVersion {

			return CandidateFacts{}, ErrInvalidLineage
		}

	default:

		return CandidateFacts{}, ErrInvalidBatch
	}

	if candidate.CandidateStatus == "FLAGGED" ||
		(candidate.Flags != nil && *candidate.Flags) {

		return CandidateFacts{}, ErrCandidateFlagged
	}

	if candidate.CandidateStatus != "EXTRACTED" {
		return CandidateFacts{}, ErrCandidateNotExtracted
	}

	if candidate.Metric == nil {
		return CandidateFacts{}, ErrInvalidMetric
	}

	metric := domain.Metric(*candidate.Metric)

	if !metric.IsRawMetric() {
		return CandidateFacts{}, ErrInvalidMetric
	}

	if envelope.dataset == domain.DatasetLive &&
		metric == domain.MetricNoise {

		return CandidateFacts{}, ErrInvalidMetric
	}

	if candidate.Value == nil ||
		candidate.Unit == nil ||
		*candidate.Unit == "" {

		return CandidateFacts{}, ErrInvalidValue
	}

	value, err := candidate.Value.Float64()

	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return CandidateFacts{}, ErrInvalidValue
	}

	if candidate.PeriodStart == nil ||
		candidate.PeriodEnd == nil ||
		candidate.MeasuredAt == nil {

		return CandidateFacts{}, ErrInvalidTime
	}

	periodStart, err := clock.ParseUTC(*candidate.PeriodStart)
	if err != nil {
		return CandidateFacts{}, ErrInvalidTime
	}

	periodEnd, err := clock.ParseUTC(*candidate.PeriodEnd)
	if err != nil {
		return CandidateFacts{}, ErrInvalidTime
	}

	measuredAt, err := clock.ParseUTC(*candidate.MeasuredAt)
	if err != nil {
		return CandidateFacts{}, ErrInvalidTime
	}

	scheduledAt, err := clock.ParseUTC(candidate.ScheduledAt)
	if err != nil {
		return CandidateFacts{}, ErrInvalidTime
	}

	collectedAt, err := clock.ParseUTC(candidate.CollectedAt)
	if err != nil {
		return CandidateFacts{}, ErrInvalidTime
	}

	if !periodStart.Before(periodEnd) ||
		!measuredAt.Equal(periodEnd) ||
		periodStart.Before(envelope.t0) ||
		periodEnd.After(envelope.cutoff) ||
		periodEnd.After(collectedAt) ||
		!scheduledAt.Equal(envelope.scheduledAt) ||
		collectedAt.Before(envelope.startedAt) ||
		collectedAt.After(envelope.collectedAt) {

		return CandidateFacts{}, ErrInvalidTime
	}

	return CandidateFacts{
		Metric:      metric,
		RawValue:    value,
		RawUnit:     *candidate.Unit,
		PeriodStart: periodStart,
		PeriodEnd:   periodEnd,
		MeasuredAt:  measuredAt,
		CollectedAt: collectedAt,
	}, nil
}
