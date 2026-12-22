package query

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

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
	Sensors          map[domain.Metric]string
	BoundaryVersion  string
}

type Service struct {
	stations []Station
	hours    ports.HourlyRepository
	now      func() time.Time
}

func NewService(stations []Station, hours ports.HourlyRepository, now func() time.Time) (*Service, error) {
	if now == nil {
		now = time.Now
	}
	if len(stations) == 0 {
		return nil, errors.New("query catalog is empty")
	}
	copyStations := make([]Station, len(stations))
	copy(copyStations, stations)
	for i := range copyStations {
		if copyStations[i].ID == "" || copyStations[i].Name == "" || copyStations[i].Provider == "" {
			return nil, errors.New("query catalog contains invalid station")
		}
		copyStations[i].Sensors = cloneSensors(copyStations[i].Sensors)
	}
	sort.Slice(copyStations, func(i, j int) bool { return copyStations[i].ID < copyStations[j].ID })
	return &Service{stations: copyStations, hours: hours, now: now}, nil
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
	if value == "" || !strings.HasSuffix(value, "Z") {
		return time.Time{}, ErrInvalidTimestamp
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil || parsed.Location() != time.UTC {
		return time.Time{}, ErrInvalidTimestamp
	}
	return parsed.UTC(), nil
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
	now := s.now().UTC()
	stations := make([]httpdto.Station, 0, len(s.stations))
	metrics := make([]httpdto.StationMetric, 0, len(s.stations))
	for _, station := range s.stations {
		stations = append(stations, s.stationDTO(station, dataset))
		reading, reason := s.latestMetric(ctx, station, dataset, metric, window, runID, now)
		item := httpdto.StationMetric{StationID: station.ID, Reading: reading}
		if reason != "" {
			item.Reason = stringPtr(reason)
		}
		metrics = append(metrics, item)
	}
	var selected *httpdto.Station
	var readings []httpdto.Reading
	if stationID != "" {
		station, found := s.findStation(stationID)
		if !found {
			return httpdto.OverviewResponse{}, ErrStationNotFound
		}
		dto := s.stationDTO(station, dataset)
		selected = &dto
		if reading, _ := s.latestMetric(ctx, station, dataset, metric, window, runID, now); reading != nil {
			readings = []httpdto.Reading{*reading}
		} else {
			readings = []httpdto.Reading{}
		}
	} else {
		readings = []httpdto.Reading{}
	}
	coverage := s.coverage(metrics, now)
	legend := httpdto.Legend{Metric: metric, Dataset: dataset, ScaleKind: "NONE"}
	if unit, ok := metric.CanonicalUnit(); ok {
		legend.Unit = unit
	}
	if metric == domain.MetricAQI {
		reason := "METHOD_NOT_APPROVED"
		legend.Reason = &reason
	}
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
	return s.historyRange(ctx, dataset, stationID, metric, start, end, runID)
}

func (s *Service) HistoryRange(ctx context.Context, dataset domain.Dataset, stationID string, metric domain.Metric, start, end time.Time, runID string) (httpdto.HistoryResponse, error) {
	if err := validateDatasetRun(dataset, runID); err != nil {
		return httpdto.HistoryResponse{}, err
	}
	return s.historyRange(ctx, dataset, stationID, metric, start, end, runID)
}

func (s *Service) historyRange(ctx context.Context, dataset domain.Dataset, stationID string, metric domain.Metric, start, end time.Time, runID string) (httpdto.HistoryResponse, error) {
	if err := ctx.Err(); err != nil {
		return httpdto.HistoryResponse{}, err
	}
	station, found := s.findStation(stationID)
	if !found {
		return httpdto.HistoryResponse{}, ErrStationNotFound
	}
	unit, ok := metric.CanonicalUnit()
	if !ok || metric == domain.MetricAQI {
		return httpdto.HistoryResponse{}, ErrInvalidMetric
	}
	start = start.UTC()
	end = end.UTC()
	if start.IsZero() || end.IsZero() || !start.Before(end) || end.Sub(start) > 7*24*time.Hour {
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
	sensorID := station.Sensors[metric]
	for hour := start; hour.Before(end); hour = hour.Add(time.Hour) {
		pointStart := hour.UTC()
		pointEnd := hour.Add(time.Hour).UTC()
		point := httpdto.ReadingPoint{PeriodStart: pointStart, PeriodEnd: pointEnd}
		if sensorID == "" || s.hours == nil {
			point.Reason = stringPtr("METADATA_PENDING")
			points = append(points, point)
			continue
		}
		bucket, found, dirty, err := s.readHour(ctx, domain.DirtyHour{Dataset: dataset, RunID: runID, SensorID: sensorID, Metric: metric, HourStart: pointStart})
		if err != nil {
			return httpdto.HistoryResponse{}, err
		}
		if dirty {
			point.Reason = stringPtr("RECOMPUTATION_PENDING")
		} else if !found {
			point.Reason = stringPtr("NO_DATA")
		} else {
			point.Reading = hourDTO(bucket, station, metric)
		}
		points = append(points, point)
	}
	return httpdto.HistoryResponse{Dataset: dataset, StationID: stationID, Metric: metric, Unit: unit, PeriodStart: start.UTC(), PeriodEnd: end.UTC(), Points: points}, nil
}

func (s *Service) latestMetric(ctx context.Context, station Station, dataset domain.Dataset, metric domain.Metric, window time.Duration, runID string, now time.Time) (*httpdto.Reading, string) {
	if metric == domain.MetricAQI {
		return nil, "METHOD_NOT_APPROVED"
	}
	sensorID := station.Sensors[metric]
	if sensorID == "" || s.hours == nil {
		return nil, "METADATA_PENDING"
	}
	end, err := clock.ISTHourStart(now)
	if err != nil {
		return nil, "TIME_UNAVAILABLE"
	}
	start := end.Add(-window)
	for hour := end.Add(-time.Hour); !hour.Before(start); hour = hour.Add(-time.Hour) {
		bucket, found, dirty, err := s.readHour(ctx, domain.DirtyHour{Dataset: dataset, RunID: runID, SensorID: sensorID, Metric: metric, HourStart: hour.UTC()})
		if err != nil {
			return nil, "QUERY_FAILED"
		}
		if dirty {
			return nil, "RECOMPUTATION_PENDING"
		}
		if found {
			return hourDTO(bucket, station, metric), ""
		}
	}
	return nil, "NO_DATA"
}

func (s *Service) readHour(ctx context.Context, window domain.DirtyHour) (domain.HourBucket, bool, bool, error) {
	if statusReader, ok := s.hours.(interface {
		GetHourStatus(context.Context, domain.DirtyHour) (ports.HourRead, error)
	}); ok {
		status, err := statusReader.GetHourStatus(ctx, window)
		return status.Bucket, status.Found, status.Dirty, err
	}
	bucket, found, err := s.hours.GetHour(ctx, window)
	return bucket, found, false, err
}

func (s *Service) coverage(_ []httpdto.StationMetric, now time.Time) httpdto.Coverage {
	// The seed registry explicitly says provider metadata, activity, licence,
	// mapping and T0 are pending. Returning null counters prevents a known seed
	// list from being misread as an observed zero-coverage network.
	return httpdto.Coverage{SeedStationCount: len(s.stations), ScopeLabel: "Hyderabad-region CPCB-listed station seeds", AsOf: &now}
}

func (s *Service) stationDTO(station Station, dataset domain.Dataset) httpdto.Station {
	capabilities := make([]domain.Metric, 0, len(station.Sensors))
	for metric := range station.Sensors {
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
	idInput := struct {
		Dataset          domain.Dataset
		RunID, StationID string
		Metric           domain.Metric
		Start, End       time.Time
		Fingerprint      string
	}{window.Dataset, window.RunID, station.ID, metric, window.HourStart.UTC(), window.HourEnd().UTC(), bucket.InputFingerprint}
	encoded, _ := json.Marshal(idInput)
	hash := sha256.Sum256(encoded)
	id := "derived:" + hex.EncodeToString(hash[:])
	var wardID *string
	if station.WardID != "" {
		wardID = &station.WardID
	}
	start, end := window.HourStart.UTC(), window.HourEnd().UTC()
	reading := &httpdto.Reading{ID: id, StationID: station.ID, WardID: wardID, Metric: metric, Value: cloneFloat(bucket.Value), Unit: bucket.Unit, Dataset: window.Dataset, SourceKind: domain.SourceDerived, Provider: "UrbanPulse", Quality: bucket.Quality, MeasuredAt: cloneTime(bucket.LatestMeasuredAt), PeriodStart: &start, PeriodEnd: &end, WindowMinutes: intPtr(60), CoverageFraction: &bucket.CoverageFraction}
	if window.RunID != "" {
		runID := window.RunID
		reading.RunID = &runID
	}
	if bucket.Reason != "" {
		reading.Reason = stringPtr(bucket.Reason)
	}
	if !bucket.ComputedAt.IsZero() {
		reading.MethodVersion = stringPtr(bucket.PolicyVersion)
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
	return nil
}
func cloneSensors(input map[domain.Metric]string) map[domain.Metric]string {
	if input == nil {
		return nil
	}
	result := make(map[domain.Metric]string, len(input))
	for k, v := range input {
		result[k] = v
	}
	return result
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
