package ingestion

import (
	"errors"
	"math"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

const NormalizationVersion = "units.v1"

var (
	ErrUnsupportedUnit = errors.New("unsupported measurement unit")
	ErrOutOfRange      = errors.New("measurement outside permitted range")
)

func NormalizeValue(
	metric domain.Metric,
	value float64,
	rawUnit string,
) (float64, domain.Unit, error) {

	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, "", ErrInvalidValue
	}

	unit, exists := metric.CanonicalUnit()

	if !exists || !metric.IsRawMetric() {
		return 0, "", ErrInvalidMetric
	}

	switch metric {

	case domain.MetricPM25,
		domain.MetricPM10,
		domain.MetricNO,
		domain.MetricNO2,
		domain.MetricO3,
		domain.MetricSO2:

		if !isMicrogramUnit(rawUnit) {
			return 0, "", ErrUnsupportedUnit
		}

		if value < 0 {
			return 0, "", ErrOutOfRange
		}

	case domain.MetricCO:

		switch rawUnit {

		case "mg/m3", "mg/m³":
			value *= 1000

		case "ug/m3", "µg/m³", "μg/m³":

		default:
			return 0, "", ErrUnsupportedUnit
		}

		if value < 0 {
			return 0, "", ErrOutOfRange
		}

	case domain.MetricNOx:

		if rawUnit != "ppb" {
			return 0, "", ErrUnsupportedUnit
		}

		if value < 0 {
			return 0, "", ErrOutOfRange
		}

	case domain.MetricTemperature:

		switch rawUnit {

		case "degC", "°C", "c":

		case "degF", "°F":
			value = (value - 32) * (5.0 / 9.0)

		default:
			return 0, "", ErrUnsupportedUnit
		}

	case domain.MetricHumidity:

		if rawUnit != "percent" && rawUnit != "%" {
			return 0, "", ErrUnsupportedUnit
		}

		if value < 0 || value > 100 {
			return 0, "", ErrOutOfRange
		}

	case domain.MetricWindSpeed:

		switch rawUnit {

		case "m/s":

		case "km/h":
			value /= 3.6

		default:
			return 0, "", ErrUnsupportedUnit
		}

		if value < 0 {
			return 0, "", ErrOutOfRange
		}

	case domain.MetricWindDirection:

		if rawUnit != "deg" && rawUnit != "°" {
			return 0, "", ErrUnsupportedUnit
		}

		if value < 0 || value > 360 {
			return 0, "", ErrOutOfRange
		}

		if value == 360 {
			value = 0
		}

	case domain.MetricNoise:

		if rawUnit != "dBA" {
			return 0, "", ErrUnsupportedUnit
		}

	default:
		return 0, "", ErrInvalidMetric
	}

	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, "", ErrInvalidValue
	}

	return value, unit, nil
}

func isMicrogramUnit(unit string) bool {

	switch unit {

	case "ug/m3", "µg/m³", "μg/m³":
		return true

	default:
		return false
	}
}
