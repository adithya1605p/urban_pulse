package app

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/adithya1605p/urban_pulse/internal/adapter/localfile"
	"github.com/adithya1605p/urban_pulse/internal/adapter/memory"
	"github.com/adithya1605p/urban_pulse/internal/auth"
	"github.com/adithya1605p/urban_pulse/internal/config"
	httptransport "github.com/adithya1605p/urban_pulse/internal/transport/http"
)

// configureAuth returns nil (auth routes answer 503) unless a store is
// configured. Local sign-in uses the process-local adapter loaded from the
// hashed accounts file; the durable DynamoDB adapter is not wired yet, so
// APP_ENV=dev never falls back to memory.
func configureAuth(ctx context.Context, cfg config.Config, logger *slog.Logger) (*httptransport.AuthOptions, error) {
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
