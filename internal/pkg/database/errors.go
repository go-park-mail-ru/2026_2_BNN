package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// Коды ошибок PostgreSQL: statement_timeout и lock_timeout.
const (
	codeQueryCanceled    = "57014"
	codeLockNotAvailable = "55P03"
)

// IsTimeout: запрос прерван statement_timeout или lock_timeout,
// либо истёк дедлайн запроса, например в ожидании соединения из пула.
func IsTimeout(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == codeQueryCanceled || pgErr.Code == codeLockNotAvailable
	}

	return errors.Is(err, context.DeadlineExceeded)
}
