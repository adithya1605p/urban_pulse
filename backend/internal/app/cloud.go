package app

import (
	"context"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/dynamo"
	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/config"
	"github.com/adithya1605p/urban_pulse/internal/health"
	"github.com/adithya1605p/urban_pulse/internal/query"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
)

func configurePublicQuery(ctx context.Context, cfg config.Config) (*query.Service, health.Checker, error) {
	if cfg.AppEnv != "dev" || cfg.CloudCatalogPath == "" {
		service, err := publicQueryService(cfg)
		return service, nil, err
	}
	project, err := catalog.LoadProjectFile(cfg.CloudCatalogPath)
	if err != nil {
		return nil, nil, err
	}
	awsConfig, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, nil, err
	}
	store, err := dynamo.NewStore(dynamodb.NewFromConfig(awsConfig), cfg.TelemetryTable, "", project)
	if err != nil {
		return nil, nil, err
	}
	service, err := query.NewCatalogService(project, store, time.Now)
	return service, store.Check, err
}
