package domain

import (
	"errors"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/clock"
)

var ErrInvalidDirtyWindow = errors.New("invalid or excessive dirty windows")

type DirtyHour struct {
	Dataset   Dataset
	RunID     string
	SensorID  string
	Metric    Metric
	HourStart time.Time
}

func (h DirtyHour) HourEnd() time.Time {

	return h.HourStart.Add(time.Hour)
}

func DirtyHours(
	identity ReadingIdentity,
	maxWindows int,
) ([]DirtyHour, error) {

	if maxWindows <= 0 ||
		!identity.PeriodStart.Before(identity.PeriodEnd) {

		return nil, ErrInvalidDirtyWindow
	}

	start, err := clock.ISTHourStart(identity.PeriodStart)

	if err != nil {
		return nil, err
	}

	result := make([]DirtyHour, 0)

	for current := start; current.Before(identity.PeriodEnd); current = current.Add(time.Hour) {

		if len(result) >= maxWindows {
			return nil, ErrInvalidDirtyWindow
		}

		result = append(
			result,
			DirtyHour{
				Dataset:   identity.Dataset,
				RunID:     identity.RunID,
				SensorID:  identity.SensorID,
				Metric:    identity.Metric,
				HourStart: current.UTC(),
			},
		)
	}

	return result, nil
}
