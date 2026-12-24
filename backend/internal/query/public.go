package query

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"sort"
	"strings"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/aggregate"
	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/clock"
	"github.com/adithya1605p/urban_pulse/internal/contracts/httpdto"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

var (
	ErrInvalidDataset   = errors.New("invalid public dataset")
	ErrInvalidMetric    = errors.New("invalid public metric")
	ErrInvalidWindow    = errors.New("invalid public window")
	ErrInvalidTimestamp = errors.New("invalid public timestamp")
	ErrRunRequired      = errors.New("demo run ID is required")
	ErrStationNotFound  = errors.New("station not found")
	ErrDemoUnavailable  = errors.New("public demo runs are unavailable")
	ErrHourRead         = errors.New("hourly data unavailable")
)

type Station struct {
	ID               string
	Name             string
	Provider         string
	Latitude         *float64
	Longitude        *float64
	CoordinateSource string
	WardID           string
	MappingStatus    string
	InventoryStatus  string
	Enabled          bool
	Verified         bool
	References       map[domain.Metric]catalog.Reference
	BoundaryVersion  string
}

type Service struct {
	stations        []Station
	hours           ports.HourReader
	now             func() time.Time
	t0              time.Time
	boundaryVersion string
	seedCount       int
}

func NewService(stations []Station, hours ports.HourReader, now func() time.Time) (*Service, error) {
	if now == nil {
		now = time.Now
	}
	if len(stations) == 0 || len(stations) > ports.MaxOverviewStations {
		return nil, errors.New("invalid query catalog size")
	}
	copyStations := make([]Station, len(stations))
	copy(copyStations, stations)
	for i := range copyStations {
		if copyStations[i].ID == "" || copyStations[i].Name == "" || copyStations[i].Provider == "" {
			return nil, errors.New("query catalog contains invalid station")
		}
		copyStations[i].References = maps.Clone(copyStations[i].References)
		copyStations[i].Latitude = cloneFloat(copyStations[i].Latitude)
		copyStations[i].Longitude = cloneFloat(copyStations[i].Longitude)
	}
	sort.Slice(copyStations, func(i, j int) bool { return copyStations[i].ID < copyStations[j].ID })
	for i := 1; i < len(copyStations); i++ {
		if copyStations[i-1].ID == copyStations[i].ID {
			return nil, errors.New("duplicate query station")
		}
	}
	return &Service{stations: copyStations, hours: hours, now: now, seedCount: len(stations)}, nil
}

func ParseDataset(value string) (domain.Dataset, error) {
	if value == "" {
		return domain.DatasetLive, nil
	}
	dataset := domain.Dataset(strings.ToUpper(value))
	if dataset != domain.DatasetLive && dataset != domain.DatasetDemo {
		return "", ErrInvalidDataset
	}
	return dataset, nil
}

func ParseMetric(value string) (domain.Metric, error) {
	if value == "" {
		return domain.MetricAQI, nil
	}
	metric := domain.Metric(strings.ToLower(value))
	if metric != domain.MetricAQI && !metric.IsRawMetric() {
		return "", ErrInvalidMetric
	}
	return metric, nil
}

func ParseWindow(value string) (time.Duration, error) {
	if value == "" {
		return time.Hour, nil
	}
	switch strings.ToLower(value) {
	case "1h":
		return time.Hour, nil
	case "6h":
		return 6 * time.Hour, nil
	case "24h":
		return 24 * time.Hour, nil
	case "7d":
		return 7 * 24 * time.Hour, nil
	default:
		return 0, ErrInvalidWindow
	}
}

func ParseUTC(value string) (time.Time, error) {
	parsed, err := clock.ParseUTC(value)
	if err != nil {
		return time.Time{}, ErrInvalidTimestamp
	}
	return parsed, nil
}

func (s *Service) Stations(ctx context.Context, dataset domain.Dataset, runIDs ...string) (httpdto.StationsResponse, error) {
	runID := ""
	if len(runIDs) > 0 {
		runID = runIDs[0]
	}
	if err := validateDatasetRun(dataset, runID); err != nil {
		return httpdto.StationsResponse{}, err
	}
	if err := ctx.Err(); err != nil {
		return httpdto.StationsResponse{}, err
	}
	asOf := s.now().UTC()
	result := make([]httpdto.Station, 0, len(s.stations))
	for _, station := range s.stations {
		result = append(result, s.stationDTO(station, dataset))
	}
	return httpdto.StationsResponse{Dataset: dataset, Stations: result, AsOf: &asOf}, nil
}

