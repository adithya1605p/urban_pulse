package batch

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"time"
)

const SchemaVersion = "1.0.0"

type Batch struct {
	SchemaVersion  string         `json:"schemaVersion"`
	BatchID        string         `json:"batchId"`
	JobID          string         `json:"jobId"`
	JobType        string         `json:"jobType"`
	Dataset        string         `json:"dataset"`
	T0             time.Time      `json:"t0"`
	ScheduledAt    time.Time      `json:"scheduledAt"`
	StartedAt      time.Time      `json:"startedAt"`
	CollectedAt    time.Time      `json:"collectedAt"`
	CatalogVersion string         `json:"catalogVersion"`
	Responses      []RawResponse  `json:"responses"`
	Outcomes       []FetchOutcome `json:"outcomes"`
	Records        []Candidate    `json:"records"`
	Simulation     *Manifest      `json:"simulation,omitempty"`
}

func New(dataset, jobType, jobID, version string, t0, scheduledAt, startedAt time.Time) Batch {
	return Batch{
		SchemaVersion: SchemaVersion, JobID: jobID, JobType: jobType, Dataset: dataset,
		CatalogVersion: version, T0: t0.UTC(), ScheduledAt: scheduledAt.UTC(), StartedAt: startedAt.UTC(),
		Responses: []RawResponse{}, Outcomes: []FetchOutcome{}, Records: []Candidate{},
	}
}

func AttemptID() string {
	var random [16]byte
	rand.Read(random[:])
	return hex.EncodeToString(random[:])
}

type RawResponse struct {
	ResponseRef   string            `json:"responseRef"`
	LocationID    int64             `json:"locationId"`
	SensorID      int64             `json:"sensorId"`
	Endpoint      string            `json:"endpoint"`
	WindowStart   time.Time         `json:"windowStart"`
	WindowEnd     time.Time         `json:"windowEnd"`
	Page          int               `json:"page"`
	ReceivedAt    time.Time         `json:"receivedAt"`
	HTTPStatus    *int              `json:"httpStatus"`
	Body          *string           `json:"body"`
	BodyTruncated bool              `json:"bodyTruncated"`
	BodySHA256    string            `json:"bodySha256,omitempty"`
	Headers       map[string]string `json:"headers,omitempty"`
	ErrorCode     string            `json:"errorCode,omitempty"`
}

type FetchOutcome struct {
	LocationID  int64     `json:"locationId"`
	SensorID    int64     `json:"sensorId"`
	WindowStart time.Time `json:"windowStart"`
	WindowEnd   time.Time `json:"windowEnd"`
	Status      string    `json:"status"`
	Pages       int       `json:"pages"`
	Results     int       `json:"results"`
	Reason      string    `json:"reason,omitempty"`
}

type Candidate struct {
	StationID           string          `json:"stationId"`
	SensorID            string          `json:"sensorId"`
	Metric              *string         `json:"metric"`
	Dataset             string          `json:"dataset"`
	SourceKind          string          `json:"sourceKind"`
	Provider            string          `json:"provider"`
	Value               *json.Number    `json:"value"`
	Unit                *string         `json:"unit"`
	PeriodStart         *time.Time      `json:"periodStart"`
	PeriodEnd           *time.Time      `json:"periodEnd"`
	MeasuredAt          *time.Time      `json:"measuredAt"`
	CollectedAt         time.Time       `json:"collectedAt"`
	ScheduledAt         time.Time       `json:"scheduledAt"`
	SourceLocationID    *int64          `json:"sourceLocationId"`
	SourceSensorID      *int64          `json:"sourceSensorId"`
	SourceParameterID   *int64          `json:"sourceParameterId"`
	SourceParameterName *string         `json:"sourceParameterName"`
	ResponseRef         *string         `json:"responseRef"`
	ResultIndex         *int            `json:"resultIndex"`
	Flags               *bool           `json:"flags"`
	Coverage            json.RawMessage `json:"coverage"`
	RunID               string          `json:"runId,omitempty"`
	Scenario            string          `json:"scenario,omitempty"`
	Seed                string          `json:"seed,omitempty"`
	GeneratorVersion    string          `json:"generatorVersion,omitempty"`
	TargetStationID     *string         `json:"targetStationId,omitempty"`
	Status              string          `json:"candidateStatus"`
	Reason              string          `json:"reason,omitempty"`
}

type Manifest struct {
	RunID               string    `json:"runId"`
	Scenario            string    `json:"scenario"`
	Seed                string    `json:"seed"`
	GeneratorVersion    string    `json:"generatorVersion"`
	PeriodStart         time.Time `json:"periodStart"`
	PeriodEnd           time.Time `json:"periodEnd"`
	IntervalSeconds     int       `json:"intervalSeconds"`
	ExpectedSampleCount int       `json:"expectedSampleCount"`
	GenerationStatus    string    `json:"generationStatus"`
	RequestNotification bool      `json:"requestNotification"`
	Reason              string    `json:"reason,omitempty"`
	ExpectedGaps        []Gap     `json:"expectedGaps,omitempty"`
}

type Gap struct {
	SensorID    string    `json:"sensorId"`
	PeriodStart time.Time `json:"periodStart"`
	PeriodEnd   time.Time `json:"periodEnd"`
	Reason      string    `json:"reason"`
}
