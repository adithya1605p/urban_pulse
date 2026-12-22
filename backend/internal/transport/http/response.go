package httptransport

import (
	"encoding/json"
	"net/http"
)

type ErrorResponse struct {
	Code        string            `json:"code"`
	Message     string            `json:"message"`
	RequestID   string            `json:"requestId"`
	FieldErrors map[string]string `json:"fieldErrors,omitempty"`
}

func writeJSON(
	w http.ResponseWriter,
	status int,
	data any,
) {

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(data)
}

func writeError(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	code string,
	message string,
) {

	response := ErrorResponse{
		Code:      code,
		Message:   message,
		RequestID: RequestID(r),
	}

	writeJSON(w, status, response)
}

func writeFieldError(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	code string,
	message string,
	field string,
) {
	response := ErrorResponse{Code: code, Message: message, RequestID: RequestID(r), FieldErrors: map[string]string{field: message}}
	writeJSON(w, status, response)
}
