package query

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

const latestProject = `{"catalogVersion":"latest-test-v1","t0":"2026-12-22T18:30:00Z","boundaryVersion":null,
"stations":[{"id":"OAQ:999999","sourceLocationId":999999,"name":"Fictional latest-hour station","provider":"OpenAQ",
"enabled":true,"inventoryVerified":true,"licenceApproved":true,"mappingStatus":"PENDING",
"references":{"pm25":{"sensorId":"OAQ-SENSOR:999999","staleAfterSeconds":10800,"minimumWindowCoverage":0.75}}}],
"sensors":[{"id":"OAQ-SENSOR:999999","stationId":"OAQ:999999","sourceSensorId":999999,"sourceParameterId":2,
"sourceParameterName":"pm25","metric":"pm25","rawUnit":"ug/m3","enabled":true,"metadataVerified":true,"licenceApproved":true}]}`

// fakeHours answers every requested window from a map keyed by hour start.
type fakeHours map[time.Time]ports.HourRead

func (f fakeHours) ReadHours(_ context.Context, windows []domain.DirtyHour) ([]ports.HourRead, error) {
	out := make([]ports.HourRead, len(windows))
	for i, window := range windows {
		if status, ok := f[window.HourStart.UTC()]; ok {
			status.Bucket.Window = window
			out[i] = status
		}
	}
	return out, nil
}

func validHour(start time.Time, value float64) ports.HourRead {
	measured := start.Add(45 * time.Minute)
	return ports.HourRead{Found: true, Bucket: domain.HourBucket{
		Value: &value, Unit: "ug/m3", Quality: domain.QualityValid, CoveredSeconds: 3600, ExpectedSeconds: 3600,
		CoverageFraction: 1, ValidSampleCount: 4, LatestMeasuredAt: &measured, PolicyVersion: "test-v1", InputFingerprint: "fp",
	}}
}

