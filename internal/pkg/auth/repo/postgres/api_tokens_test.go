package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/auth/repo/postgres"

	"github.com/pashagolub/pgxmock/v3"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadAPIToken(t *testing.T) {
	mockDB, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockDB.Close()

	repo := postgres.NewRepo(mockDB)
	hash := []byte("hash")
	now := time.Now().UTC()
	want := models.APIToken{ID: uuid.NewV4(), UserID: uuid.NewV4(), Name: "Claude", CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	columns := []string{"id", "user_id", "name", "created_at", "expires_at", "last_used_at"}

	t.Run("found", func(t *testing.T) {
		mockDB.ExpectQuery(`FROM api_tokens`).WithArgs(hash).
			WillReturnRows(pgxmock.NewRows(columns).AddRow(want.ID, want.UserID, want.Name, want.CreatedAt, want.ExpiresAt, nil))

		got, err := repo.ReadAPIToken(context.Background(), hash)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("not found", func(t *testing.T) {
		mockDB.ExpectQuery(`FROM api_tokens`).WithArgs(hash).WillReturnRows(pgxmock.NewRows(columns))

		_, err := repo.ReadAPIToken(context.Background(), hash)
		assert.ErrorIs(t, err, models.ErrAPITokenNotFound)
	})

	t.Run("db error", func(t *testing.T) {
		errDB := errors.New("db is down")
		mockDB.ExpectQuery(`FROM api_tokens`).WithArgs(hash).WillReturnError(errDB)

		_, err := repo.ReadAPIToken(context.Background(), hash)
		assert.ErrorIs(t, err, errDB)
	})

	assert.NoError(t, mockDB.ExpectationsWereMet())
}

func TestTouchAPIToken(t *testing.T) {
	mockDB, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockDB.Close()

	repo := postgres.NewRepo(mockDB)
	tokenID := uuid.NewV4()

	mockDB.ExpectExec(`UPDATE api_tokens`).WithArgs(tokenID).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	assert.NoError(t, repo.TouchAPIToken(context.Background(), tokenID))

	errDB := errors.New("db is down")
	mockDB.ExpectExec(`UPDATE api_tokens`).WithArgs(tokenID).WillReturnError(errDB)
	assert.ErrorIs(t, repo.TouchAPIToken(context.Background(), tokenID), errDB)

	assert.NoError(t, mockDB.ExpectationsWereMet())
}
