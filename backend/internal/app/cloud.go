package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/dynamo"
	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/config"
	"github.com/adithya1605p/urban_pulse/internal/health"
	"github.com/adithya1605p/urban_pulse/internal/query"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
)

func configurePublicQuery(ctx context.Context, cfg config.Config, logger *slog.Logger) (*query.Service, health.Checker, func(), error) {
	if cfg.AppEnv != "dev" || cfg.CloudCatalogPath == "" {
		service, stop, err := publicQueryService(cfg, logger)
		return service, nil, stop, err
	}
	project, err := catalog.LoadProjectFile(cfg.CloudCatalogPath)
	if err != nil {
		return nil, nil, func() {}, err
	}
	awsConfig, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, nil, func() {}, err
	}
	store, err := dynamo.NewStore(dynamodb.NewFromConfig(awsConfig), cfg.TelemetryTable, "", project)
	if err != nil {
		return nil, nil, func() {}, err
	}
	service, err := query.NewCatalogService(project, store, time.Now)
	return service, store.Check, func() {}, err
}
