package lambdatransport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
	"github.com/aws/aws-lambda-go/events"
)

// ArchiveConsumer returns nil after the object's required checkpoint is
// durable, or after a replay has confirmed that checkpoint.
type ArchiveConsumer func(context.Context, domain.Dataset, ports.ArchiveObject, io.Reader) error

type ArchiveHandler struct {
	queueARN string
	bucket   string
	region   string
	reader   ports.ArchiveReader
	consume  ArchiveConsumer
	logger   *slog.Logger
}

func NewArchiveHandler(queueARN, bucket string, reader ports.ArchiveReader, consume ArchiveConsumer, logger *slog.Logger) (*ArchiveHandler, error) {
	parts := strings.Split(queueARN, ":")
	if len(parts) != 6 || parts[0] != "arn" || parts[2] != "sqs" || parts[3] == "" ||
		parts[5] == "" || strings.HasSuffix(parts[5], ".fifo") || bucket == "" ||
		reader == nil || consume == nil || logger == nil {
		return nil, errors.New("invalid standard archive queue configuration")
	}
	return &ArchiveHandler{
		queueARN: queueARN, bucket: bucket, region: parts[3], reader: reader, consume: consume, logger: logger,
	}, nil
}

func (h *ArchiveHandler) Handle(ctx context.Context, event events.SQSEvent) (events.SQSEventResponse, error) {
	response := events.SQSEventResponse{BatchItemFailures: []events.SQSBatchItemFailure{}}
	seen := make(map[string]struct{}, len(event.Records))
	for _, message := range event.Records {
		_, duplicate := seen[message.MessageId]
		if message.MessageId == "" || duplicate {
			// Lambda cannot target an invalid identifier for a partial retry.
			return response, errors.New("invalid SQS item identifier")
		}
		seen[message.MessageId] = struct{}{}
	}
	for _, message := range event.Records {
		stage, err := h.handleMessage(ctx, message)
		if err != nil {
			h.logger.WarnContext(ctx, "Archive message will retry", "message_id", message.MessageId, "stage", stage)
			response.BatchItemFailures = append(response.BatchItemFailures,
				events.SQSBatchItemFailure{ItemIdentifier: message.MessageId})
		}
	}
	return response, nil
}

type archiveRecord struct {
	dataset domain.Dataset
	object  ports.ArchiveObject
}

func (h *ArchiveHandler) handleMessage(ctx context.Context, message events.SQSMessage) (string, error) {
	if err := ctx.Err(); err != nil {
		return "context", err
	}
	if message.EventSource != "aws:sqs" || message.EventSourceARN != h.queueARN || message.AWSRegion != h.region {
		return "queue", errors.New("unexpected archive queue")
	}
	archives, err := h.decodeArchives(message.Body)
	if err != nil {
		return "event", err
	}
	for _, archive := range archives {
		body, err := h.reader.OpenArchive(ctx, archive.object)
		if err != nil {
			return "read", err
		}
		consumeErr := h.consume(ctx, archive.dataset, archive.object, body)
		closeErr := body.Close()
		if err := errors.Join(consumeErr, closeErr); err != nil {
			return "process", err
		}
	}
	return "", nil
}

func (h *ArchiveHandler) decodeArchives(body string) ([]archiveRecord, error) {
	var message struct {
		events.S3TestEvent
		events.S3Event
	}
	if err := json.Unmarshal([]byte(body), &message); err != nil {
		return nil, fmt.Errorf("decode S3 notification: %w", err)
	}
	if len(message.Records) == 0 && message.Event == "s3:TestEvent" &&
		message.Service == "Amazon S3" && message.Bucket == h.bucket && !message.Time.IsZero() &&
		message.RequestID != "" {
		return nil, nil
	}
	if len(message.Records) == 0 || message.Event != "" {
		return nil, errors.New("unexpected S3 notification envelope")
	}
	archives := make([]archiveRecord, 0, len(message.Records))
	for _, record := range message.Records {
		object := record.S3.Object
		// The Lambda events SDK already decodes the form-encoded key.
		key := object.URLDecodedKey
		if !supportedVersion(record.EventVersion) || record.EventSource != "aws:s3" ||
			record.AWSRegion != h.region || record.S3.Bucket.Name != h.bucket ||
			!strings.HasPrefix(record.EventName, "ObjectCreated:") || record.S3.SchemaVersion != "1.0" ||
			object.Size <= 0 || object.ETag == "" || len(key) > 1024 || !utf8.ValidString(key) ||
			strings.ContainsAny(key, "\x00\r\n") || !strings.HasSuffix(key, ".json.gz") {
			return nil, errors.New("unexpected S3 archive record")
		}
		var dataset domain.Dataset
		switch {
		case strings.HasPrefix(key, "raw/live/"):
			dataset = domain.DatasetLive
		case strings.HasPrefix(key, "raw/simulated/"):
			dataset = domain.DatasetDemo
		default:
			return nil, errors.New("unexpected S3 archive prefix")
		}
		archives = append(archives, archiveRecord{dataset: dataset, object: ports.ArchiveObject{
			Bucket: h.bucket, Key: key, VersionID: object.VersionID, ETag: object.ETag, Size: object.Size,
		}})
	}
	return archives, nil
}

func supportedVersion(version string) bool {
	major, minor, found := strings.Cut(version, ".")
	value, err := strconv.Atoi(minor)
	return found && major == "2" && err == nil && value >= 1
}
