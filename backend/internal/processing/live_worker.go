package processing

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/aggregate"
	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

type LiveWorker struct {
	processor *LiveArchiveProcessor
	hours     ports.HourlyRepository
	snapshot  *catalog.Snapshot
	t0        time.Time
	policies  map[string]aggregate.HourlyPolicy
	now       func() time.Time
}

func NewLiveWorker(processor *LiveArchiveProcessor, hours ports.HourlyRepository, project *catalog.Project, now func() time.Time) (*LiveWorker, error) {
	if processor == nil || hours == nil || project == nil || project.Snapshot == nil || project.T0.IsZero() || now == nil {
		return nil, errors.New("invalid LIVE worker configuration")
	}
	worker := &LiveWorker{
		processor: processor, hours: hours, snapshot: project.Snapshot, t0: project.T0,
		policies: make(map[string]aggregate.HourlyPolicy), now: now,
	}
	for _, station := range project.Stations {
		for metric, reference := range station.References {
			spec := reference.Hourly
			if spec == nil || (metric == domain.MetricWindDirection && !spec.WindDirectionVerified) {
				return nil, fmt.Errorf("an approved hourly policy is required for %s/%s", station.ID, metric)
			}
			intervals := make([]time.Duration, len(spec.AllowedIntervalsSeconds))
			for i, seconds := range spec.AllowedIntervalsSeconds {
				intervals[i] = time.Duration(seconds) * time.Second
			}
			worker.policies[reference.SensorID] = aggregate.HourlyPolicy{
				Version: spec.Version, T0: project.T0, AllowedIntervals: intervals, MinimumCoverage: spec.MinimumCoverage,
				NativeIntervalVerified: spec.NativeIntervalVerified, ProviderCoverageVerified: spec.ProviderCoverageVerified,
				WindDirectionVerified: spec.WindDirectionVerified, MinDirectionResultant: spec.MinDirectionResultant,
			}
		}
	}
	return worker, nil
}

func (w *LiveWorker) Consume(ctx context.Context, dataset domain.Dataset, object ports.ArchiveObject, body io.Reader) error {
	if dataset != domain.DatasetLive {
		return ingestion.ErrDatasetMismatch
	}
	_, err := w.processor.Process(ctx, body, ingestion.BatchPolicy{
		ExpectedDataset: domain.DatasetLive, T0: w.t0, CatalogVersion: w.snapshot.Version(),
	}, w.snapshot, ingestion.ArchiveRef{
		Bucket: object.Bucket, ObjectKey: object.Key, ObjectVersion: object.VersionID,
	})
	if err != nil {
		return err
	}
	_, err = w.Drain(ctx)
	return err
}

// Drain processes already durable work. Run it after deliveries and from the
// maintenance trigger so an hour can close even when source collection pauses.
func (w *LiveWorker) Drain(ctx context.Context) (HourlyReport, error) {
	return RecomputeDirtyHours(ctx, w.hours, w.hourPolicy, w.now().UTC(), 100, 4096)
}

func (w *LiveWorker) hourPolicy(_ context.Context, window domain.DirtyHour) (aggregate.HourlyPolicy, error) {
	policy, ok := w.policies[window.SensorID]
	if !ok {
		return aggregate.HourlyPolicy{}, errors.New("approved hourly policy is unavailable")
	}
	return policy, nil
}
