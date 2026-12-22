package app

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/adithya1605p/urban_pulse/internal/adapter/dynamo"
	"github.com/adithya1605p/urban_pulse/internal/adapter/localfile"
	"github.com/adithya1605p/urban_pulse/internal/adapter/memory"
	"github.com/adithya1605p/urban_pulse/internal/auth"
	"github.com/adithya1605p/urban_pulse/internal/config"
	"github.com/adithya1605p/urban_pulse/internal/ports"
	httptransport "github.com/adithya1605p/urban_pulse/internal/transport/http"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
)

// configureAuth returns nil (auth routes answer 503) unless a store is
// configured. APP_ENV=dev uses the DynamoDB auth table with the __Host-
// Secure cookie and never falls back to memory. Local sign-in uses the
// process-local adapter loaded from the hashed accounts file.
func configureAuth(ctx context.Context, cfg config.Config, logger *slog.Logger) (*httptransport.AuthOptions, error) {
	if cfg.AppEnv == "dev" {
		if cfg.AuthTable == "" {
			logger.Info("sign-in disabled: AUTH_TABLE is not configured")
			return nil, nil
		}
		awsConfig, err := awsconfig.LoadDefaultConfig(ctx)
		if err != nil {
			return nil, fmt.Errorf("load AWS config: %w", err)
		}
		store, err := dynamo.NewAuthStore(dynamodb.NewFromConfig(awsConfig), cfg.AuthTable)
		if err != nil {
			return nil, err
		}
		return devAuthOptions(store, cfg, logger)
	}
	if cfg.AppEnv != "local" || cfg.LocalAuthAccountsPath == "" {
		logger.Info("sign-in disabled: no auth store configured")
		return nil, nil
	}
	accounts, err := localfile.LoadAccounts(cfg.LocalAuthAccountsPath)
	if err != nil {
		return nil, fmt.Errorf("load local accounts: %w", err)
	}
	store := memory.NewAuthStore()
	for _, user := range accounts.Users {
		if err := store.CreateUser(ctx, user); err != nil {
			return nil, fmt.Errorf("load local account %q: %w", user.ID, err)
		}
	}
	service, err := auth.NewService(store, auth.DefaultConfig())
	if err != nil {
		return nil, err
	}
	options := &httptransport.AuthOptions{
		Service:        service,
		AllowedOrigin:  cfg.AppOrigin,
		CookieName:     httptransport.LocalSessionCookie,
		SecureCookie:   strings.HasPrefix(cfg.AppOrigin, "https://"),
		TrustedProxies: cfg.TrustedProxies(),
	}
	if err := options.Validate(); err != nil {
		return nil, err
	}
	logger.Info("local sign-in enabled", "accounts", len(accounts.Users))
	return options, nil
}

// devAuthOptions binds a durable store to the production cookie policy.
func devAuthOptions(store ports.AuthStore, cfg config.Config, logger *slog.Logger) (*httptransport.AuthOptions, error) {
	service, err := auth.NewService(store, auth.DefaultConfig())
	if err != nil {
		return nil, err
	}
	options := &httptransport.AuthOptions{
		Service:        service,
		AllowedOrigin:  cfg.AppOrigin,
		CookieName:     httptransport.ProductionSessionCookie,
		SecureCookie:   true,
		TrustedProxies: cfg.TrustedProxies(),
	}
	if err := options.Validate(); err != nil {
		return nil, err
	}
	if len(options.TrustedProxies) == 0 {
		logger.Warn("TRUSTED_PROXY_CIDRS is empty: every client shares the edge proxy's login rate limit")
	}
	logger.Info("sign-in enabled", "store", "dynamodb", "table", cfg.AuthTable)
	return options, nil
}
