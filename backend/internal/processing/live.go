package processing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

type CandidateOutcome struct {
	Index     int
	ReadingID string
	Status    string
	Reason    string
}

type LiveReport struct {
	Total                int
	Inserted             int
	Duplicates           int
	Revisions            int
	Rejected             int
	Skipped              int
	StaleConflicts       int
	SameReceiptConflicts int

	Outcomes []CandidateOutcome
}

func ProcessLive(
	ctx context.Context,
	batch *ingestion.LiveBatch,
	repository ports.ReadingWriter,
	committedAt time.Time,
) (LiveReport, error) {

	if batch == nil || repository == nil {
		return LiveReport{}, errors.New("invalid processing dependencies")
	}

	report := LiveReport{
		Total:    batch.Len(),
		Outcomes: make([]CandidateOutcome, 0),
	}

	for index := 0; index < batch.Len(); index++ {

		if err := ctx.Err(); err != nil {
			return report, err
		}

		reading, err := batch.Reading(index)

		if err != nil {

			if errors.Is(
				err,
				ingestion.ErrCandidateNotExtracted,
			) {

				report.Skipped++

				report.Outcomes = append(
					report.Outcomes,
					CandidateOutcome{
						Index:  index,
						Status: "SKIPPED",
						Reason: "CANDIDATE_NOT_EXTRACTED",
					},
				)

				continue
			}

			reason, known := rejectionReason(err)

			if !known {
				return report, fmt.Errorf(
					"prepare candidate %d: %w",
					index,
					err,
				)
			}

			report.Rejected++

			report.Outcomes = append(
				report.Outcomes,
				CandidateOutcome{
					Index:  index,
					Status: "REJECTED",
					Reason: reason,
				},
			)

			continue
		}

		result, err := repository.Upsert(
			ctx,
			reading,
			committedAt,
		)

		if err != nil {
			return report, fmt.Errorf(
				"store candidate %d: %w",
				index,
				err,
			)
		}

		switch result.Status {

		case ports.UpsertInserted:
			report.Inserted++

		case ports.UpsertDuplicate:
			report.Duplicates++

		case ports.UpsertRevision:
			report.Revisions++

		case ports.UpsertStaleConflict:
			report.StaleConflicts++

		case ports.UpsertSameReceiptConflict:
			report.SameReceiptConflicts++

		default:
			return report, errors.New(
				"unexpected repository outcome",
			)
		}

		report.Outcomes = append(
			report.Outcomes,
			CandidateOutcome{
				Index:     index,
				ReadingID: result.ReadingID,
				Status:    string(result.Status),
			},
		)
	}

	return report, nil
}

func rejectionReason(err error) (string, bool) {

	switch {

	case errors.Is(err, ingestion.ErrMissingEvidence),
		errors.Is(err, ingestion.ErrInvalidEvidence),
		errors.Is(err, ingestion.ErrEvidenceHashMismatch),
		errors.Is(err, ingestion.ErrEvidenceMismatch):

		return "SOURCE_EVIDENCE_FAILED", true

	case errors.Is(err, catalog.ErrUnknownStation),
		errors.Is(err, catalog.ErrUnknownSensor),
		errors.Is(err, catalog.ErrSensorMismatch),
		errors.Is(err, catalog.ErrStationBlocked),
		errors.Is(err, catalog.ErrSensorBlocked),
		errors.Is(err, ingestion.ErrSourceIdentityMismatch),
		errors.Is(err, ingestion.ErrSensorMetricMismatch),
		errors.Is(err, ingestion.ErrSensorUnitMismatch):

		return "CATALOG_REJECTED", true

	case errors.Is(err, ingestion.ErrCandidateFlagged):

		return "SOURCE_FLAGGED", true

	case errors.Is(err, ingestion.ErrInvalidTime):

		return "INVALID_TIME", true

	case errors.Is(err, ingestion.ErrInvalidMetric),
		errors.Is(err, ingestion.ErrInvalidValue),
		errors.Is(err, ingestion.ErrUnsupportedUnit),
		errors.Is(err, ingestion.ErrOutOfRange),
		errors.Is(err, ingestion.ErrDatasetMismatch),
		errors.Is(err, ingestion.ErrInvalidSource),
		errors.Is(err, ingestion.ErrInvalidCanonicalJSON),
		errors.Is(err, domain.ErrInvalidReadingIdentity):

		return "INVALID_CANDIDATE", true

	default:

		return "", false
	}
}
