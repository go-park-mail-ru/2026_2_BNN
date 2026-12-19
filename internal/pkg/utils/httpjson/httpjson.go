package httpjson

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/mailru/easyjson"
)

func Write(w http.ResponseWriter, r *http.Request, status int, value easyjson.Marshaler) {
	data, err := easyjson.Marshal(value)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(data); err != nil {
		slog.WarnContext(r.Context(), "Failed to write response", "error", err)
	}
}

func RequestError(w http.ResponseWriter, r *http.Request, err error) {
	var sizeErr *http.MaxBytesError
	if errors.As(err, &sizeErr) {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}

	slog.WarnContext(r.Context(), "Bad request", "error", err)
	w.WriteHeader(http.StatusBadRequest)
}

func ResponseError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "Request failed", "error", err)
	w.WriteHeader(http.StatusInternalServerError)
}
