package httptransport

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/adithya1605p/urban_pulse/internal/health"
	"github.com/adithya1605p/urban_pulse/internal/query"
)

// Options holds the optional services behind the API routes. A nil field
// keeps its routes answering 503 instead of failing open.
type Options struct {
	Public *query.Service
	Auth   *AuthOptions
}

func NewRouter(
	logger *slog.Logger,
	healthService *health.Service,
	publicServices ...*query.Service,
) http.Handler {
	var options Options
	if len(publicServices) > 0 {
		options.Public = publicServices[0]
	}
	return NewRouterWithOptions(logger, healthService, options)
}

func NewRouterWithOptions(
	logger *slog.Logger,
	healthService *health.Service,
	options Options,
) http.Handler {

	mux := http.NewServeMux()

	mux.HandleFunc(
		"GET /healthz",
		func(w http.ResponseWriter, r *http.Request) {

			writeJSON(
				w,
				http.StatusOK,
				map[string]string{
					"status": "ok",
				},
			)
		},
	)

	mux.HandleFunc(
		"GET /readyz",
		func(w http.ResponseWriter, r *http.Request) {

			if !healthService.Ready(r.Context()) {

				writeError(
					w,
					r,
					http.StatusServiceUnavailable,
					"NOT_READY",
					"Application is not ready",
				)

				return
			}

			writeJSON(
				w,
				http.StatusOK,
				map[string]string{
					"status": "ready",
				},
			)
		},
	)

	methodNotAllowed := func(
		w http.ResponseWriter,
		r *http.Request,
	) {

		w.Header().Set("Allow", "GET, HEAD")

		writeError(
			w,
			r,
			http.StatusMethodNotAllowed,
			"METHOD_NOT_ALLOWED",
			"HTTP method not allowed",
		)
	}

	mux.HandleFunc("/healthz", methodNotAllowed)
	mux.HandleFunc("/readyz", methodNotAllowed)

	publicService := options.Public
	registerAuthRoutes(mux, options.Auth)

	mux.HandleFunc(
		"GET /api/v1/public/stations",
		func(w http.ResponseWriter, r *http.Request) {
			if publicService == nil {
				writeError(w, r, http.StatusServiceUnavailable, "PUBLIC_DATA_UNAVAILABLE", "Public data is unavailable")
				return
			}
			dataset, err := query.ParseDataset(r.URL.Query().Get("dataset"))
			if err != nil {
				writeFieldError(w, r, http.StatusBadRequest, "INVALID_QUERY", "dataset must be LIVE or DEMO", "dataset")
				return
			}
			response, err := publicService.Stations(r.Context(), dataset, r.URL.Query().Get("runId"))
			if err != nil {
				writeQueryError(w, r, err)
				return
			}
			writeJSON(w, http.StatusOK, response)
		},
	)

	mux.HandleFunc(
		"GET /api/v1/public/overview",
		func(w http.ResponseWriter, r *http.Request) {
			if publicService == nil {
				writeError(w, r, http.StatusServiceUnavailable, "PUBLIC_DATA_UNAVAILABLE", "Public data is unavailable")
				return
			}
			queryValues := r.URL.Query()
			dataset, err := query.ParseDataset(queryValues.Get("dataset"))
			if err != nil {
				writeFieldError(w, r, http.StatusBadRequest, "INVALID_QUERY", "dataset must be LIVE or DEMO", "dataset")
				return
			}
			metric, err := query.ParseMetric(queryValues.Get("metric"))
			if err != nil {
				writeFieldError(w, r, http.StatusBadRequest, "INVALID_QUERY", "metric is not supported", "metric")
				return
			}
			window, err := query.ParseWindow(queryValues.Get("window"))
			if err != nil {
				writeFieldError(w, r, http.StatusBadRequest, "INVALID_QUERY", "window must be 1h, 6h, 24h or 7d", "window")
				return
			}
			response, err := publicService.Overview(r.Context(), dataset, queryValues.Get("stationId"), metric, window, queryValues.Get("runId"))
			if err != nil {
				writeQueryError(w, r, err)
				return
			}
			writeJSON(w, http.StatusOK, response)
		},
	)

	mux.HandleFunc(
		"GET /api/v1/public/stations/{stationID}/readings",
		func(w http.ResponseWriter, r *http.Request) {
			if publicService == nil {
				writeError(w, r, http.StatusServiceUnavailable, "PUBLIC_DATA_UNAVAILABLE", "Public data is unavailable")
				return
			}
			queryValues := r.URL.Query()
			dataset, err := query.ParseDataset(queryValues.Get("dataset"))
			if err != nil {
				writeFieldError(w, r, http.StatusBadRequest, "INVALID_QUERY", "dataset must be LIVE or DEMO", "dataset")
				return
			}
			metric, err := query.ParseMetric(queryValues.Get("metric"))
			if err != nil {
				writeFieldError(w, r, http.StatusBadRequest, "INVALID_QUERY", "metric must be a raw metric", "metric")
				return
			}
			window, err := query.ParseWindow(queryValues.Get("window"))
			if err != nil {
				writeFieldError(w, r, http.StatusBadRequest, "INVALID_QUERY", "window must be 1h, 6h, 24h or 7d", "window")
				return
			}
			fromValue, toValue := queryValues.Get("from"), queryValues.Get("to")
			var response any
			if (fromValue == "") != (toValue == "") {
				writeFieldError(w, r, http.StatusBadRequest, "INVALID_QUERY", "from and to must be supplied together", "from")
				return
			}
			if fromValue != "" {
				from, fromErr := query.ParseUTC(fromValue)
				to, toErr := query.ParseUTC(toValue)
				if fromErr != nil || toErr != nil {
					writeFieldError(w, r, http.StatusBadRequest, "INVALID_QUERY", "from and to must be UTC RFC3339 timestamps ending in Z", "from")
					return
				}
				if queryValues.Get("window") != "" {
					writeFieldError(w, r, http.StatusBadRequest, "INVALID_QUERY", "use from/to or window, not both", "window")
					return
				}
				response, err = publicService.HistoryRange(r.Context(), dataset, r.PathValue("stationID"), metric, from, to, queryValues.Get("runId"))
			} else {
				response, err = publicService.History(r.Context(), dataset, r.PathValue("stationID"), metric, window, queryValues.Get("runId"))
			}
			if err != nil {
				writeQueryError(w, r, err)
				return
			}
			writeJSON(w, http.StatusOK, response)
		},
	)

	mux.HandleFunc(
		"/",
		func(w http.ResponseWriter, r *http.Request) {

			writeError(
				w,
				r,
				http.StatusNotFound,
				"NOT_FOUND",
				"Resource not found",
			)
		},
	)

	return middleware(logger, mux)
}

