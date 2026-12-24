package httptransport

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"time"
)

const maxBodyBytes int64 = 64 * 1024

type requestIDKey struct{}

func RequestID(r *http.Request) string {

	id, _ := r.Context().Value(requestIDKey{}).(string)

	return id
}

func newRequestID() (string, error) {

	var id [16]byte

	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}

	return hex.EncodeToString(id[:]), nil
}

type responseWriter struct {
	http.ResponseWriter
	statusCode int
	committed  bool
}

func (w *responseWriter) WriteHeader(status int) {

	if w.committed {
		return
	}

	if status >= 100 && status < 200 && status != 101 {
		w.ResponseWriter.WriteHeader(status)
		return
	}

	w.statusCode = status
	w.committed = true

	w.ResponseWriter.WriteHeader(status)
}

func (w *responseWriter) Write(data []byte) (int, error) {

	if !w.committed {
		w.WriteHeader(http.StatusOK)
	}

	return w.ResponseWriter.Write(data)
}

func (w *responseWriter) Unwrap() http.ResponseWriter {

	return w.ResponseWriter
}

func middleware(
	logger *slog.Logger,
	next http.Handler,
) http.Handler {

	return http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {

		start := time.Now()

		id, err := newRequestID()
		if err != nil {

			logger.Error("request ID generation failed")

			writeError(
				w,
				r,
				http.StatusInternalServerError,
				"INTERNAL_ERROR",
				"Internal server error",
			)

			return
		}

		ctx := context.WithValue(
			r.Context(),
			requestIDKey{},
			id,
		)

		r = r.WithContext(ctx)

		writer := &responseWriter{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
		}

		writer.Header().Set("X-Request-ID", id)
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("Cache-Control", "no-store")

		defer func() {

			logger.Info(
				"HTTP request",
				"request_id", id,
				"method", r.Method,
				"route", r.Pattern,
				"status", writer.statusCode,
				"duration_ms", time.Since(start).Milliseconds(),
			)
		}()

		defer func() {

			if recovered := recover(); recovered != nil {

				if recovered == http.ErrAbortHandler {
					panic(recovered)
				}

				logger.Error(
					"HTTP handler panic recovered",
					"request_id", id,
				)

				if writer.committed {
					panic(http.ErrAbortHandler)
				}

				writeError(
					writer,
					r,
					http.StatusInternalServerError,
					"INTERNAL_ERROR",
					"Internal server error",
				)
			}
		}()

		if r.ContentLength > maxBodyBytes {

			writeError(
				writer,
				r,
				http.StatusRequestEntityTooLarge,
				"PAYLOAD_TOO_LARGE",
				"Request body exceeds allowed size",
			)

			return
		}

		r.Body = http.MaxBytesReader(
			writer,
			r.Body,
			maxBodyBytes,
		)

		next.ServeHTTP(writer, r)
	})
}
