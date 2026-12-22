package app

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/memory"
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

func TestConfigureAuthLocalAccountsFile(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{AppEnv: "local", AppOrigin: "http://localhost:5173"}
	options, err := configureAuth(context.Background(), cfg, logger)
	if err != nil || options != nil {
		t.Fatalf("auth must stay disabled without an accounts file: %v %v", options, err)
	}

	cfg.LocalAuthAccountsPath = filepath.Join(t.TempDir(), "accounts.json")
	options, err = configureAuth(context.Background(), cfg, logger)
	if err != nil || options == nil {
		t.Fatalf("missing accounts file must enable an empty local store: %v", err)
	}
	if options.CookieName != "env_session_local" || options.SecureCookie {
		t.Fatalf("local HTTP must use the distinct non-Secure cookie: %+v", options)
	}

	if err := os.WriteFile(cfg.LocalAuthAccountsPath, []byte(`{"schemaVersion":"9"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := configureAuth(context.Background(), cfg, logger); err == nil {
		t.Fatal("an invalid accounts file must fail startup")
	}

	dev := config.Config{AppEnv: "dev", AppOrigin: "https://urbanpulse.example", LocalAuthAccountsPath: "ignored"}
	if options, err := configureAuth(context.Background(), dev, logger); err != nil || options != nil {
		t.Fatal("dev must never fall back to the memory auth store")
	}
}

func TestDevAuthUsesProductionCookie(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	cfg := config.Config{AppEnv: "dev", AppOrigin: "https://urbanpulse.example", AuthTable: "urbanpulse-dev-auth",
		TrustedProxyCIDRs: "10.42.1.0/24"}
	options, err := devAuthOptions(memory.NewAuthStore(), cfg, logger)
	if err != nil {
		t.Fatal(err)
	}
	if options.CookieName != httptransport.ProductionSessionCookie || !options.SecureCookie || len(options.TrustedProxies) != 1 {
		t.Fatalf("dev must use the __Host- Secure cookie behind the edge: %+v", options)
	}
	if options, err := configureAuth(context.Background(), config.Config{AppEnv: "dev", AppOrigin: cfg.AppOrigin}, logger); err != nil || options != nil {
		t.Fatalf("dev without AUTH_TABLE must keep sign-in disabled: %v %v", options, err)
	}
}
