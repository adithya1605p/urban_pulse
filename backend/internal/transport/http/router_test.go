package httptransport

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adithya1605p/urban_pulse/internal/health"
)

func testLogger() *slog.Logger {

	return slog.New(
		slog.NewTextHandler(io.Discard, nil),
	)
}

func TestRoutes(t *testing.T) {

	service := health.NewService(nil)

	router := NewRouter(testLogger(), service)

	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
	}{
		{
			name:       "liveness",
			method:     http.MethodGet,
			path:       "/healthz",
			wantStatus: http.StatusOK,
		},
		{
			name:       "not ready",
			method:     http.MethodGet,
			path:       "/readyz",
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:       "invalid method",
			method:     http.MethodPost,
			path:       "/healthz",
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "unknown endpoint",
			method:     http.MethodGet,
			path:       "/unknown",
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			request := httptest.NewRequest(
				tt.method,
				tt.path,
				nil,
			)

			response := httptest.NewRecorder()

			router.ServeHTTP(response, request)

			if response.Code != tt.wantStatus {
				t.Errorf(
					"expected status %d, got %d",
					tt.wantStatus,
					response.Code,
				)
			}

			if response.Header().Get("Content-Type") != "application/json" {
				t.Error("expected JSON response")
			}

			if response.Header().Get("X-Request-ID") == "" {
				t.Error("request ID is missing")
			}
		})
	}
}

func TestReadyEndpoint(t *testing.T) {

	service := health.NewService(
		func(ctx context.Context) error {
			return nil
		},
	)

	router := NewRouter(testLogger(), service)

	request := httptest.NewRequest(
		http.MethodGet,
		"/readyz",
		nil,
	)

	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Errorf(
			"expected status 200, got %d",
			response.Code,
		)
	}
}

func TestErrorResponse(t *testing.T) {

	router := NewRouter(
		testLogger(),
		health.NewService(nil),
	)

	request := httptest.NewRequest(
		http.MethodGet,
		"/unknown",
		nil,
	)

	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	var result ErrorResponse

	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}

	if result.Code != "NOT_FOUND" {
		t.Errorf("unexpected error code: %s", result.Code)
	}

	if result.RequestID != response.Header().Get("X-Request-ID") {
		t.Error("request ID does not match response header")
	}
}

func TestPanicRecovery(t *testing.T) {

	handler := middleware(
		testLogger(),
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			panic("internal implementation details")
		}),
	)

	request := httptest.NewRequest(
		http.MethodGet,
		"/test",
		nil,
	)

	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Errorf(
			"expected status 500, got %d",
			response.Code,
		)
	}

	if strings.Contains(
		response.Body.String(),
		"internal implementation details",
	) {
		t.Error("panic details must not be exposed")
	}
}

func TestOversizedRequest(t *testing.T) {

	router := NewRouter(
		testLogger(),
		health.NewService(nil),
	)

	body := strings.NewReader(
		strings.Repeat("a", int(maxBodyBytes)+1),
	)

	request := httptest.NewRequest(
		http.MethodPost,
		"/healthz",
		body,
	)

	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Errorf(
			"expected status 413, got %d",
			response.Code,
		)
	}
}
