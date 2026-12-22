package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/memory"
	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/config"
	"github.com/adithya1605p/urban_pulse/internal/health"
	"github.com/adithya1605p/urban_pulse/internal/query"
	httptransport "github.com/adithya1605p/urban_pulse/internal/transport/http"
)

func RunAPI(
	ctx context.Context,
	cfg config.Config,
	logger *slog.Logger,
) error {

	healthService := health.NewService(nil)
	publicService, check, stopRuntime, err := configurePublicQuery(ctx, cfg, logger)
	if err != nil {
		return fmt.Errorf("initialize public catalog: %w", err)
	}
	if check != nil {
		healthService = health.NewService(check)
	}
	defer stopRuntime()

	authOptions, err := configureAuth(ctx, cfg, logger)
	if err != nil {
		return fmt.Errorf("initialize auth: %w", err)
	}

	router := httptransport.NewRouterWithOptions(
		logger,
		healthService,
		httptransport.Options{Public: publicService, Auth: authOptions},
	)

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      25 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 * 1024,
	}

	listener, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("create HTTP listener: %w", err)
	}

	logger.Info(
		"HTTP server started",
		"address", listener.Addr().String(),
	)

	serverErrors := make(chan error, 1)

	go func() {

		serverErrors <- server.Serve(listener)
	}()

	select {

	case err := <-serverErrors:

		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("HTTP server: %w", err)
		}

		return nil

	case <-ctx.Done():

		logger.Info("HTTP server shutdown initiated")
	}

	healthService.BeginShutdown()

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)

	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {

		_ = server.Close()

		<-serverErrors

		return fmt.Errorf("graceful shutdown failed: %w", err)
	}

	if err := <-serverErrors; err != nil &&
		!errors.Is(err, http.ErrServerClosed) {

		return fmt.Errorf("HTTP server shutdown: %w", err)
	}

	logger.Info("HTTP server stopped")

	return nil
}

func publicQueryService(cfg config.Config, logger *slog.Logger) (*query.Service, func(), error) {
	if cfg.AppEnv != "local" {
		// Keep cloud preview probes available while durable dependencies are pending.
		return nil, func() {}, nil
	}
	if cfg.LocalCatalogPath == "" {
		service, err := query.NewSeedService(nil, time.Now)
		return service, func() {}, err
	}
	project, err := catalog.LoadProjectFile(cfg.LocalCatalogPath)
	if err != nil {
		return nil, func() {}, err
	}
	store, err := memory.NewReadingStore(48)
	if err != nil {
		return nil, func() {}, err
	}
	service, err := query.NewCatalogService(project, store, time.Now)
	if err != nil {
		return nil, func() {}, err
	}
	stop := startLocalArchiveRuntime(cfg.LocalIngestionDir, project, store, logger)
	return service, stop, nil
}
