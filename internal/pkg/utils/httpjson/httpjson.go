package httpjson

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"bnn/internal/models"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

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
	if IsUnavailable(err) {
		slog.WarnContext(r.Context(), "Service unavailable", "error", err)
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}

	slog.ErrorContext(r.Context(), "Request failed", "error", err)
	w.WriteHeader(http.StatusInternalServerError)
}

// IsUnavailable: БД не ответила вовремя (statement_timeout, lock_timeout,
// нет свободного соединения в пуле) или истёк дедлайн запроса.
func IsUnavailable(err error) bool {
	return errors.Is(err, models.ErrDBTimeout) ||
		errors.Is(err, context.DeadlineExceeded) ||
		status.Code(err) == codes.DeadlineExceeded
}
