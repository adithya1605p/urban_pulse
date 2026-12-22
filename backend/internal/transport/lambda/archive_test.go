package lambdatransport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
	"github.com/aws/aws-lambda-go/events"
)

type archiveSource struct {
	opened []ports.ArchiveObject
	closed int
}

func (s *archiveSource) OpenArchive(_ context.Context, object ports.ArchiveObject) (io.ReadCloser, error) {
	s.opened = append(s.opened, object)
	return &fixtureBody{Reader: strings.NewReader("archive"), close: func() { s.closed++ }}, nil
}

type fixtureBody struct {
	io.Reader
	close func()
}

func (b *fixtureBody) Close() error { b.close(); return nil }

func TestArchiveHandlerPartialFailures(t *testing.T) {
	const queue = "arn:aws:sqs:ap-south-1:123456789012:fixture"
	const bucket = "fictional-archive"
	store := &archiveSource{}
	var datasets []domain.Dataset
	handler, err := NewArchiveHandler(queue, bucket, store,
		func(_ context.Context, dataset domain.Dataset, object ports.ArchiveObject, _ io.Reader) error {
			datasets = append(datasets, dataset)
			if strings.Contains(object.Key, "busy") {
				return errors.New("fictional downstream failure")
			}
			return nil
		}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	message := func(id, body string) events.SQSMessage {
		return events.SQSMessage{MessageId: id, EventSource: "aws:sqs", EventSourceARN: queue, AWSRegion: "ap-south-1", Body: body}
	}
	record := func(bucket, encodedKey string) string {
		return fmt.Sprintf(`{"eventVersion":"2.1","eventSource":"aws:s3","awsRegion":"ap-south-1",
			"eventName":"ObjectCreated:Put","s3":{"s3SchemaVersion":"1.0","bucket":{"name":%q},
			"object":{"key":%q,"size":7,"versionId":"test-version","eTag":"test-etag"}}}`, bucket, encodedKey)
	}
	envelope := func(records ...string) string {
		return `{"Records":[` + strings.Join(records, ",") + `]}`
	}
	result, err := handler.Handle(context.Background(), events.SQSEvent{Records: []events.SQSMessage{
		message("test-event", `{"Service":"Amazon S3","Event":"s3:TestEvent","Bucket":"fictional-archive","Time":"2026-12-22T04:00:00Z","RequestId":"fixture"}`),
		message("retry", envelope(record(bucket, "raw%2Flive%2Ffirst.json.gz"), record(bucket, "raw%2Flive%2Fbusy.json.gz"))),
		message("success", envelope(record(bucket, "raw%2Fsimulated%2Fa+b%252F.json.gz"))),
		message("bad-event", envelope(record(bucket, "raw%2Flive%2Fignored.json.gz"), record("wrong-bucket", "raw%2Flive%2Fbad.json.gz"))),
	}})
	wantFailures := []events.SQSBatchItemFailure{{ItemIdentifier: "retry"}, {ItemIdentifier: "bad-event"}}
	if err != nil || !reflect.DeepEqual(result.BatchItemFailures, wantFailures) {
		t.Fatalf("unexpected partial response: %+v, %v", result, err)
	}
	if len(store.opened) != 3 || store.closed != 3 ||
		store.opened[2].Key != "raw/simulated/a b%2F.json.gz" || store.opened[2].VersionID != "test-version" ||
		!reflect.DeepEqual(datasets, []domain.Dataset{domain.DatasetLive, domain.DatasetLive, domain.DatasetDemo}) {
		t.Fatalf("unexpected archive reads: %+v, closed=%d, datasets=%v", store.opened, store.closed, datasets)
	}
}
