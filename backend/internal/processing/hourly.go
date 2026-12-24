package processing

import (
	"context"
	"errors"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/aggregate"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

type HourlyPolicyResolver func(
	context.Context,
	domain.DirtyHour,
) (aggregate.HourlyPolicy, error)

type HourlyReport struct {
	Examined   int
	Committed  int
	OpenHours  int
	Conflicted int
}

func RecomputeDirtyHours(
	ctx context.Context,
	repository ports.HourlyRepository,
	resolvePolicy HourlyPolicyResolver,
	now time.Time,
	maxWindows int,
	maxReadings int,
) (HourlyReport, error) {

	if repository == nil ||
		resolvePolicy == nil ||
		now.IsZero() ||
		maxWindows <= 0 ||
		maxReadings <= 0 {

		return HourlyReport{}, errors.New(
			"invalid hourly processing configuration",
		)
	}

	workItems, err := repository.ListDirty(
		ctx,
		maxWindows,
	)

	if err != nil {
		return HourlyReport{}, err
	}

	var report HourlyReport

	for _, work := range workItems {

		if err := ctx.Err(); err != nil {
			return report, err
		}

		report.Examined++

		if work.Window.HourEnd().After(now) {

			report.OpenHours++

			continue
		}

		snapshot, current, err :=
			repository.ReadDirtyHour(
				ctx,
				work,
				maxReadings,
			)

		if err != nil {
			return report, err
		}

		if !current {

			report.Conflicted++

			continue
		}

		policy, err := resolvePolicy(
			ctx,
			work.Window,
		)

		if err != nil {
			return report, err
		}

		bucket, err := aggregate.CalculateHour(
			work.Window,
			snapshot.Readings,
			policy,
			now,
		)

		if err != nil {
			return report, err
		}

		committed, err := repository.CommitHour(
			ctx,
			snapshot.Work,
			bucket,
		)

		if err != nil {
			return report, err
		}

		if !committed {

			report.Conflicted++

			continue
		}

		report.Committed++
	}

	return report, nil
}
