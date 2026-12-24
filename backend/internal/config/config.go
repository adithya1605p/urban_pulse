package config

import (
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	AppEnv            string
	HTTPAddr          string
	AppOrigin         string
	LogLevel          slog.Level
	LocalCatalogPath  string
	LocalIngestionDir string
	CloudCatalogPath  string
	TelemetryTable    string
	// LocalAuthAccountsPath enables local sign-in from a hashed accounts
	// file written by adminctl seed. APP_ENV=local only.
	LocalAuthAccountsPath string
	// AuthTable is the DynamoDB auth table that enables durable sign-in.
	// APP_ENV=dev only.
	AuthTable string
	// TrustedProxyCIDRs is a validated comma-separated list of edge
	// networks whose X-Forwarded-For is believed for rate limiting.
	TrustedProxyCIDRs string
}

func Load() (Config, error) {

	cfg := Config{
		AppEnv: envOr("APP_ENV", "local"),
	}

	switch cfg.AppEnv {

	case "local":
		cfg.HTTPAddr = envOr("HTTP_ADDR", "127.0.0.1:8080")
		cfg.AppOrigin = envOr("APP_ORIGIN", "http://localhost:5173")
		cfg.LocalCatalogPath = os.Getenv("LOCAL_CATALOG_PATH")
		cfg.LocalIngestionDir = os.Getenv("LOCAL_INGESTION_DIR")
		cfg.LocalAuthAccountsPath = os.Getenv("LOCAL_AUTH_ACCOUNTS_PATH")
		if os.Getenv("AUTH_TABLE") != "" {
			return Config{}, fmt.Errorf("AUTH_TABLE requires APP_ENV=dev")
		}

	case "dev":
		if os.Getenv("LOCAL_CATALOG_PATH") != "" {
			return Config{}, fmt.Errorf("LOCAL_CATALOG_PATH requires APP_ENV=local")
		}
		if os.Getenv("LOCAL_AUTH_ACCOUNTS_PATH") != "" {
			return Config{}, fmt.Errorf("LOCAL_AUTH_ACCOUNTS_PATH requires APP_ENV=local")
		}
		cfg.HTTPAddr = os.Getenv("HTTP_ADDR")
		cfg.AppOrigin = os.Getenv("APP_ORIGIN")
		cfg.CloudCatalogPath = os.Getenv("LIVE_CATALOG_PATH")
		cfg.TelemetryTable = os.Getenv("TELEMETRY_TABLE")
		if (cfg.CloudCatalogPath == "") != (cfg.TelemetryTable == "") {
			return Config{}, fmt.Errorf("LIVE_CATALOG_PATH and TELEMETRY_TABLE must be configured together")
		}
		cfg.AuthTable = os.Getenv("AUTH_TABLE")
		if cfg.AuthTable != "" && !validTableName(cfg.AuthTable) {
			return Config{}, fmt.Errorf("invalid AUTH_TABLE")
		}

	default:
		return Config{}, fmt.Errorf("invalid APP_ENV: %q", cfg.AppEnv)
	}

	level, err := parseLogLevel(envOr("LOG_LEVEL", "info"))
	if err != nil {
		return Config{}, err
	}

	cfg.LogLevel = level
	cfg.TrustedProxyCIDRs = strings.TrimSpace(os.Getenv("TRUSTED_PROXY_CIDRS"))

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) validate() error {

	host, port, err := net.SplitHostPort(c.HTTPAddr)
	if err != nil {
		return fmt.Errorf("invalid HTTP_ADDR: %w", err)
	}

	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return fmt.Errorf("invalid HTTP_ADDR port: %q", port)
	}

	if c.AppEnv == "local" {
		ip := net.ParseIP(host)

		if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return fmt.Errorf(
				"local environment must use a loopback address",
			)
		}
	}

	origin, err := url.Parse(c.AppOrigin)
	if err != nil {
		return fmt.Errorf("invalid APP_ORIGIN: %w", err)
	}

	if origin.Hostname() == "" ||
		origin.User != nil ||
		origin.Path != "" ||
		origin.RawQuery != "" ||
		origin.ForceQuery ||
		origin.Fragment != "" {
		return fmt.Errorf("APP_ORIGIN must contain only scheme and host")
	}

	if origin.Scheme != "http" && origin.Scheme != "https" {
		return fmt.Errorf("APP_ORIGIN must use HTTP or HTTPS")
	}

	if c.AppEnv == "dev" && origin.Scheme != "https" {
		return fmt.Errorf("dev environment requires an HTTPS APP_ORIGIN")
	}

	if _, err := parseTrustedProxies(c.TrustedProxyCIDRs); err != nil {
		return err
	}

	return nil
}

func envOr(key string, fallback string) string {

	if value, exists := os.LookupEnv(key); exists {
		return value
	}

	return fallback
}

func parseLogLevel(value string) (slog.Level, error) {

	switch strings.ToLower(value) {

	case "debug":
		return slog.LevelDebug, nil

	case "info":
		return slog.LevelInfo, nil

	case "warn":
		return slog.LevelWarn, nil

	case "error":
		return slog.LevelError, nil

	default:
		return slog.LevelInfo, fmt.Errorf(
			"invalid LOG_LEVEL: %q", value,
		)
	}
}

// TrustedProxies returns the parsed TRUSTED_PROXY_CIDRS. Load has already
// validated the value.
func (c Config) TrustedProxies() []netip.Prefix {
	prefixes, _ := parseTrustedProxies(c.TrustedProxyCIDRs)
	return prefixes
}

func parseTrustedProxies(value string) ([]netip.Prefix, error) {
	if value == "" {
		return nil, nil
	}
	var prefixes []netip.Prefix
	for _, item := range strings.Split(value, ",") {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(item))
		if err != nil {
			return nil, fmt.Errorf("invalid TRUSTED_PROXY_CIDRS entry %q", strings.TrimSpace(item))
		}
		if prefix.Bits() == 0 {
			return nil, fmt.Errorf("TRUSTED_PROXY_CIDRS must not trust every address")
		}
		prefixes = append(prefixes, prefix.Masked())
	}
	return prefixes, nil
}

// validTableName follows DynamoDB's table naming rules.
func validTableName(name string) bool {
	if len(name) < 3 || len(name) > 255 {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
		default:
			return false
		}
	}
	return true
}
