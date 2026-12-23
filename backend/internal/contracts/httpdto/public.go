package httpdto

import (
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

// Reading is the public projection of an observed or derived value. Raw source
// evidence, provider IDs and archived response bodies are intentionally absent.
type Reading struct {
	ID                string            `json:"id"`
	StationID         string            `json:"stationId"`
	WardID            *string           `json:"wardId"`
	Metric            domain.Metric     `json:"metric"`
	Value             *float64          `json:"value"`
	Unit              domain.Unit       `json:"unit"`
	Dataset           domain.Dataset    `json:"dataset"`
	SourceKind        domain.SourceKind `json:"sourceKind"`
	Provider          string            `json:"provider"`
	MeasuredAt        *time.Time        `json:"measuredAt"`
	IngestedAt        *time.Time        `json:"ingestedAt"`
	Quality           domain.Quality    `json:"quality"`
	Category          *string           `json:"category,omitempty"`
	WindowMinutes     *int              `json:"windowMinutes,omitempty"`
	StaleAfterSeconds *int              `json:"staleAfterSeconds,omitempty"`
	Reason            *string           `json:"reason,omitempty"`
	PeriodStart       *time.Time        `json:"periodStart,omitempty"`
	PeriodEnd         *time.Time        `json:"periodEnd,omitempty"`
	RunID             *string           `json:"runId,omitempty"`
	MethodVersion     *string           `json:"methodVersion,omitempty"`
	BoundaryVersion   *string           `json:"boundaryVersion,omitempty"`
	CoverageFraction  *float64          `json:"coverageFraction,omitempty"`
	SampleCount       *int              `json:"sampleCount,omitempty"`
	// DominantPollutant names the pollutant that sets an AQI value.
	DominantPollutant *domain.Metric    `json:"dominantPollutant,omitempty"`
}

type Station struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Provider         string          `json:"provider"`
	Latitude         *float64        `json:"latitude"`
	Longitude        *float64        `json:"longitude"`
	CoordinateSource string          `json:"coordinateSource"`
	WardID           *string         `json:"wardId"`
	MappingStatus    string          `json:"mappingStatus"`
	InventoryStatus  string          `json:"inventoryStatus"`
	Coverage         string          `json:"coverage"`
	Enabled          bool            `json:"enabled"`
	Dataset          domain.Dataset  `json:"dataset"`
	Capabilities     []domain.Metric `json:"metrics"`
	LastMeasuredAt   *time.Time      `json:"lastMeasuredAt"`
}

type StationMetric struct {
	StationID string   `json:"stationId"`
	Reading   *Reading `json:"reading"`
	Reason    *string  `json:"reason,omitempty"`
}

type Coverage struct {
	SeedStationCount              int        `json:"seedStationCount"`
	VerifiedStationCount          *int       `json:"verifiedStationCount"`
	EnabledStationCount           *int       `json:"enabledStationCount"`
	FreshReportingCount           *int       `json:"freshReportingStationCount"`
	ValidSelectedMetricCount      *int       `json:"validSelectedMetricStationCount"`
	InsideBoundaryCount           *int       `json:"insideVerifiedBoundaryCount"`
	OutsideBoundaryCount          *int       `json:"outsideVerifiedBoundaryCount"`
	MappingPendingCount           *int       `json:"mappingPendingStationCount"`
	VerifiedWardCount             *int       `json:"verifiedWardCount"`
	WardsWithMeasuredStationCount *int       `json:"wardsWithMeasuredStationCount"`
	ScopeLabel                    string     `json:"scopeLabel"`
	AsOf                          *time.Time `json:"asOf"`
	T0                            *time.Time `json:"t0"`
	BoundaryVersion               *string    `json:"boundaryVersion"`
	WindowStart                   *time.Time `json:"windowStart,omitempty"`
	WindowEnd                     *time.Time `json:"windowEnd,omitempty"`
}

type Legend struct {
	Metric        domain.Metric  `json:"metric"`
	Unit          domain.Unit    `json:"unit"`
	Dataset       domain.Dataset `json:"dataset"`
	ScaleKind     string         `json:"scaleKind"`
	Bins          []any          `json:"bins"`
	MethodVersion *string        `json:"methodVersion,omitempty"`
	Reason        *string        `json:"reason,omitempty"`
}

type StationsResponse struct {
	Dataset  domain.Dataset `json:"dataset"`
	Stations []Station      `json:"stations"`
	AsOf     *time.Time     `json:"asOf"`
}

type OverviewResponse struct {
	Dataset        domain.Dataset  `json:"dataset"`
	ServerTime     time.Time       `json:"serverTime"`
	Stations       []Station       `json:"stations"`
	Selected       *Station        `json:"station"`
	Readings       []Reading       `json:"readings"`
	StationMetrics []StationMetric `json:"stationMetrics"`
	Coverage       Coverage        `json:"coverage"`
	Advisories     []any           `json:"advisories"`
	Legend         Legend          `json:"legend"`
}

type ReadingPoint struct {
	PeriodStart time.Time `json:"periodStart"`
	PeriodEnd   time.Time `json:"periodEnd"`
	Reading     *Reading  `json:"reading"`
	Reason      *string   `json:"reason,omitempty"`
}

type HistoryResponse struct {
	Dataset     domain.Dataset `json:"dataset"`
	StationID   string         `json:"stationId"`
	Metric      domain.Metric  `json:"metric"`
	Unit        domain.Unit    `json:"unit"`
	PeriodStart time.Time      `json:"periodStart"`
	PeriodEnd   time.Time      `json:"periodEnd"`
	Points      []ReadingPoint `json:"points"`
	NextCursor  *string        `json:"nextCursor,omitempty"`
}
