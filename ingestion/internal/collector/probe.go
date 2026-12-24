package collector

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/adithya1605p/urban_pulse/ingestion/internal/batch"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/inventory"
)

// Probe is a one-off provider check. It cannot emit a canonical batch, trigger
// gap generation or seed the project's readings before its start.
type Probe struct {
	CheckedAt time.Time `json:"checkedAt"`
	Samples   []Sample  `json:"samples"`
}

type Sample struct {
	StationID string       `json:"stationId"`
	Metric    string       `json:"metric"`
	Unit      string       `json:"unit"`
	Status    string       `json:"status"`
	Start     *time.Time   `json:"start,omitempty"`
	End       *time.Time   `json:"end,omitempty"`
	Value     *json.Number `json:"value,omitempty"`
}

func (c *Collector) Probe(ctx context.Context, sensors []inventory.Sensor) (Probe, error) {
	if len(sensors) == 0 || len(sensors) > c.maxRequests {
		return Probe{}, errors.New("probe requires a bounded reviewed sensor list")
	}
	end := c.now().UTC().Truncate(15 * time.Minute)
	start := end.Add(-6 * time.Hour)
	run := &sweep{Collector: c, batch: batch.Batch{T0: start, ScheduledAt: end}}
	var result Probe
	for _, sensor := range sensors {
		if !sensor.Reference || !sensor.Enabled || !sensor.MetadataVerified || !sensor.LicenceApproved {
			continue
		}
		run.batch.Responses = nil
		run.batch.Records = nil
		run.bytes = 0
		outcome := run.sensor(ctx, sensor, start)
		if run.halt != "" {
			return Probe{}, errors.New("source check stopped: " + run.halt)
		}
		sample := Sample{StationID: sensor.StationID, Metric: sensor.Metric, Unit: sensor.RawUnit, Status: outcome.Status}
		if outcome.Status == "COMPLETE" {
			sample.Status = "NO_VALID_PERIOD"
			for _, record := range run.batch.Records {
				if record.Status != "EXTRACTED" || (sample.End != nil && !record.PeriodEnd.After(*sample.End)) {
					continue
				}
				var coverage struct{ PercentComplete, PercentCoverage float64 }
				if json.Unmarshal(record.Coverage, &coverage) != nil || coverage.PercentComplete != 100 || coverage.PercentCoverage != 100 {
					continue
				}
				sample.Status = "OBSERVED"
				sample.Start, sample.End, sample.Value = record.PeriodStart, record.PeriodEnd, record.Value
			}
		}
		result.Samples = append(result.Samples, sample)
	}
	if len(result.Samples) == 0 {
		return Probe{}, errors.New("no approved reference instruments")
	}
	result.CheckedAt = c.now().UTC()
	return result, nil
}
