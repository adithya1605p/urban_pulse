package app

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/config"
	"github.com/adithya1605p/urban_pulse/internal/health"
	httptransport "github.com/adithya1605p/urban_pulse/internal/transport/http"
)

func TestDevFailsClosedWithoutDurablePublicData(t *testing.T) {
	publicService, stop, err := publicQueryService(config.Config{AppEnv: "dev"}, slog.New(slog.DiscardHandler))
	defer stop()
	if err != nil {
		t.Fatal(err)
	}
	router := httptransport.NewRouter(slog.New(slog.DiscardHandler), health.NewService(nil), publicService)
	for path, want := range map[string]int{
		"/healthz":                http.StatusOK,
		"/readyz":                 http.StatusServiceUnavailable,
		"/api/v1/public/stations": http.StatusServiceUnavailable,
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != want {
			t.Errorf("%s returned %d, want %d", path, response.Code, want)
		}
	}
}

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
