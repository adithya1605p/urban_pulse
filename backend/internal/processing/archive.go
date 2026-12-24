package processing

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/clock"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

var (
	ErrBatchBusy     = errors.New("batch already being processed")
	ErrBatchConflict = errors.New("batch content conflict")
)

type ArchiveResult struct {
	BatchID     string
	ClaimStatus ports.ClaimStatus
	Report      LiveReport
	Summary     ports.BatchSummary
}

type LiveArchiveProcessor struct {
	decoder      *ingestion.ArchiveDecoder
	repository   ports.ReadingWriter
	ledger       ports.BatchLedger
	maxBodyBytes int
	lease        time.Duration
	now          func() time.Time
}

func NewLiveArchiveProcessor(
	decoder *ingestion.ArchiveDecoder,
	repository ports.ReadingWriter,
	ledger ports.BatchLedger,
	maxBodyBytes int,
	lease time.Duration,
	now func() time.Time,
) (*LiveArchiveProcessor, error) {

	if decoder == nil ||
		repository == nil ||
		ledger == nil ||
		maxBodyBytes <= 0 ||
		lease <= 0 ||
		now == nil {

		return nil, errors.New("invalid archive processor configuration")
	}

	return &LiveArchiveProcessor{
		decoder:      decoder,
		repository:   repository,
		ledger:       ledger,
		maxBodyBytes: maxBodyBytes,
		lease:        lease,
		now:          now,
	}, nil
}

func (p *LiveArchiveProcessor) Process(
	ctx context.Context,
	source io.Reader,
	policy ingestion.BatchPolicy,
	snapshot *catalog.Snapshot,
	archive ingestion.ArchiveRef,
) (ArchiveResult, error) {

	decoded, err := p.decoder.Decode(ctx, source)

	if err != nil {
		return ArchiveResult{}, err
	}

	policy.Now = p.now().UTC()
	if policy.Cutoff.IsZero() {
		policy.Cutoff, err = clock.ParseUTC(decoded.Batch.ScheduledAt)
		if err != nil {
			return ArchiveResult{}, ingestion.ErrInvalidTime
		}
	}

	batch, err := ingestion.NewLiveBatch(
		decoded.Batch,
		policy,
		snapshot,
		archive,
		p.maxBodyBytes,
	)

	if err != nil {
		return ArchiveResult{}, err
	}

	descriptor := ports.BatchDescriptor{
		BatchID:          decoded.Batch.BatchID,
		JobID:            decoded.Batch.JobID,
		Dataset:          domain.Dataset(decoded.Batch.Dataset),
		CatalogVersion:   decoded.Batch.CatalogVersion,
		T0:               policy.T0.UTC(),
		ContentSHA256:    decoded.ContentSHA256,
		CompressedSHA256: decoded.CompressedSHA256,
		Bucket:           archive.Bucket,
		ObjectKey:        archive.ObjectKey,
		ObjectVersion:    archive.ObjectVersion,
	}

	claim, err := p.ledger.Claim(
		ctx,
		descriptor,
		p.now().UTC(),
		p.lease,
	)

	if err != nil {
		return ArchiveResult{}, err
	}

	result := ArchiveResult{
		BatchID:     descriptor.BatchID,
		ClaimStatus: claim.Status,
	}

	switch claim.Status {

	case ports.ClaimAlreadyStored:

		result.Summary = claim.Entry.LastAttemptSummary

		return result, nil

	case ports.ClaimBusy:

		return result, ErrBatchBusy

	case ports.ClaimConflict:

		return result, ErrBatchConflict

	case ports.ClaimAcquired:

	default:

		return result, errors.New("unexpected batch claim status")
	}

	report, err := ProcessLive(
		ctx,
		batch,
		p.repository,
		p.now().UTC(),
	)

	result.Report = report

	if err != nil {

		_ = p.ledger.Release(
			ctx,
			descriptor.BatchID,
			claim.Token,
			p.now().UTC(),
		)

		return result, err
	}

	summary := ports.BatchSummary{
		Total:                report.Total,
		Inserted:             report.Inserted,
		Duplicates:           report.Duplicates,
		Revisions:            report.Revisions,
		Rejected:             report.Rejected,
		Skipped:              report.Skipped,
		StaleConflicts:       report.StaleConflicts,
		SameReceiptConflicts: report.SameReceiptConflicts,
	}

	result.Summary = summary

	if err := p.ledger.MarkReadingsStored(
		ctx,
		descriptor.BatchID,
		claim.Token,
		summary,
		p.now().UTC(),
	); err != nil {

		return result, err
	}

	return result, nil
}
