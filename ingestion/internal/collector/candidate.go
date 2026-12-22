package collector

import (
	"bytes"
	"encoding/json"
	"math"
	"time"

	"github.com/adithya1605p/urban_pulse/ingestion/internal/batch"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/inventory"
)

func candidate(raw json.RawMessage, sensor inventory.Sensor, responseRef string, index int, t0, from, to, received time.Time) batch.Candidate {
	var result struct {
		Value     json.RawMessage `json:"value"`
		Parameter struct {
			ID    int64  `json:"id"`
			Name  string `json:"name"`
			Units string `json:"units"`
		} `json:"parameter"`
		FlagInfo struct {
			HasFlags *bool `json:"hasFlags"`
		} `json:"flagInfo"`
		Period struct {
			From struct {
				UTC string `json:"utc"`
			} `json:"datetimeFrom"`
			To struct {
				UTC string `json:"utc"`
			} `json:"datetimeTo"`
		} `json:"period"`
		Coverage json.RawMessage `json:"coverage"`
	}
	entry := batch.Candidate{
		StationID: sensor.StationID, SensorID: sensor.ID, Dataset: "LIVE", Provider: "OpenAQ", SourceKind: "OBSERVED",
		SourceLocationID: &sensor.LocationID, SourceSensorID: &sensor.SourceSensorID, ResponseRef: &responseRef,
		ResultIndex: &index, Metric: &sensor.Metric, CollectedAt: received.UTC(), ScheduledAt: to.UTC(),
	}
	if err := json.Unmarshal(raw, &result); err != nil || len(raw) == 0 || raw[0] != '{' {
		entry.Status, entry.Reason = "UNSUPPORTED", "MALFORMED_PROVIDER_RESULT"
		return entry
	}
	entry.Flags = result.FlagInfo.HasFlags
	if result.Parameter.ID > 0 {
		entry.SourceParameterID = &result.Parameter.ID
	}
	if result.Parameter.Name != "" {
		entry.SourceParameterName = &result.Parameter.Name
	}
	if result.Parameter.Units != "" {
		entry.Unit = &result.Parameter.Units
	}
	if coverage := bytes.TrimSpace(result.Coverage); len(coverage) > 0 && (coverage[0] == '{' || bytes.Equal(coverage, []byte("null"))) {
		entry.Coverage = result.Coverage
	}
	start, startErr := providerTime(result.Period.From.UTC)
	end, endErr := providerTime(result.Period.To.UTC)
	if startErr == nil {
		entry.PeriodStart = &start
	}
	if endErr == nil {
		entry.PeriodEnd, entry.MeasuredAt = &end, &end
	}
	value := bytes.TrimSpace(result.Value)
	if len(value) > 0 && len(value) <= 128 && (value[0] == '-' || (value[0] >= '0' && value[0] <= '9')) {
		number := json.Number(value)
		if parsed, err := number.Float64(); err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
			entry.Value = &number
		}
	}
	switch {
	case startErr != nil || endErr != nil || !start.Before(end):
		entry.Status, entry.Reason = "INVALID_TIME", "INVALID_PROVIDER_PERIOD"
	case start.Before(t0) || !end.After(from) || end.After(to) || end.After(received):
		entry.Status, entry.Reason = "OUT_OF_SCOPE", "OUTSIDE_COLLECTION_WINDOW"
	case end.Sub(start) > 24*time.Hour:
		entry.Status, entry.Reason = "UNSUPPORTED", "ORIGINAL_PERIOD_LIMIT"
	case entry.SourceParameterID == nil || result.Parameter.ID != sensor.ParameterID ||
		result.Parameter.Name != sensor.ParameterName || result.Parameter.Units != sensor.RawUnit:
		entry.Status, entry.Reason = "UNSUPPORTED", "PROVIDER_PARAMETER_CHANGED"
	case entry.Flags == nil:
		entry.Status, entry.Reason = "UNSUPPORTED", "UNKNOWN_PROVIDER_FLAGS"
	case *entry.Flags:
		entry.Status, entry.Reason = "FLAGGED", "PROVIDER_FLAGGED"
	case len(value) == 0 || bytes.Equal(value, []byte("null")):
		entry.Status, entry.Reason = "MISSING_VALUE", "PROVIDER_VALUE_MISSING"
	case entry.Value == nil:
		entry.Status, entry.Reason = "UNSUPPORTED", "INVALID_PROVIDER_VALUE"
	case len(result.Coverage) != 0 && entry.Coverage == nil:
		entry.Status, entry.Reason = "UNSUPPORTED", "INVALID_PROVIDER_COVERAGE"
	default:
		entry.Status = "EXTRACTED"
	}
	return entry
}

func providerTime(value string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, err
	}
	if _, offset := parsed.Zone(); offset != 0 {
		return time.Time{}, &time.ParseError{Layout: time.RFC3339Nano, Value: value, LayoutElem: "UTC"}
	}
	return parsed.UTC(), nil
}
