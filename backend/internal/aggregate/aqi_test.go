package aggregate

import (
	"math"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

func TestSubIndexMatchesCPCBBreakpoints(t *testing.T) {
	cases := []struct {
		metric domain.Metric
		value  float64
		want   float64
	}{
		{domain.MetricPM25, 0, 0},
		{domain.MetricPM25, 30, 50},
		{domain.MetricPM25, 60, 100},
		{domain.MetricPM25, 75, 150},
		{domain.MetricPM25, 250, 400},
		{domain.MetricPM10, 100, 100},
		{domain.MetricPM10, 175, 150},
		{domain.MetricNO2, 80, 100},
		{domain.MetricSO2, 380, 200},
		{domain.MetricCO, 2000, 100},
		{domain.MetricO3, 208, 300},
	}
	for _, c := range cases {
		got, ok := SubIndex(c.metric, c.value)
		if !ok || math.Abs(got-c.want) > 1e-9 {
			t.Errorf("SubIndex(%s, %v) = %v, want %v", c.metric, c.value, got, c.want)
		}
	}
	if got, _ := SubIndex(domain.MetricPM25, 10000); got != 500 {
		t.Errorf("severe values must cap at 500, got %v", got)
	}
	if _, ok := SubIndex(domain.MetricTemperature, 20); ok {
		t.Error("temperature has no sub-index")
	}
	if _, ok := SubIndex(domain.MetricPM25, -1); ok {
		t.Error("negative concentrations must be rejected")
	}
}

func TestAQICategories(t *testing.T) {
	for index, want := range map[float64]string{0: "Good", 50: "Good", 51: "Satisfactory", 150: "Moderate", 250: "Poor", 350: "Very poor", 450: "Severe"} {
		if got := AQICategory(index); got != want {
			t.Errorf("AQICategory(%v) = %s, want %s", index, got, want)
		}
	}
}

func series(hours int, value float64) []AQIHour {
	out := make([]AQIHour, 24)
	base := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	for i := 24 - hours; i < 24; i++ {
		v, at := value, base.Add(time.Duration(i)*time.Hour)
		out[i] = AQIHour{Value: &v, MeasuredAt: &at}
	}
	return out
}

func TestComputeAQITakesTheWorstSubIndex(t *testing.T) {
	result := ComputeAQI(map[domain.Metric][]AQIHour{
		domain.MetricPM25: series(20, 75), // 150
		domain.MetricPM10: series(20, 80), // 80
		domain.MetricNO2:  series(20, 30), // 37.5
		domain.MetricO3:   series(8, 60),  // 60
	})
	if result.Value == nil || *result.Value != 150 || result.Dominant != domain.MetricPM25 || result.Category != "Moderate" {
		t.Fatalf("unexpected AQI: %+v", result)
	}
	if len(result.SubIndices) != 4 || result.LatestMeasured == nil {
		t.Fatalf("expected four sub-indices and a measurement time: %+v", result)
	}
}

func TestComputeAQIRequiresSixteenHoursAndThreePollutantsWithPM(t *testing.T) {
	short := ComputeAQI(map[domain.Metric][]AQIHour{
		domain.MetricPM25: series(15, 75), domain.MetricPM10: series(15, 80), domain.MetricNO2: series(15, 30),
	})
	if short.Value != nil || short.Reason != "INSUFFICIENT_COVERAGE" {
		t.Fatalf("15 hours must not produce a 24-hour index: %+v", short)
	}
	noPM := ComputeAQI(map[domain.Metric][]AQIHour{
		domain.MetricNO2: series(20, 30), domain.MetricSO2: series(20, 30), domain.MetricO3: series(8, 60), domain.MetricCO: series(8, 900),
	})
	if noPM.Value != nil {
		t.Fatalf("an index without PM2.5 or PM10 is not allowed: %+v", noPM)
	}
	two := ComputeAQI(map[domain.Metric][]AQIHour{domain.MetricPM25: series(20, 75), domain.MetricPM10: series(20, 80)})
	if two.Value != nil {
		t.Fatalf("two pollutants are not enough: %+v", two)
	}
}

func TestEightHourMaximumNeedsSixHours(t *testing.T) {
	if _, ok := maxEightHour(series(5, 60)); ok {
		t.Fatal("five hours cannot form an 8-hour average")
	}
	hours := series(24, 10)
	for i := 10; i < 18; i++ {
		v := 90.0
		hours[i].Value = &v
	}
	if got, ok := maxEightHour(hours); !ok || got != 90 {
		t.Fatalf("expected an 8-hour maximum of 90, got %v %v", got, ok)
	}
}