func (s *Service) Overview(ctx context.Context, dataset domain.Dataset, stationID string, metric domain.Metric, window time.Duration, runID string) (httpdto.OverviewResponse, error) {
	if err := validateDatasetRun(dataset, runID); err != nil {
		return httpdto.OverviewResponse{}, err
	}
	if err := ctx.Err(); err != nil {
		return httpdto.OverviewResponse{}, err
	}
	unit, ok := metric.CanonicalUnit()
	if !ok || metric == domain.MetricNoise {
		return httpdto.OverviewResponse{}, ErrInvalidMetric
	}
	if window != time.Hour && window != 6*time.Hour && window != 24*time.Hour && window != 7*24*time.Hour {
		return httpdto.OverviewResponse{}, ErrInvalidWindow
	}
	if stationID != "" {
		if _, found := s.findStation(stationID); !found {
			return httpdto.OverviewResponse{}, ErrStationNotFound
		}
	}
	now := s.now().UTC()
	end, err := clock.ISTHourStart(now)
	if err != nil {
		return httpdto.OverviewResponse{}, err
	}
	start := end.Add(-window)
	// The 1h view shows each station's latest completed hour that has a value,
	// looking back at most latestLookback. Sources publish late, so the hour
	// ending now is usually still empty. The reading carries its own period
	// and is marked STALE past the reference's staleAfterSeconds.
	latest := window == time.Hour && metric.IsRawMetric()
	readStart := start
	if latest && !s.t0.IsZero() {
		readStart = maxTime(end.Add(-latestLookback), s.t0)
		if readStart.After(start) {
			readStart = start
		}
	}
	isAQI := metric == domain.MetricAQI
	if isAQI {
		start = end.Add(-aggregate.AQIWindow)
		readStart = maxTime(start, s.t0)
	}
	hoursPerStation := int(end.Sub(readStart) / time.Hour)
	aqiOffsets := make(map[string]map[domain.Metric]int)
	offsets := make(map[string]int)
	var keys []domain.DirtyHour
	if s.hours != nil && metric.IsRawMetric() && !s.t0.IsZero() && !start.Before(s.t0) {
		for _, station := range s.stations {
			if reference, exists := station.References[metric]; exists {
				offsets[station.ID] = len(keys)
				keys = appendHourKeys(keys, reference.SensorID, metric, readStart, end)
			}
		}
	}
	if isAQI && s.hours != nil && !s.t0.IsZero() && readStart.Before(end) {
		for _, station := range s.stations {
			for _, pollutant := range aggregate.AQIPollutants {
				if reference, exists := station.References[pollutant]; exists {
					if aqiOffsets[station.ID] == nil {
						aqiOffsets[station.ID] = make(map[domain.Metric]int)
					}
					aqiOffsets[station.ID][pollutant] = len(keys)
					keys = appendHourKeys(keys, reference.SensorID, pollutant, readStart, end)
				}
			}
		}
	}
	statuses, err := s.readHours(ctx, keys)
	if err != nil {
		return httpdto.OverviewResponse{}, err
	}
	stations := make([]httpdto.Station, 0, len(s.stations))
	metrics := make([]httpdto.StationMetric, 0, len(s.stations))
	var selected *httpdto.Station
	readings := []httpdto.Reading{}
	for _, station := range s.stations {
		dto := s.stationDTO(station, dataset)
		var hourly []ports.HourRead
		if offset, exists := offsets[station.ID]; exists {
			hourly = statuses[offset : offset+hoursPerStation]
		}
		var reading *httpdto.Reading
		var reason string
		if isAQI {
			series := make(map[domain.Metric][]ports.HourRead)
			for pollutant, offset := range aqiOffsets[station.ID] {
				series[pollutant] = statuses[offset : offset+hoursPerStation]
			}
			reading, reason = s.aqiMetric(station, start, end, now, series)
		} else if latest && len(hourly) > 0 {
			reading, reason = s.latestHour(station, metric, end, now, hourly)
		} else {
			reading, reason = s.windowMetric(station, metric, start, end, now, hourly)
		}
		item := httpdto.StationMetric{StationID: station.ID, Reading: reading}
		if reason != "" {
			item.Reason = stringPtr(reason)
		}
		if reading != nil {
			dto.LastMeasuredAt = reading.MeasuredAt
			if reading.Quality == domain.QualityValid && dto.WardID != nil {
				dto.Coverage = "MEASURED_AT_STATION"
			}
		}
		metrics = append(metrics, item)
		stations = append(stations, dto)
		if station.ID == stationID {
			selected = &dto
			if reading != nil {
				readings = append(readings, *reading)
			}
		}
	}
	coverage := s.coverage(metrics, now)
	coverage.WindowStart, coverage.WindowEnd = &start, &end
	legend := httpdto.Legend{Metric: metric, Unit: unit, Dataset: dataset, ScaleKind: "NONE"}
	legend.Bins = []any{}
	return httpdto.OverviewResponse{
		Dataset: dataset, ServerTime: now, Stations: stations, Selected: selected,
		Readings: readings, StationMetrics: metrics, Coverage: coverage,
		Advisories: []any{}, Legend: legend,
	}, nil
}

