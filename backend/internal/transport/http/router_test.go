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
	"time"

	"github.com/adithya1605p/urban_pulse/internal/health"
	"github.com/adithya1605p/urban_pulse/internal/query"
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

func TestPublicOverviewRouteUsesPendingSeedProjection(t *testing.T) {
	publicService, err := query.NewSeedService(nil, func() time.Time {
		return time.Date(2026, 12, 22, 6, 15, 0, 0, time.UTC)
	})
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(testLogger(), health.NewService(nil), publicService)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/public/overview?metric=aqi", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expected public overview 200, got %d: %s", response.Code, response.Body.String())
	}
	var body struct {
		Selected       any   `json:"station"`
		Stations       []any `json:"stations"`
		StationMetrics []struct {
			Reading any    `json:"reading"`
			Reason  string `json:"reason"`
		} `json:"stationMetrics"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Selected != nil || len(body.Stations) != 14 || len(body.StationMetrics) != 14 {
		t.Fatalf("unexpected overview body: %+v", body)
	}
	if body.StationMetrics[0].Reading != nil || body.StationMetrics[0].Reason != "METHOD_NOT_APPROVED" {
		t.Fatalf("expected explicit AQI unavailability: %+v", body.StationMetrics[0])
	}
}

func TestPublicRouteRejectsInvalidDataset(t *testing.T) {
	publicService, err := query.NewSeedService(nil, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(testLogger(), health.NewService(nil), publicService)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/public/stations?dataset=UNKNOWN", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", response.Code)
	}
	var body ErrorResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != "INVALID_QUERY" || body.FieldErrors["dataset"] == "" {
		t.Fatalf("unexpected validation error: %+v", body)
	}
}
