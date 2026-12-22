package httptransport

import (
	"log/slog"
	"net/http"

	"github.com/adithya1605p/urban_pulse/internal/health"
)

func NewRouter(
	logger *slog.Logger,
	healthService *health.Service,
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