func (s *Service) History(ctx context.Context, dataset domain.Dataset, stationID string, metric domain.Metric, window time.Duration, runID string) (httpdto.HistoryResponse, error) {
	if err := validateDatasetRun(dataset, runID); err != nil {
		return httpdto.HistoryResponse{}, err
	}
	now := s.now().UTC()
	end, err := clock.ISTHourStart(now)
	if err != nil {
		return httpdto.HistoryResponse{}, err
	}
	start := end.Add(-window)
	return s.historyRange(ctx, dataset, stationID, metric, start, end)
}

func (s *Service) HistoryRange(ctx context.Context, dataset domain.Dataset, stationID string, metric domain.Metric, start, end time.Time, runID string) (httpdto.HistoryResponse, error) {
	if err := validateDatasetRun(dataset, runID); err != nil {
		return httpdto.HistoryResponse{}, err
	}
	return s.historyRange(ctx, dataset, stationID, metric, start, end)
}

func (s *Service) historyRange(ctx context.Context, dataset domain.Dataset, stationID string, metric domain.Metric, start, end time.Time) (httpdto.HistoryResponse, error) {
	if err := ctx.Err(); err != nil {
		return httpdto.HistoryResponse{}, err
	}
	station, found := s.findStation(stationID)
	if !found {
		return httpdto.HistoryResponse{}, ErrStationNotFound
	}
	unit, ok := metric.CanonicalUnit()
	if !ok || metric == domain.MetricAQI || metric == domain.MetricNoise {
		return httpdto.HistoryResponse{}, ErrInvalidMetric
	}
	start = start.UTC()
	end = end.UTC()
	if start.IsZero() || end.IsZero() || !start.Before(end) || end.Sub(start) > ports.MaxHistoryHours*time.Hour {
		return httpdto.HistoryResponse{}, ErrInvalidWindow
	}
	startAligned, err := clock.IsISTHourBoundary(start)
	if err != nil || !startAligned {
		return httpdto.HistoryResponse{}, ErrInvalidWindow
	}
	endAligned, err := clock.IsISTHourBoundary(end)
	if err != nil || !endAligned {
		return httpdto.HistoryResponse{}, ErrInvalidWindow
	}
	now := s.now().UTC()
	latestComplete, err := clock.ISTHourStart(now)
	if err != nil || end.After(latestComplete) {
		return httpdto.HistoryResponse{}, ErrInvalidWindow
	}
	points := make([]httpdto.ReadingPoint, 0, int(end.Sub(start)/time.Hour))
	reference, exists := station.References[metric]
	var keys []domain.DirtyHour
	if exists && s.hours != nil && !s.t0.IsZero() {
		keys = appendHourKeys(nil, reference.SensorID, metric, maxTime(start, s.t0), end)
	}
	statuses, err := s.readHours(ctx, keys)
	if err != nil {
		return httpdto.HistoryResponse{}, err
	}
	index := 0
	for hour := start; hour.Before(end); hour = hour.Add(time.Hour) {
		pointStart := hour.UTC()
		pointEnd := hour.Add(time.Hour).UTC()
		point := httpdto.ReadingPoint{PeriodStart: pointStart, PeriodEnd: pointEnd}
		switch {
		case !s.t0.IsZero() && hour.Before(s.t0):
			point.Reason = stringPtr("INSUFFICIENT_HISTORY")
		case !exists || s.t0.IsZero():
			point.Reason = stringPtr("METADATA_PENDING")
		default:
			if s.hours == nil {
				return httpdto.HistoryResponse{}, ErrHourRead
			}
			status := statuses[index]
			index++
			if status.Dirty {
				point.Reason = stringPtr("RECOMPUTATION_PENDING")
			} else if !status.Found {
				point.Reason = stringPtr("NO_DATA")
			} else {
				point.Reading = hourDTO(status.Bucket, station, metric)
			}
		}
		points = append(points, point)
	}
	return httpdto.HistoryResponse{Dataset: dataset, StationID: stationID, Metric: metric, Unit: unit, PeriodStart: start.UTC(), PeriodEnd: end.UTC(), Points: points}, nil
}

