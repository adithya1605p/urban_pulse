package app

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/config"
)

func TestRunAPIShutdown(t *testing.T) {

	cfg := config.Config{
		AppEnv:    "local",
		HTTPAddr:  "127.0.0.1:0",
		AppOrigin: "http://localhost:5173",
		LogLevel:  slog.LevelInfo,
	}

	logger := NewLogger(
		cfg,
		"urbanpulse-api",
		io.Discard,
	)

	ctx, cancel := context.WithCancel(context.Background())

	cancel()

	result := make(chan error, 1)

	go func() {
		result <- RunAPI(ctx, cfg, logger)
	}()

	select {

	case err := <-result:

		if err != nil {
			t.Fatalf("unexpected shutdown error: %v", err)
		}

	case <-time.After(12 * time.Second):

		t.Fatal("server failed to shut down")
	}
}
