// Command collector-lambda is the hem/urbanpulse collector Lambda
// (provided.al2023, executable "bootstrap"). It is invoked by EventBridge
// Scheduler with {"type":"scheduled-sweep","scheduledAt":...} every 30
// minutes and writes one LIVE archive to s3://$DATA_BUCKET/raw/live/.
//
// Environment:
//
//	LIVE_CATALOG_PATH     reviewed catalog, e.g. /opt/catalog/<file>.json from the catalog layer
//	DATA_BUCKET           project bucket
//	DATA_BUCKET_OWNER     expected bucket owner account ID
//	OPENAQ_KEY_PARAMETER  SSM SecureString name holding the OpenAQ key (the value is never logged)
//	LOG_LEVEL             optional: debug, info, warn, error
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/adithya1605p/urban_pulse/ingestion/internal/cloud"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/collector"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/inventory"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/openaq"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-lambda-go/lambdacontext"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

func main() {
	level := slog.LevelInfo
	_ = level.UnmarshalText([]byte(strings.ToUpper(os.Getenv("LOG_LEVEL"))))
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})).With("service", "urbanpulse-collector")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	sweeper, err := configure(ctx, logger)
	cancel()
	if err != nil {
		logger.Error("Collector initialization failed", "error", err.Error())
		os.Exit(1)
	}
	lambda.Start(func(ctx context.Context, raw json.RawMessage) (cloud.Result, error) {
		requestID := ""
		if lc, ok := lambdacontext.FromContext(ctx); ok {
			requestID = lc.AwsRequestID
		}
		result, err := sweeper.Run(ctx, raw, requestID)
		if err != nil {
			logger.Error("Sweep failed", "requestId", requestID, "error", err.Error())
		}
		return result, err
	})
}

func configure(ctx context.Context, logger *slog.Logger) (*cloud.Sweeper, error) {
	params := map[string]string{}
	for _, name := range []string{"LIVE_CATALOG_PATH", "DATA_BUCKET", "DATA_BUCKET_OWNER", "OPENAQ_KEY_PARAMETER"} {
		params[name] = os.Getenv(name)
		if params[name] == "" {
			return nil, fmt.Errorf("%s is required", name)
		}
	}
	project, err := inventory.Load(params["LIVE_CATALOG_PATH"])
	if err != nil {
		return nil, fmt.Errorf("load catalog: %w", err)
	}
	if len(project.Sensors) == 0 {
		return nil, fmt.Errorf("catalog %s has no enabled, approved sensors", project.Version)
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, err
	}
	parameters := ssm.NewFromConfig(cfg)
	var (
		mu     sync.Mutex
		engine *collector.Collector
	)
	// The key is read on first use and cached for the warm container only;
	// a failed read is retried on the next invocation.
	newCollector := func(ctx context.Context) (cloud.Collector, error) {
		mu.Lock()
		defer mu.Unlock()
		if engine != nil {
			return engine, nil
		}
		out, err := parameters.GetParameter(ctx, &ssm.GetParameterInput{Name: aws.String(params["OPENAQ_KEY_PARAMETER"]), WithDecryption: aws.Bool(true)})
		if err != nil {
			return nil, fmt.Errorf("read OpenAQ key parameter: %w", err)
		}
		client, err := openaq.New(aws.ToString(out.Parameter.Value))
		if err != nil {
			return nil, err
		}
		engine = collector.New(client)
		return engine, nil
	}
	logger.Info("Collector ready", "catalogVersion", project.Version, "t0", project.T0.Format(time.RFC3339), "sensors", len(project.Sensors))
	return &cloud.Sweeper{
		Store:     cloud.S3Store{Client: s3.NewFromConfig(cfg), Bucket: params["DATA_BUCKET"], Owner: params["DATA_BUCKET_OWNER"]},
		Catalog:   project,
		Collector: newCollector,
		Now:       time.Now,
		Logger:    logger,
	}, nil
}
