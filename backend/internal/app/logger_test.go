package app

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/config"
)

func TestLoggerLocalFormat(t *testing.T) {

	var output bytes.Buffer

	cfg := config.Config{
		AppEnv:   "local",
		LogLevel: slog.LevelInfo,
	}

	logger := NewLogger(cfg, "urbanpulse-api", &output)

	logger.Info("server started", "port", 8080)

	result := output.String()

	expected := []string{
		"level=INFO",
		`msg="server started"`,
		"service=urbanpulse-api",
		"environment=local",
		"port=8080",
	}

	for _, value := range expected {
		if !strings.Contains(result, value) {
			t.Errorf("expected log to contain %q, got %q", value, result)
		}
	}
}

func TestLoggerJSONFormat(t *testing.T) {

	var output bytes.Buffer

	cfg := config.Config{
		AppEnv:   "dev",
		LogLevel: slog.LevelInfo,
	}

	logger := NewLogger(cfg, "urbanpulse-api", &output)

	logger.Info("server started", "port", 8080)

	var result map[string]any

	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON log: %v", err)
	}

	expected := map[string]any{
		"level":       "INFO",
		"msg":         "server started",
		"service":     "urbanpulse-api",
		"environment": "dev",
		"port":        float64(8080),
	}

	for key, value := range expected {
		if result[key] != value {
			t.Errorf(
				"field %q: expected %v, got %v",
				key,
				value,
				result[key],
			)
		}
	}
}

func TestLoggerLevelFiltering(t *testing.T) {

	tests := []struct {
		name     string
		level    slog.Level
		expected []string
		excluded []string
	}{
		{
			name:  "debug level",
			level: slog.LevelDebug,
			expected: []string{
				"debug message",
				"info message",
				"warn message",
				"error message",
			},
		},
		{
			name:  "info level",
			level: slog.LevelInfo,
			expected: []string{
				"info message",
				"warn message",
				"error message",
			},
			excluded: []string{
				"debug message",
			},
		},
		{
			name:  "warn level",
			level: slog.LevelWarn,
			expected: []string{
				"warn message",
				"error message",
			},
			excluded: []string{
				"debug message",
				"info message",
			},
		},
		{
			name:  "error level",
			level: slog.LevelError,
			expected: []string{
				"error message",
			},
			excluded: []string{
				"debug message",
				"info message",
				"warn message",
			},
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			var output bytes.Buffer

			cfg := config.Config{
				AppEnv:   "local",
				LogLevel: tt.level,
			}

			logger := NewLogger(
				cfg,
				"urbanpulse-api",
				&output,
			)

			logger.Debug("debug message")
			logger.Info("info message")
			logger.Warn("warn message")
			logger.Error("error message")

			result := output.String()

			for _, message := range tt.expected {
				if !strings.Contains(result, message) {
					t.Errorf("expected message %q", message)
				}
			}

			for _, message := range tt.excluded {
				if strings.Contains(result, message) {
					t.Errorf("unexpected message %q", message)
				}
			}
		})
	}
}

func TestLoggerUTCTimestamp(t *testing.T) {

	var output bytes.Buffer

	cfg := config.Config{
		AppEnv:   "dev",
		LogLevel: slog.LevelInfo,
	}

	logger := NewLogger(cfg, "urbanpulse-api", &output)

	logger.Info("timestamp test")

	var result map[string]any

	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON log: %v", err)
	}

	timestamp, ok := result["time"].(string)
	if !ok {
		t.Fatal("timestamp is missing or invalid")
	}

	parsed, err := time.Parse(time.RFC3339Nano, timestamp)
	if err != nil {
		t.Fatalf("invalid timestamp: %v", err)
	}

	_, offset := parsed.Zone()

	if offset != 0 || !strings.HasSuffix(timestamp, "Z") {
		t.Errorf("expected UTC timestamp, got %q", timestamp)
	}
}
