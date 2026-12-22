package clock

import (
	"errors"
	"strings"
	"time"

	_ "time/tzdata"
)

var ErrInvalidUTC = errors.New("invalid UTC timestamp")

func ParseUTC(value string) (time.Time, error) {

	if !strings.HasSuffix(value, "Z") {
		return time.Time{}, ErrInvalidUTC
	}

	parsed, err := time.Parse(time.RFC3339Nano, value)

	if err != nil {
		return time.Time{}, ErrInvalidUTC
	}

	return parsed.UTC(), nil
}

func ISTHourStart(value time.Time) (time.Time, error) {

	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return time.Time{}, err
	}

	local := value.In(location)

	hourStart := time.Date(
		local.Year(),
		local.Month(),
		local.Day(),
		local.Hour(),
		0,
		0,
		0,
		location,
	)

	return hourStart.UTC(), nil
}

func IsISTHourBoundary(value time.Time) (bool, error) {

	start, err := ISTHourStart(value)
	if err != nil {
		return false, err
	}

	return value.Equal(start), nil
}
