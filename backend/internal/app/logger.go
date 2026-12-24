package app

import (
	"io"
	"log/slog"

	"github.com/adithya1605p/urban_pulse/internal/config"
)

func NewLogger(
	cfg config.Config,
	service string,
	output io.Writer,
) *slog.Logger {

	options := &slog.HandlerOptions{
		Level: cfg.LogLevel,

		ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {

			if len(groups) == 0 && attr.Key == slog.TimeKey {
				return slog.Time(slog.TimeKey, attr.Value.Time().UTC())
			}

			return attr
		},
	}

	var handler slog.Handler

	if cfg.AppEnv == "local" {
		handler = slog.NewTextHandler(output, options)
	} else {
		handler = slog.NewJSONHandler(output, options)
	}

	return slog.New(handler).With(
		"service", service,
		"environment", cfg.AppEnv,
	)
}