// aqiMetric computes the CPCB National AQI for one station over the 24 hours
// ending at end, from the hourly values already read for each pollutant.
func (s *Service) aqiMetric(station Station, start, end, now time.Time, series map[domain.Metric][]ports.HourRead) (*httpdto.Reading, string) {
	if len(series) == 0 || s.t0.IsZero() {
		return nil, "METADATA_PENDING"
	}
	hours := make(map[domain.Metric][]aggregate.AQIHour, len(series))
	fingerprint := sha256.New()
	pending := false
	for _, pollutant := range aggregate.AQIPollutants {
		for _, status := range series[pollutant] {
			hour := aggregate.AQIHour{}
			if status.Dirty {
				pending = true
			} else if status.Found && status.Bucket.Quality == domain.QualityValid && status.Bucket.Value != nil {
				hour = aggregate.AQIHour{Value: status.Bucket.Value, MeasuredAt: status.Bucket.LatestMeasuredAt}
				fingerprint.Write([]byte(status.Bucket.InputFingerprint))
			}
			hours[pollutant] = append(hours[pollutant], hour)
		}
	}
	result := aggregate.ComputeAQI(hours)
	if result.Value == nil {
		if pending {
			return nil, "RECOMPUTATION_PENDING"
		}
		if start.Before(s.t0) {
			return nil, "INSUFFICIENT_HISTORY"
		}
		return nil, result.Reason
	}
	reading := derivedDTO(station, domain.MetricAQI, domain.DatasetLive, "", start, end, hex.EncodeToString(fingerprint.Sum(nil)))
	reading.Value = result.Value
	reading.MeasuredAt = result.LatestMeasured
	reading.Category = stringPtr(result.Category)
	dominant := result.Dominant
	reading.DominantPollutant = &dominant
	reading.MethodVersion = stringPtr(aggregate.AQIMethodVersion)
	reading.Quality = domain.QualityValid
	if reference, ok := station.References[result.Dominant]; ok && result.LatestMeasured != nil &&
		now.Sub(*result.LatestMeasured) > time.Duration(reference.StaleAfterSeconds)*time.Second {
		reading.Quality = domain.QualityStale
		reading.Reason = stringPtr("STALE")
		return reading, "STALE"
	}
	return reading, ""
}

