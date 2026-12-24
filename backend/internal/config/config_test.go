package config

import (
	"log/slog"
	"os"
	"strings"
	"testing"
)

func clearEnv(t *testing.T) {
	t.Helper()

	keys := []string{
		"APP_ENV",
		"HTTP_ADDR",
		"APP_ORIGIN",
		"LOG_LEVEL",
		"LOCAL_CATALOG_PATH",
		"LIVE_CATALOG_PATH",
		"TELEMETRY_TABLE",
		"LOCAL_AUTH_ACCOUNTS_PATH",
		"AUTH_TABLE",
		"TRUSTED_PROXY_CIDRS",
	}

	for _, key := range keys {
		t.Setenv(key, "")

		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLoadLocalDefaults(t *testing.T) {

	clearEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := Config{
		AppEnv:    "local",
		HTTPAddr:  "127.0.0.1:8080",
		AppOrigin: "http://localhost:5173",
		LogLevel:  slog.LevelInfo,
	}

	if cfg != expected {
		t.Errorf("expected %+v, got %+v", expected, cfg)
	}
}

func TestLoadDevConfig(t *testing.T) {

	clearEnv(t)

	t.Setenv("APP_ENV", "dev")
	t.Setenv("HTTP_ADDR", "0.0.0.0:8080")
	t.Setenv("APP_ORIGIN", "https://urbanpulse.example")
	t.Setenv("LOG_LEVEL", "debug")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := Config{
		AppEnv:    "dev",
		HTTPAddr:  "0.0.0.0:8080",
		AppOrigin: "https://urbanpulse.example",
		LogLevel:  slog.LevelDebug,
	}

	if cfg != expected {
		t.Errorf("expected %+v, got %+v", expected, cfg)
	}
}

func TestLoadInvalidConfig(t *testing.T) {

	tests := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{
			name: "invalid environment",
			env: map[string]string{
				"APP_ENV": "invalid",
			},
			wantErr: "invalid APP_ENV",
		},
		{
			name: "invalid HTTP address",
			env: map[string]string{
				"HTTP_ADDR": "invalid-address",
			},
			wantErr: "invalid HTTP_ADDR",
		},
		{
			name: "invalid port",
			env: map[string]string{
				"HTTP_ADDR": "127.0.0.1:99999",
			},
			wantErr: "invalid HTTP_ADDR port",
		},
		{
			name: "unsafe local binding",
			env: map[string]string{
				"HTTP_ADDR": "0.0.0.0:8080",
			},
			wantErr: "local environment must use a loopback address",
		},
		{
			name: "invalid origin",
			env: map[string]string{
				"APP_ORIGIN": "localhost:5173",
			},
			wantErr: "APP_ORIGIN",
		},
		{
			name: "origin contains path",
			env: map[string]string{
				"APP_ORIGIN": "http://localhost:5173/dashboard",
			},
			wantErr: "APP_ORIGIN must contain only scheme and host",
		},
		{
			name: "invalid log level",
			env: map[string]string{
				"LOG_LEVEL": "verbose",
			},
			wantErr: "invalid LOG_LEVEL",
		},
		{
			name: "dev requires HTTPS origin",
			env: map[string]string{
				"APP_ENV":    "dev",
				"HTTP_ADDR":  "0.0.0.0:8080",
				"APP_ORIGIN": "http://urbanpulse.example",
			},
			wantErr: "dev environment requires an HTTPS APP_ORIGIN",
		},
		{
			name: "dev rejects local catalog override",
			env: map[string]string{
				"APP_ENV":            "dev",
				"LOCAL_CATALOG_PATH": "fixture.json",
			},
			wantErr: "LOCAL_CATALOG_PATH",
		},
		{
			name: "dev missing HTTP address",
			env: map[string]string{
				"APP_ENV":    "dev",
				"APP_ORIGIN": "https://urbanpulse.example",
			},
			wantErr: "invalid HTTP_ADDR",
		},
		{
			name: "dev missing origin",
			env: map[string]string{
				"APP_ENV":   "dev",
				"HTTP_ADDR": "0.0.0.0:8080",
			},
			wantErr: "APP_ORIGIN",
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			clearEnv(t)

			for key, value := range tt.env {
				t.Setenv(key, value)
			}

			_, err := Load()

			if err == nil {
				t.Fatal("expected an error, got nil")
			}

			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf(
					"expected error containing %q, got %q",
					tt.wantErr,
					err.Error(),
				)
			}
		})
	}
}

func TestAuthConfig(t *testing.T) {
	clearEnv(t)
	t.Setenv("LOCAL_AUTH_ACCOUNTS_PATH", ".local/accounts.json")
	t.Setenv("TRUSTED_PROXY_CIDRS", "10.0.0.0/8, 192.168.1.7/32")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LocalAuthAccountsPath != ".local/accounts.json" || len(cfg.TrustedProxies()) != 2 {
		t.Fatalf("unexpected auth config %+v", cfg)
	}

	for _, bad := range []string{"10.0.0.1", "0.0.0.0/0", "10.0.0.0/8,,"} {
		clearEnv(t)
		t.Setenv("TRUSTED_PROXY_CIDRS", bad)
		if _, err := Load(); err == nil {
			t.Fatalf("TRUSTED_PROXY_CIDRS=%q must be rejected", bad)
		}
	}

	clearEnv(t)
	t.Setenv("APP_ENV", "dev")
	t.Setenv("HTTP_ADDR", "0.0.0.0:8080")
	t.Setenv("APP_ORIGIN", "https://urbanpulse.example")
	t.Setenv("LOCAL_AUTH_ACCOUNTS_PATH", ".local/accounts.json")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "APP_ENV=local") {
		t.Fatalf("local accounts file must be refused in dev, got %v", err)
	}

	clearEnv(t)
	t.Setenv("APP_ENV", "dev")
	t.Setenv("HTTP_ADDR", "0.0.0.0:8080")
	t.Setenv("APP_ORIGIN", "https://urbanpulse.example")
	t.Setenv("AUTH_TABLE", "urbanpulse-dev-auth")
	cfg, err = Load()
	if err != nil || cfg.AuthTable != "urbanpulse-dev-auth" {
		t.Fatalf("dev auth table = %+v, %v", cfg, err)
	}
	t.Setenv("AUTH_TABLE", "bad table!")
	if _, err := Load(); err == nil {
		t.Fatal("invalid AUTH_TABLE must be rejected")
	}

	clearEnv(t)
	t.Setenv("AUTH_TABLE", "urbanpulse-dev-auth")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "APP_ENV=dev") {
		t.Fatalf("AUTH_TABLE must be refused in local, got %v", err)
	}
}
