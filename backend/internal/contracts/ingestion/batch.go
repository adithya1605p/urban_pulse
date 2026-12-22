package ingestion

import "encoding/json"

const SchemaVersion = "1.0.0"

type Dataset string

const (
	DatasetLive Dataset = "LIVE"
	DatasetDemo Dataset = "DEMO"
)

type JobType string

const (
	JobScheduledCollect JobType = "SCHEDULED_COLLECT"
	JobReconcile        JobType = "RECONCILE"
	JobScheduledNoise   JobType = "SCHEDULED_NOISE"
	JobSimulationReplay JobType = "SIMULATION_REPLAY"
)

type Batch struct {
	SchemaVersion  string              `json:"schemaVersion"`
	BatchID        string              `json:"batchId"`
	JobID          string              `json:"jobId"`
	JobType        JobType             `json:"jobType"`
	Dataset        Dataset             `json:"dataset"`
	T0             string              `json:"t0"`
	ScheduledAt    string              `json:"scheduledAt"`
	StartedAt      string              `json:"startedAt"`
	CollectedAt    string              `json:"collectedAt"`
	CatalogVersion string              `json:"catalogVersion"`
	Responses      []RawResponse       `json:"responses"`
	Outcomes       []FetchOutcome      `json:"outcomes"`
	Records        []Candidate         `json:"records"`
	Simulation     *SimulationManifest `json:"simulation,omitempty"`
}

type RawResponse struct {
	ResponseRef   string            `json:"responseRef"`
	LocationID    json.Number       `json:"locationId"`
	SensorID      json.Number       `json:"sensorId"`
	Endpoint      string            `json:"endpoint"`
	WindowStart   string            `json:"windowStart"`
	WindowEnd     string            `json:"windowEnd"`
	Page          json.Number       `json:"page"`
	ReceivedAt    string            `json:"receivedAt"`
	HTTPStatus    *json.Number      `json:"httpStatus"`
	Body          *string           `json:"body"`
	BodyTruncated bool              `json:"bodyTruncated"`
	BodySHA256    *string           `json:"bodySha256"`
	Headers       map[string]string `json:"headers"`
	ErrorCode     *string           `json:"errorCode"`
}

type FetchOutcome struct {
	LocationID  json.Number `json:"locationId"`
	SensorID    json.Number `json:"sensorId"`
	WindowStart string      `json:"windowStart"`
	WindowEnd   string      `json:"windowEnd"`
	Status      string      `json:"status"`
	Pages       json.Number `json:"pages"`
	Results     json.Number `json:"results"`
	Reason      *string     `json:"reason"`
}

type Candidate struct {
	StationID   string       `json:"stationId"`
	SensorID    string       `json:"sensorId"`
	Metric      *string      `json:"metric"`
	Dataset     Dataset      `json:"dataset"`
	SourceKind  string       `json:"sourceKind"`
	Provider    string       `json:"provider"`
	Value       *json.Number `json:"value"`
	Unit        *string      `json:"unit"`
	PeriodStart *string      `json:"periodStart"`
	PeriodEnd   *string      `json:"periodEnd"`
	MeasuredAt  *string      `json:"measuredAt"`
	CollectedAt string       `json:"collectedAt"`
	ScheduledAt string       `json:"scheduledAt"`

	SourceLocationID    *json.Number    `json:"sourceLocationId"`
	SourceSensorID      *json.Number    `json:"sourceSensorId"`
	SourceParameterID   *json.Number    `json:"sourceParameterId"`
	SourceParameterName *string         `json:"sourceParameterName"`
	ResponseRef         *string         `json:"responseRef"`
	ResultIndex         *json.Number    `json:"resultIndex"`
	Flags               *bool           `json:"flags"`
	Coverage            json.RawMessage `json:"coverage"`

	RunID            string  `json:"runId"`
	Scenario         string  `json:"scenario"`
	Seed             string  `json:"seed"`
	GeneratorVersion string  `json:"generatorVersion"`
	TargetStationID  *string `json:"targetStationId"`

	CandidateStatus string  `json:"candidateStatus"`
	Reason          *string `json:"reason"`
}

type SimulationManifest struct {
	RunID               string        `json:"runId"`
	Scenario            string        `json:"scenario"`
	Seed                string        `json:"seed"`
	GeneratorVersion    string        `json:"generatorVersion"`
	PeriodStart         string        `json:"periodStart"`
	PeriodEnd           string        `json:"periodEnd"`
	IntervalSeconds     json.Number   `json:"intervalSeconds"`
	ExpectedSampleCount json.Number   `json:"expectedSampleCount"`
	GenerationStatus    string        `json:"generationStatus"`
	RequestNotification bool          `json:"requestNotification"`
	TargetWardID        *string       `json:"targetWardId"`
	Reason              *string       `json:"reason"`
	ExpectedGaps        []ExpectedGap `json:"expectedGaps"`
}

type ExpectedGap struct {
	SensorID    string `json:"sensorId"`
	PeriodStart string `json:"periodStart"`
	PeriodEnd   string `json:"periodEnd"`
	Reason      string `json:"reason"`
}