func writeQueryError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, query.ErrStationNotFound):
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Station not found")
	case errors.Is(err, query.ErrRunRequired):
		writeFieldError(w, r, http.StatusBadRequest, "INVALID_QUERY", "runId is required for DEMO and not accepted for LIVE", "runId")
	case errors.Is(err, query.ErrInvalidDataset), errors.Is(err, query.ErrInvalidMetric), errors.Is(err, query.ErrInvalidWindow):
		writeError(w, r, http.StatusBadRequest, "INVALID_QUERY", "Invalid query")
	case errors.Is(err, query.ErrInvalidTimestamp):
		writeError(w, r, http.StatusBadRequest, "INVALID_QUERY", "Invalid UTC timestamp")
	case errors.Is(err, query.ErrDemoUnavailable):
		writeError(w, r, http.StatusServiceUnavailable, "PUBLIC_DATA_UNAVAILABLE", "Public DEMO runs are unavailable")
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		writeError(w, r, http.StatusServiceUnavailable, "REQUEST_CANCELED", "Request could not be completed")
	default:
		message := "Public data is unavailable"
		if strings.Contains(err.Error(), "catalog") {
			message = "Public catalog is unavailable"
		}
		writeError(w, r, http.StatusServiceUnavailable, "PUBLIC_DATA_UNAVAILABLE", message)
	}
}
