package processing

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/dynamo"
	archivestore "github.com/adithya1605p/urban_pulse/internal/adapter/s3"
	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/clock"
	"github.com/adithya1605p/urban_pulse/internal/contracts/httpdto"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/health"
	"github.com/adithya1605p/urban_pulse/internal/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/ports"
	"github.com/adithya1605p/urban_pulse/internal/query"
	httptransport "github.com/adithya1605p/urban_pulse/internal/transport/http"
	lambdatransport "github.com/adithya1605p/urban_pulse/internal/transport/lambda"
	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	db "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestDynamoLiveArchiveToPublicAPI(t *testing.T) {
	endpoint := os.Getenv("TEST_DYNAMODB_ENDPOINT")
	if endpoint == "" {
		t.Skip("set TEST_DYNAMODB_ENDPOINT to a disposable DynamoDB Local endpoint")
	}
	address, err := url.Parse(endpoint)
	if err != nil || address.Scheme != "http" || !net.ParseIP(address.Hostname()).IsLoopback() {
		t.Fatal("test requires a numeric loopback DynamoDB Local endpoint")
	}
	ctx := t.Context()
	client := dynamodb.New(dynamodb.Options{
		BaseEndpoint: &endpoint, Region: "ap-south-1", Credentials: credentials.NewStaticCredentialsProvider("localtest", "localtest", ""),
	})
	suffix := fmt.Sprintf("-%d", time.Now().UnixNano())
	telemetry, ops := "test-telemetry"+suffix, "test-ops"+suffix
	for _, name := range []string{telemetry, ops} {
		_, err := client.CreateTable(ctx, &dynamodb.CreateTableInput{
			TableName: aws.String(name), BillingMode: db.BillingModePayPerRequest,
			AttributeDefinitions: []db.AttributeDefinition{
				{AttributeName: aws.String("PK"), AttributeType: db.ScalarAttributeTypeS},
				{AttributeName: aws.String("SK"), AttributeType: db.ScalarAttributeTypeS},
			},
			KeySchema: []db.KeySchemaElement{
				{AttributeName: aws.String("PK"), KeyType: db.KeyTypeHash},
				{AttributeName: aws.String("SK"), KeyType: db.KeyTypeRange},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = client.DeleteTable(context.Background(), &dynamodb.DeleteTableInput{TableName: aws.String(name)})
		})
	}
	end, err := clock.ISTHourStart(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	start, now := end.Add(-time.Hour), end.Add(10*time.Minute)
	project := liveTestProject(t, start)
	store, err := dynamo.NewStore(client, telemetry, ops, project)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := dynamo.NewStore(client, telemetry, "", project)
	if err != nil || reader.Check(ctx) != nil {
		t.Fatalf("public read store unavailable: %v", err)
	}
	decoder, err := ingestion.NewArchiveDecoder(ingestion.ArchiveLimits{MaxCompressedBytes: 1 << 20, MaxDecompressedBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	processor, err := NewLiveArchiveProcessor(decoder, store, store, 1<<20, time.Minute, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	worker, err := NewLiveWorker(processor, store, project, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	s3Client := fixtureS3{archives: map[string][]byte{
		"raw/live/first.json.gz":     liveTestArchive(t, "first", start, end, end.Add(time.Second), 20),
		"raw/live/corrected.json.gz": liveTestArchive(t, "corrected", start, end, end.Add(2*time.Second), 41),
	}}
	const bucket = "local-fixture-bucket"
	const queue = "arn:aws:sqs:ap-south-1:123456789012:local-fixture"
	objectReader, err := archivestore.NewArchiveReader(s3Client, bucket, "123456789012", 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.DiscardHandler)
	handler, err := lambdatransport.NewArchiveHandler(queue, bucket, objectReader, worker.Consume, logger)
	if err != nil {
		t.Fatal(err)
	}
	send := func(name string) {
		t.Helper()
		key := "raw/live/" + name + ".json.gz"
		body := fmt.Sprintf(`{"Records":[{"eventVersion":"2.1","eventSource":"aws:s3","awsRegion":"ap-south-1",
			"eventName":"ObjectCreated:Put","s3":{"s3SchemaVersion":"1.0","bucket":{"name":%q},
			"object":{"key":%q,"size":%d,"versionId":"fixtureVersion","eTag":"fixtureETag"}}}]}`,
			bucket, url.QueryEscape(key), len(s3Client.archives[key]))
		result, err := handler.Handle(ctx, events.SQSEvent{Records: []events.SQSMessage{{
			MessageId: name, EventSource: "aws:sqs", EventSourceARN: queue, AWSRegion: "ap-south-1", Body: body,
		}}})
		if err != nil || len(result.BatchItemFailures) != 0 {
			t.Fatalf("%s archive was retried: %+v %v", name, result, err)
		}
	}
	public, err := query.NewCatalogService(project, reader, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	router := httptransport.NewRouter(logger, health.NewService(reader.Check), public)
	reading := func() *httpdto.Reading {
		t.Helper()
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/public/overview?metric=pm25&stationId=OAQ:999999", nil))
		var overview httpdto.OverviewResponse
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &overview) != nil || len(overview.Readings) != 1 {
			t.Fatalf("unexpected overview: %d %s", response.Code, response.Body.String())
		}
		return &overview.Readings[0]
	}
	send("first")
	first := reading()
	if first.Value == nil || *first.Value != 20 {
		t.Fatalf("first value unavailable: %+v", first)
	}
	send("corrected")
	send("first")
	last := reading()
	if last.Value == nil || *last.Value != 41 || first.ID == last.ID || last.Quality != domain.QualityValid {
		t.Fatalf("correction or replay failed: %+v", last)
	}
	batch, exists, err := store.GetBatch(ctx, "first")
	if err != nil || !exists || batch.Stage != ports.BatchReadingsStored || batch.Attempt != 1 {
		t.Fatalf("unexpected durable archive state: %+v %v", batch, err)
	}
}

func liveTestProject(t *testing.T, start time.Time) *catalog.Project {
	t.Helper()
	input := fmt.Sprintf(`{
		"catalogVersion":"fixture-live-v1","t0":%q,
		"stations":[{"id":"OAQ:999999","sourceLocationId":999999,"name":"Fictional station","provider":"OpenAQ",
			"enabled":true,"inventoryVerified":true,"licenceApproved":true,"mappingStatus":"PENDING",
			"references":{"pm25":{"sensorId":"OAQ-SENSOR:999999","staleAfterSeconds":10800,"minimumWindowCoverage":1,
				"hourly":{"version":"fixture-v1","allowedIntervalsSeconds":[3600],"minimumCoverage":1,"nativeIntervalVerified":true}}}}],
		"sensors":[{"id":"OAQ-SENSOR:999999","stationId":"OAQ:999999","sourceSensorId":999999,"sourceParameterId":1,
			"sourceParameterName":"pm25","metric":"pm25","rawUnit":"ug/m3","enabled":true,"metadataVerified":true,"licenceApproved":true}]
	}`, start.Format(time.RFC3339))
	project, err := catalog.LoadProject(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	return project
}

func liveTestArchive(t *testing.T, id string, start, end, received time.Time, value int) []byte {
	t.Helper()
	from, to, arrival := start.Format(time.RFC3339), end.Format(time.RFC3339), received.Format(time.RFC3339)
	provider := fmt.Sprintf(`{"results":[{
		"value":%d,"parameter":{"id":1,"name":"pm25","units":"ug/m3"},"flagInfo":{"hasFlags":false},
		"period":{"label":"1 hour","interval":"01:00:00","datetimeFrom":{"utc":%q},"datetimeTo":{"utc":%q}},
		"coverage":null
	}]}`, value, from, to)
	batch := fmt.Sprintf(`{
		"schemaVersion":"1.0.0","batchId":%q,"jobId":"fixture","jobType":"SCHEDULED_COLLECT","dataset":"LIVE",
		"t0":%q,"scheduledAt":%q,"startedAt":%q,"collectedAt":%q,"catalogVersion":"fixture-live-v1",
		"responses":[{"responseRef":"test","locationId":999999,"sensorId":999999,"endpoint":"measurements",
			"windowStart":%q,"windowEnd":%q,"page":1,"receivedAt":%q,"httpStatus":200,"body":%q,"bodyTruncated":false}],
		"outcomes":[],"records":[{
			"stationId":"OAQ:999999","sensorId":"OAQ-SENSOR:999999","metric":"pm25","dataset":"LIVE","sourceKind":"OBSERVED",
			"provider":"OpenAQ","value":%d,"unit":"ug/m3","periodStart":%q,"periodEnd":%q,"measuredAt":%q,
			"collectedAt":%q,"scheduledAt":%q,"sourceLocationId":999999,"sourceSensorId":999999,
			"sourceParameterId":1,"sourceParameterName":"pm25","responseRef":"test","resultIndex":0,
			"flags":false,"coverage":null,"candidateStatus":"EXTRACTED"}]
	}`, id, from, to, to, arrival, from, to, arrival, provider, value, from, to, to, arrival, to)
	var compressed bytes.Buffer
	stream := gzip.NewWriter(&compressed)
	if _, err := io.WriteString(stream, batch); err != nil {
		t.Fatal(err)
	}
	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
	return compressed.Bytes()
}

type fixtureS3 struct{ archives map[string][]byte }

func (f fixtureS3) GetObject(_ context.Context, request *awss3.GetObjectInput, _ ...func(*awss3.Options)) (*awss3.GetObjectOutput, error) {
	body := f.archives[aws.ToString(request.Key)]
	return &awss3.GetObjectOutput{
		Body: io.NopCloser(bytes.NewReader(body)), ETag: aws.String(`"fixtureETag"`),
		VersionId: aws.String("fixtureVersion"), ContentLength: aws.Int64(int64(len(body))),
	}, nil
}
