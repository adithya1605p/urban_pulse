package aggregate

import (
	"math"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

// AQIMethodVersion identifies the CPCB National Air Quality Index (2014)
// implementation below. Change it whenever the rules change.
const AQIMethodVersion = "cpcb-naqi-2014-v1"

// AQI rules from the CPCB National AQI: PM10, PM2.5, NO2 and SO2 use a 24-hour
// average that needs at least 16 hourly values; CO and O3 use the maximum
// 8-hour average in the same 24 hours (each 8-hour average here needs at least
// 6 hourly values). The index is the worst sub-index, and needs at least three
// pollutants, one of them PM2.5 or PM10. NH3 and Pb are not measured.
const (
	AQIWindow        = 24 * time.Hour
	aqiMinDailyHours = 16
	aqiEightHours    = 8
	aqiMinEightHours = 6
	aqiMinPollutants = 3
)

// AQIPollutants lists the measured pollutants in a stable order.
var AQIPollutants = []domain.Metric{
	domain.MetricPM25, domain.MetricPM10, domain.MetricNO2, domain.MetricSO2, domain.MetricCO, domain.MetricO3,
}

var aqiCategories = []string{"Good", "Satisfactory", "Moderate", "Poor", "Very poor", "Severe"}

// Concentration upper bounds (µg/m³) for Good … Very poor; Severe is open-ended.
// CO is converted from the CPCB mg/m³ table.
var aqiBreakpoints = map[domain.Metric][5]float64{
	domain.MetricPM10: {50, 100, 250, 350, 430},
	domain.MetricPM25: {30, 60, 90, 120, 250},
	domain.MetricNO2:  {40, 80, 180, 280, 400},
	domain.MetricSO2:  {40, 80, 380, 800, 1600},
	domain.MetricCO:   {1000, 2000, 10000, 17000, 34000},
	domain.MetricO3:   {50, 100, 168, 208, 748},
}

var aqiIndexBounds = [6]float64{50, 100, 200, 300, 400, 500}

// SubIndex maps a concentration to its CPCB sub-index by linear interpolation
// inside its band. Above the Severe threshold the Very poor slope continues,
// capped at 500.
func SubIndex(metric domain.Metric, concentration float64) (float64, bool) {
	bounds, ok := aqiBreakpoints[metric]
	if !ok || concentration < 0 || math.IsNaN(concentration) || math.IsInf(concentration, 0) {
		return 0, false
	}
	lowC, lowI := 0.0, 0.0
	for band, highC := range bounds {
		if concentration <= highC {
			return lowI + (aqiIndexBounds[band]-lowI)*(concentration-lowC)/(highC-lowC), true
		}
		lowC, lowI = highC, aqiIndexBounds[band]
	}
	slope := (aqiIndexBounds[4] - aqiIndexBounds[3]) / (bounds[4] - bounds[3])
	return math.Min(500, aqiIndexBounds[4]+slope*(concentration-bounds[4])), true
}

// AQICategory names the CPCB category for an index value.
func AQICategory(index float64) string {
	for band, bound := range aqiIndexBounds {
		if index <= bound {
			return aqiCategories[band]
		}
	}
	return aqiCategories[len(aqiCategories)-1]
}

// AQIHour is one hourly value of one pollutant; Value is nil when the hour has
// no valid reading.
type AQIHour struct {
	Value      *float64
	MeasuredAt *time.Time
}

type AQIResult struct {
	Value          *float64
	Category       string
	Dominant       domain.Metric
	SubIndices     map[domain.Metric]float64
	LatestMeasured *time.Time
	Reason         string
}

// ComputeAQI takes, per pollutant, the hourly values of one 24-hour window in
// time order and returns the index or the reason it cannot be computed.
func ComputeAQI(hours map[domain.Metric][]AQIHour) AQIResult {
	result := AQIResult{SubIndices: map[domain.Metric]float64{}}
	hasPM := false
	for _, metric := range AQIPollutants {
		series := hours[metric]
		var concentration float64
		var ok bool
		if metric == domain.MetricCO || metric == domain.MetricO3 {
			concentration, ok = maxEightHour(series)
		} else {
			concentration, ok = dailyAverage(series)
		}
		if !ok {
			continue
		}
		index, ok := SubIndex(metric, concentration)
		if !ok {
			continue
		}
		result.SubIndices[metric] = index
		if metric == domain.MetricPM25 || metric == domain.MetricPM10 {
			hasPM = true
		}
		if result.Value == nil || index > *result.Value {
			value := index
			result.Value, result.Dominant = &value, metric
		}
		for _, hour := range series {
			if hour.Value != nil && hour.MeasuredAt != nil && (result.LatestMeasured == nil || hour.MeasuredAt.After(*result.LatestMeasured)) {
				latest := hour.MeasuredAt.UTC()
				result.LatestMeasured = &latest
			}
		}
	}
	if len(result.SubIndices) < aqiMinPollutants || !hasPM {
		return AQIResult{Reason: "INSUFFICIENT_COVERAGE"}
	}
	rounded := math.Round(*result.Value)
	result.Value = &rounded
	result.Category = AQICategory(rounded)
	return result
}

func dailyAverage(series []AQIHour) (float64, bool) {
	var sum float64
	count := 0
	for _, hour := range series {
		if hour.Value != nil {
			sum += *hour.Value
			count++
		}
	}
	if count < aqiMinDailyHours {
		return 0, false
	}
	return sum / float64(count), true
}

func maxEightHour(series []AQIHour) (float64, bool) {
	best, found := 0.0, false
	for end := aqiEightHours; end <= len(series); end++ {
		var sum float64
		count := 0
		for _, hour := range series[end-aqiEightHours : end] {
			if hour.Value != nil {
				sum += *hour.Value
				count++
			}
		}
		if count >= aqiMinEightHours && (!found || sum/float64(count) > best) {
			best, found = sum/float64(count), true
		}
	}
	return best, found
}
