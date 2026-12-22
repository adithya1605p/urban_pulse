package ingestion

import (
	"errors"
	"math"
	"testing"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

func TestNormalizeValue(t *testing.T) {

	tests := []struct {
		name     string
		metric   domain.Metric
		value    float64
		rawUnit  string
		expected float64
		wantUnit domain.Unit
		wantErr  error
	}{
		{
			name:     "carbon monoxide",
			metric:   domain.MetricCO,
			value:    2,
			rawUnit:  "mg/m3",
			expected: 2000,
			wantUnit: domain.UnitMicrogramPerCubicMeter,
		},
		{
			name:     "wind speed",
			metric:   domain.MetricWindSpeed,
			value:    36,
			rawUnit:  "km/h",
			expected: 10,
			wantUnit: domain.UnitMetersPerSecond,
		},
		{
			name:     "fahrenheit conversion",
			metric:   domain.MetricTemperature,
			value:    86,
			rawUnit:  "°F",
			expected: 30,
			wantUnit: domain.UnitCelsius,
		},
		{
			name:     "OpenAQ temperature in Celsius",
			metric:   domain.MetricTemperature,
			value:    29.5,
			rawUnit:  "c",
			expected: 29.5,
			wantUnit: domain.UnitCelsius,
		},
		{
			name:     "negative temperature",
			metric:   domain.MetricTemperature,
			value:    -5,
			rawUnit:  "degC",
			expected: -5,
			wantUnit: domain.UnitCelsius,
		},
		{
			name:     "direction wrap",
			metric:   domain.MetricWindDirection,
			value:    360,
			rawUnit:  "deg",
			expected: 0,
			wantUnit: domain.UnitDegrees,
		},
		{
			name:     "valid zero PM25",
			metric:   domain.MetricPM25,
			value:    0,
			rawUnit:  "ug/m3",
			expected: 0,
			wantUnit: domain.UnitMicrogramPerCubicMeter,
		},
		{
			name:     "unicode unit",
			metric:   domain.MetricPM25,
			value:    25,
			rawUnit:  "µg/m³",
			expected: 25,
			wantUnit: domain.UnitMicrogramPerCubicMeter,
		},
		{
			name:    "negative pollutant",
			metric:  domain.MetricPM25,
			value:   -10,
			rawUnit: "ug/m3",
			wantErr: ErrOutOfRange,
		},
		{
			name:    "invalid humidity",
			metric:  domain.MetricHumidity,
			value:   125,
			rawUnit: "%",
			wantErr: ErrOutOfRange,
		},
		{
			name:    "invalid direction",
			metric:  domain.MetricWindDirection,
			value:   361,
			rawUnit: "deg",
			wantErr: ErrOutOfRange,
		},
		{
			name:    "unsupported source unit",
			metric:  domain.MetricPM25,
			value:   25,
			rawUnit: "unknown",
			wantErr: ErrUnsupportedUnit,
		},
		{
			name:    "not a number",
			metric:  domain.MetricPM25,
			value:   math.NaN(),
			rawUnit: "ug/m3",
			wantErr: ErrInvalidValue,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			value, unit, err := NormalizeValue(
				tt.metric,
				tt.value,
				tt.rawUnit,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if tt.wantErr != nil {
				return
			}

			if math.Abs(value-tt.expected) > 0.000001 ||
				unit != tt.wantUnit {

				t.Errorf(
					"expected %f %s, got %f %s",
					tt.expected,
					tt.wantUnit,
					value,
					unit,
				)
			}
		})
	}
}
