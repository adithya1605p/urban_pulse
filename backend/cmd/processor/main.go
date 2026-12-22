package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/dynamo"
	archivestore "github.com/adithya1605p/urban_pulse/internal/adapter/s3"
	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/processing"
	lambdatransport "github.com/adithya1605p/urban_pulse/internal/transport/lambda"
	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

const maxCompressed = 8 * 1024 * 1024

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	handler, err := configure(ctx, logger)
	cancel()
	if err != nil {
		logger.Error("Processor initialization failed", "error", err.Error())
		os.Exit(1)
	}
	lambda.Start(handler)
}

func configure(ctx context.Context, logger *slog.Logger) (func(context.Context, json.RawMessage) (any, error), error) {
	params := make(map[string]string)
	for _, name := range []string{"LIVE_CATALOG_PATH", "TELEMETRY_TABLE", "OPS_TABLE", "DATA_BUCKET", "DATA_BUCKET_OWNER", "RAW_QUEUE_ARN"} {
		params[name] = os.Getenv(name)
		if params[name] == "" {
			return nil, fmt.Errorf("%s is required", name)
		}
	}
	project, err := catalog.LoadProjectFile(params["LIVE_CATALOG_PATH"])
	if err != nil {
		return nil, err
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, err
	}
	store, err := dynamo.NewStore(dynamodb.NewFromConfig(cfg), params["TELEMETRY_TABLE"], params["OPS_TABLE"], project)
	if err != nil {
		return nil, err
	}
	reader, err := archivestore.NewArchiveReader(s3.NewFromConfig(cfg), params["DATA_BUCKET"], params["DATA_BUCKET_OWNER"], maxCompressed)
	if err != nil {
		return nil, err
	}
	decoder, err := ingestion.NewArchiveDecoder(ingestion.ArchiveLimits{
		MaxCompressedBytes: maxCompressed, MaxDecompressedBytes: 32 * 1024 * 1024,
	})
	if err != nil {
		return nil, err
	}
	processor, err := processing.NewLiveArchiveProcessor(decoder, store, store, 2*1024*1024, 5*time.Minute, time.Now)
	if err != nil {
		return nil, err
	}
	worker, err := processing.NewLiveWorker(processor, store, project, time.Now)
	if err != nil {
		return nil, err
	}
	handler, err := lambdatransport.NewArchiveHandler(params["RAW_QUEUE_ARN"], params["DATA_BUCKET"], reader, worker.Consume, logger)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var event struct {
			events.SQSEvent
			Kind string `json:"kind"`
		}
		if err := json.Unmarshal(raw, &event); err != nil {
			return nil, errors.New("invalid processor event")
		}
		if event.Kind == "RECOMPUTE_DIRTY_HOURS" && event.Records == nil {
			return worker.Drain(ctx)
		}
		if event.Kind != "" || len(event.Records) == 0 {
			return nil, errors.New("unsupported processor event")
		}
		return handler.Handle(ctx, event.SQSEvent)
	}, nil
}