func latestService(t *testing.T, now time.Time, hours fakeHours) *Service {
	t.Helper()
	project, err := catalog.LoadProject(strings.NewReader(latestProject))
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewCatalogService(project, hours, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func latestReading(t *testing.T, service *Service, window time.Duration) (value *float64, quality domain.Quality, start time.Time, reason string) {
	t.Helper()
	response, err := service.Overview(context.Background(), domain.DatasetLive, "OAQ:999999", domain.MetricPM25, window, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, metric := range response.StationMetrics {
		if metric.StationID != "OAQ:999999" {
			continue
		}
		if metric.Reason != nil {
			reason = *metric.Reason
		}
		if metric.Reading == nil {
			return nil, "", time.Time{}, reason
		}
		return metric.Reading.Value, metric.Reading.Quality, *metric.Reading.PeriodStart, reason
	}
	t.Fatal("station missing from overview")
	return
}

func TestLatestHourSkipsUnpublishedHours(t *testing.T) {
	// 06:31Z: the 05:30-06:30 hour is still empty upstream; 04:30-05:30 has a value.
	now := time.Date(2026, 12, 23, 6, 31, 0, 0, time.UTC)
	hour := time.Date(2026, 12, 23, 4, 30, 0, 0, time.UTC)
	service := latestService(t, now, fakeHours{hour: validHour(hour, 61.5), hour.Add(-time.Hour): validHour(hour.Add(-time.Hour), 65.5)})
	value, quality, start, _ := latestReading(t, service, time.Hour)
	if value == nil || *value != 61.5 || quality != domain.QualityValid || !start.Equal(hour) {
		t.Fatalf("expected the 04:30 hour as VALID 61.5, got value=%v quality=%s start=%s", value, quality, start)
	}
}

func TestLatestHourMarksOldValuesStale(t *testing.T) {
	now := time.Date(2026, 12, 23, 6, 31, 0, 0, time.UTC)
	hour := time.Date(2026, 12, 23, 1, 30, 0, 0, time.UTC) // measured 02:15, over three hours ago
	service := latestService(t, now, fakeHours{hour: validHour(hour, 40)})
	value, quality, _, reason := latestReading(t, service, time.Hour)
	if value == nil || quality != domain.QualityStale || reason != "STALE" {
		t.Fatalf("expected a STALE reading, got value=%v quality=%s reason=%s", value, quality, reason)
	}
}

func TestLatestHourIsBoundedAndHonest(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 31, 0, 0, time.UTC)
	tooOld := time.Date(2026, 12, 23, 5, 30, 0, 0, time.UTC) // just beyond the six-hour lookback
	service := latestService(t, now, fakeHours{tooOld: validHour(tooOld, 40)})
	value, _, _, reason := latestReading(t, service, time.Hour)
	if value != nil || reason != "NO_DATA" {
		t.Fatalf("expected no reading past the lookback, got value=%v reason=%s", value, reason)
	}
}

func TestLatestHourNeverReachesBeforeT0(t *testing.T) {
	now := time.Date(2026, 12, 22, 20, 31, 0, 0, time.UTC) // T0 is 18:30Z
	beforeT0 := time.Date(2026, 12, 22, 17, 30, 0, 0, time.UTC)
	service := latestService(t, now, fakeHours{beforeT0: validHour(beforeT0, 40)})
	if value, _, _, _ := latestReading(t, service, time.Hour); value != nil {
		t.Fatalf("a reading before T0 was returned: %v", *value)
	}
}

func TestWiderWindowsKeepTheirMeaning(t *testing.T) {
	now := time.Date(2026, 12, 23, 6, 31, 0, 0, time.UTC)
	hour := time.Date(2026, 12, 23, 4, 30, 0, 0, time.UTC)
	service := latestService(t, now, fakeHours{hour: validHour(hour, 61.5)})
	if value, _, _, reason := latestReading(t, service, 6*time.Hour); value != nil || reason != "INSUFFICIENT_COVERAGE" {
		t.Fatalf("6h window changed meaning: value=%v reason=%s", value, reason)
	}
}

const aqiProject = `{"catalogVersion":"aqi-test-v1","t0":"2026-12-22T18:30:00Z","boundaryVersion":null,
"stations":[{"id":"OAQ:999999","sourceLocationId":999999,"name":"Fictional AQI station","provider":"OpenAQ",
"enabled":true,"inventoryVerified":true,"licenceApproved":true,"mappingStatus":"PENDING","references":{
"pm25":{"sensorId":"OAQ-SENSOR:1","staleAfterSeconds":10800,"minimumWindowCoverage":0.75},
"pm10":{"sensorId":"OAQ-SENSOR:2","staleAfterSeconds":10800,"minimumWindowCoverage":0.75},
"no2":{"sensorId":"OAQ-SENSOR:3","staleAfterSeconds":10800,"minimumWindowCoverage":0.75}}}],
"sensors":[
{"id":"OAQ-SENSOR:1","stationId":"OAQ:999999","sourceSensorId":1,"sourceParameterId":2,"sourceParameterName":"pm25","metric":"pm25","rawUnit":"ug/m3","enabled":true,"metadataVerified":true,"licenceApproved":true},
{"id":"OAQ-SENSOR:2","stationId":"OAQ:999999","sourceSensorId":2,"sourceParameterId":1,"sourceParameterName":"pm10","metric":"pm10","rawUnit":"ug/m3","enabled":true,"metadataVerified":true,"licenceApproved":true},
{"id":"OAQ-SENSOR:3","stationId":"OAQ:999999","sourceSensorId":3,"sourceParameterId":7,"sourceParameterName":"no2","metric":"no2","rawUnit":"ug/m3","enabled":true,"metadataVerified":true,"licenceApproved":true}]}`

// sensorHours answers by sensor and hour, so several pollutants can differ.
type sensorHours map[string]map[time.Time]ports.HourRead

func (f sensorHours) ReadHours(_ context.Context, windows []domain.DirtyHour) ([]ports.HourRead, error) {
	out := make([]ports.HourRead, len(windows))
	for i, window := range windows {
		if status, ok := f[window.SensorID][window.HourStart.UTC()]; ok {
			status.Bucket.Window = window
			out[i] = status
		}
	}
	return out, nil
}

func aqiOverview(t *testing.T, now time.Time, hours sensorHours) (value *float64, category, dominant, reason string) {
	t.Helper()
	project, err := catalog.LoadProject(strings.NewReader(aqiProject))
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewCatalogService(project, hours, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	response, err := service.Overview(context.Background(), domain.DatasetLive, "", domain.MetricAQI, time.Hour, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, metric := range response.StationMetrics {
		if metric.StationID != "OAQ:999999" {
			continue
		}
		if metric.Reason != nil {
			reason = *metric.Reason
		}
		if metric.Reading != nil {
			value, category = metric.Reading.Value, *metric.Reading.Category
			dominant = string(*metric.Reading.DominantPollutant)
		}
		return
	}
	t.Fatal("station missing")
	return
}

func fill(first time.Time, count int, value float64) map[time.Time]ports.HourRead {
	out := map[time.Time]ports.HourRead{}
	for i := 0; i < count; i++ {
		hour := first.Add(time.Duration(i) * time.Hour)
		out[hour] = validHour(hour, value)
	}
	return out
}

func TestOverviewComputesTheCPCBAQI(t *testing.T) {
	now := time.Date(2026, 12, 23, 18, 31, 0, 0, time.UTC) // window 18:30Z-18:30Z, 24 hours
	first := time.Date(2026, 12, 22, 18, 30, 0, 0, time.UTC)
	value, category, dominant, reason := aqiOverview(t, now, sensorHours{
		"OAQ-SENSOR:1": fill(first, 20, 75), "OAQ-SENSOR:2": fill(first, 20, 80), "OAQ-SENSOR:3": fill(first, 20, 30),
	})
	if value == nil || *value != 150 || category != "Moderate" || dominant != "pm25" {
		t.Fatalf("expected AQI 150 Moderate from PM2.5, got %v %s %s reason=%s", value, category, dominant, reason)
	}
}

func TestOverviewAQINeedsSixteenHours(t *testing.T) {
	now := time.Date(2026, 12, 23, 6, 31, 0, 0, time.UTC) // only 12 hours since T0
	first := time.Date(2026, 12, 22, 18, 30, 0, 0, time.UTC)
	value, _, _, reason := aqiOverview(t, now, sensorHours{
		"OAQ-SENSOR:1": fill(first, 12, 75), "OAQ-SENSOR:2": fill(first, 12, 80), "OAQ-SENSOR:3": fill(first, 12, 30),
	})
	if value != nil || reason != "INSUFFICIENT_HISTORY" {
		t.Fatalf("expected no AQI before 16 hours of history, got %v reason=%s", value, reason)
	}
}
