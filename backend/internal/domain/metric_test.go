package domain

import "testing"

func TestCanonicalUnits(t *testing.T) {

	tests := map[Metric]Unit{
		MetricPM25:          UnitMicrogramPerCubicMeter,
		MetricPM10:          UnitMicrogramPerCubicMeter,
		MetricCO:            UnitMicrogramPerCubicMeter,
		MetricNO:            UnitMicrogramPerCubicMeter,
		MetricNO2:           UnitMicrogramPerCubicMeter,
		MetricO3:            UnitMicrogramPerCubicMeter,
		MetricSO2:           UnitMicrogramPerCubicMeter,
		MetricNOx:           UnitPPB,
		MetricTemperature:   UnitCelsius,
		MetricHumidity:      UnitPercent,
		MetricWindSpeed:     UnitMetersPerSecond,
		MetricWindDirection: UnitDegrees,
		MetricNoise:         UnitDBA,
		MetricAQI:           UnitIndex,
	}

	for metric, expected := range tests {

		t.Run(string(metric), func(t *testing.T) {

			unit, exists := metric.CanonicalUnit()

			if !exists || unit != expected {
				t.Errorf(
					"expected unit %s, got %s",
					expected,
					unit,
				)
			}
		})
	}
}

func TestUnknownMetric(t *testing.T) {

	metric := Metric("unknown")

	if _, exists := metric.CanonicalUnit(); exists {
		t.Error("unknown metric must not have a canonical unit")
	}
}

func TestRawMetric(t *testing.T) {

	if !MetricPM25.IsRawMetric() {
		t.Error("PM2.5 must be a raw metric")
	}

	if MetricAQI.IsRawMetric() {
		t.Error("AQI must not be a raw metric")
	}

	if Metric("unknown").IsRawMetric() {
		t.Error("unknown metric must not be a raw metric")
	}
}