func (s *Service) windowMetric(station Station, metric domain.Metric, start, end, now time.Time, hours []ports.HourRead) (*httpdto.Reading, string) {
	if metric == domain.MetricAQI {
		return nil, "METHOD_NOT_APPROVED"
	}
	reference, exists := station.References[metric]
	if !exists || s.t0.IsZero() {
		return nil, "METADATA_PENDING"
	}
	if start.Before(s.t0) {
		return nil, "INSUFFICIENT_HISTORY"
	}
	buckets := make([]domain.HourBucket, 0, len(hours))
	for _, status := range hours {
		if status.Dirty {
			return nil, "RECOMPUTATION_PENDING"
		}
		if status.Found {
			buckets = append(buckets, status.Bucket)
		}
	}
	if len(hours) == 1 && len(buckets) == 1 && buckets[0].Value == nil && buckets[0].Reason != "" {
		return nil, buckets[0].Reason
	}
	summary := aggregate.Rollup(metric, buckets, len(hours), reference.MinimumWindowCoverage)
	if summary.Value == nil {
		return nil, summary.Reason
	}
	reading := derivedDTO(station, metric, domain.DatasetLive, "", start, end, summary.InputFingerprint)
	reading.Value = summary.Value
	reading.MeasuredAt = summary.LatestMeasuredAt
	reading.CoverageFraction = &summary.CoverageFraction
	reading.SampleCount = &summary.ValidSampleCount
	reading.MethodVersion = stringPtr(summary.PolicyVersion)
	reading.StaleAfterSeconds = &reference.StaleAfterSeconds
	reading.Quality = domain.QualityValid
	reason := summary.Reason
	if now.Sub(*summary.LatestMeasuredAt) > time.Duration(reference.StaleAfterSeconds)*time.Second {
		reading.Quality = domain.QualityStale
		reason = "STALE"
	}
	if reason != "" {
		reading.Reason = &reason
	}
	return reading, reason
}

// latestLookback bounds how far back the 1h view searches for a value.
const latestLookback = 6 * time.Hour

// latestHour walks hourly statuses (oldest first, ending at end) from newest to
// oldest and returns the first hour with a reading. When none has one, it
// reports why the newest hour is empty.
func (s *Service) latestHour(station Station, metric domain.Metric, end, now time.Time, hourly []ports.HourRead) (*httpdto.Reading, string) {
	var newestReason string
	for i := len(hourly) - 1; i >= 0; i-- {
		hourEnd := end.Add(-time.Duration(len(hourly)-1-i) * time.Hour)
		reading, reason := s.windowMetric(station, metric, hourEnd.Add(-time.Hour), hourEnd, now, hourly[i:i+1])
		if reading != nil {
			return reading, reason
		}
		if i == len(hourly)-1 {
			newestReason = reason
		}
	}
	return nil, newestReason
}

func appendHourKeys(keys []domain.DirtyHour, sensorID string, metric domain.Metric, start, end time.Time) []domain.DirtyHour {
	for hour := start; hour.Before(end); hour = hour.Add(time.Hour) {
		keys = append(keys, domain.DirtyHour{Dataset: domain.DatasetLive, SensorID: sensorID, Metric: metric, HourStart: hour})
	}
	return keys
}

func (s *Service) readHours(ctx context.Context, keys []domain.DirtyHour) ([]ports.HourRead, error) {
	if len(keys) == 0 {
		return nil, ctx.Err()
	}
	statuses, err := s.hours.ReadHours(ctx, keys)
	if err != nil {
		return nil, err
	}
	if len(statuses) != len(keys) {
		return nil, ErrHourRead
	}
	return statuses, nil
}

func (s *Service) coverage(metrics []httpdto.StationMetric, now time.Time) httpdto.Coverage {
	coverage := httpdto.Coverage{SeedStationCount: s.seedCount, ScopeLabel: "Hyderabad-region CPCB-listed station seeds", AsOf: &now}
	if s.t0.IsZero() {
		return coverage
	}
	coverage.T0 = &s.t0
	verified, enabled, eligible := 0, 0, 0
	for i, station := range s.stations {
		if station.Verified {
			verified++
		}
		if station.Enabled {
			enabled++
		}
		if reading := metrics[i].Reading; reading != nil && reading.Quality == domain.QualityValid {
			eligible++
		}
	}
	coverage.VerifiedStationCount = &verified
	coverage.EnabledStationCount = &enabled
	if eligible > 0 {
		coverage.ValidSelectedMetricCount = &eligible
	}
	if s.boundaryVersion != "" {
		coverage.BoundaryVersion = &s.boundaryVersion
	}
	return coverage
}

