package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/adithya1605p/urban_pulse/internal/app"
	"github.com/adithya1605p/urban_pulse/internal/config"
)

func main() {

	os.Exit(run())
}

func run() int {

	cfg, err := config.Load()
	if err != nil {

		log.Println(
			"Invalid application configuration; check environment variables",
		)

		return 1
	}

	logger := app.NewLogger(
		cfg,
		"urbanpulse-api",
		os.Stdout,
	)

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)

	defer stop()

	logger.Info("Initializing UrbanPulse API")

	if err := app.RunAPI(ctx, cfg, logger); err != nil {

		logger.Error(
			"Application stopped with error",
			"error", err.Error(),
		)

		return 1
	}

	logger.Info("UrbanPulse API exited successfully")

	return 0
}