func (s *Service) stationDTO(station Station, dataset domain.Dataset) httpdto.Station {
	capabilities := make([]domain.Metric, 0, len(station.References))
	for metric := range station.References {
		capabilities = append(capabilities, metric)
	}
	sort.Slice(capabilities, func(i, j int) bool { return capabilities[i] < capabilities[j] })
	var wardID *string
	if station.WardID != "" {
		wardID = &station.WardID
	}
	coverage := "MAPPING_PENDING"
	if station.MappingStatus == "OUTSIDE" {
		coverage = "OUTSIDE_BOUNDARY"
	} else if station.MappingStatus == "VERIFIED" {
		coverage = "UNMONITORED"
	}
	return httpdto.Station{ID: station.ID, Name: station.Name, Provider: station.Provider, Latitude: cloneFloat(station.Latitude), Longitude: cloneFloat(station.Longitude), CoordinateSource: station.CoordinateSource, WardID: wardID, MappingStatus: station.MappingStatus, InventoryStatus: station.InventoryStatus, Coverage: coverage, Enabled: station.Enabled, Dataset: dataset, Capabilities: capabilities}
}

func hourDTO(bucket domain.HourBucket, station Station, metric domain.Metric) *httpdto.Reading {
	window := bucket.Window
	reading := derivedDTO(station, metric, window.Dataset, window.RunID, window.HourStart, window.HourEnd(), bucket.InputFingerprint)
	reading.Value = cloneFloat(bucket.Value)
	reading.MeasuredAt = cloneTime(bucket.LatestMeasuredAt)
	reading.Quality = bucket.Quality
	reading.CoverageFraction = &bucket.CoverageFraction
	reading.SampleCount = &bucket.ValidSampleCount
	if bucket.Reason != "" {
		reading.Reason = stringPtr(bucket.Reason)
	}
	if bucket.PolicyVersion != "" {
		reading.MethodVersion = stringPtr(bucket.PolicyVersion)
	}
	return reading
}

func derivedDTO(station Station, metric domain.Metric, dataset domain.Dataset, runID string, start, end time.Time, fingerprint string) *httpdto.Reading {
	idInput := struct {
		Dataset          domain.Dataset
		RunID, StationID string
		Metric           domain.Metric
		Start, End       time.Time
		Fingerprint      string
	}{dataset, runID, station.ID, metric, start.UTC(), end.UTC(), fingerprint}
	encoded, _ := json.Marshal(idInput)
	hash := sha256.Sum256(encoded)
	id := "derived:" + hex.EncodeToString(hash[:])
	var wardID *string
	if station.WardID != "" {
		wardID = &station.WardID
	}
	start, end = start.UTC(), end.UTC()
	unit, _ := metric.CanonicalUnit()
	reading := &httpdto.Reading{
		ID: id, StationID: station.ID, WardID: wardID, Metric: metric, Unit: unit, Dataset: dataset,
		SourceKind: domain.SourceDerived, Provider: "UrbanPulse", PeriodStart: &start, PeriodEnd: &end,
		WindowMinutes: intPtr(int(end.Sub(start) / time.Minute)),
	}
	if runID != "" {
		reading.RunID = &runID
	}
	if station.BoundaryVersion != "" {
		reading.BoundaryVersion = &station.BoundaryVersion
	}
	return reading
}

func (s *Service) findStation(id string) (Station, bool) {
	for _, station := range s.stations {
		if station.ID == id {
			return station, true
		}
	}
	return Station{}, false
}
func validateDatasetRun(dataset domain.Dataset, runID string) error {
	if dataset != domain.DatasetLive && dataset != domain.DatasetDemo {
		return ErrInvalidDataset
	}
	if dataset == domain.DatasetLive && runID != "" {
		return ErrRunRequired
	}
	if dataset == domain.DatasetDemo && runID == "" {
		return ErrRunRequired
	}
	if dataset == domain.DatasetDemo {
		return ErrDemoUnavailable
	}
	return nil
}
func maxTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return b
	}
	return a
}
func cloneFloat(input *float64) *float64 {
	if input == nil {
		return nil
	}
	value := *input
	return &value
}
func cloneTime(input *time.Time) *time.Time {
	if input == nil {
		return nil
	}
	value := input.UTC()
	return &value
}
func stringPtr(value string) *string { return &value }
func intPtr(value int) *int          { return &value }
