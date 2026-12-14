package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"bnn/internal/models"

	"github.com/pashagolub/pgxmock/v4"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	errDB             = errors.New("db is down")
	connectionColumns = []string{"user_id", "provider", "model", "key_hint", "created_at", "updated_at"}
)

func newMock(t *testing.T) (pgxmock.PgxPoolIface, *Repo) {
	mock, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	return mock, NewRepo(mock)
}

func newConnection() models.AIConnection {
	now := time.Now().UTC()
	return models.AIConnection{
		UserID:    uuid.NewV4(),
		Provider:  "openai",
		Model:     "gpt-6-luna",
		KeyHint:   "abcd",
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func TestReadConnections(t *testing.T) {
	conn := newConnection()

	t.Run("ok", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readConnectionsQuery).WithArgs(conn.UserID).
			WillReturnRows(pgxmock.NewRows(connectionColumns).
				AddRow(conn.UserID.String(), conn.Provider, conn.Model, conn.KeyHint, conn.CreatedAt, conn.UpdatedAt))

		got, err := repo.ReadConnections(context.Background(), conn.UserID)
		require.NoError(t, err)
		assert.Equal(t, []models.AIConnection{conn}, got)
	})

	t.Run("empty", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readConnectionsQuery).WithArgs(conn.UserID).WillReturnRows(pgxmock.NewRows(connectionColumns))

		got, err := repo.ReadConnections(context.Background(), conn.UserID)
		require.NoError(t, err)
		assert.Empty(t, got)
		assert.NotNil(t, got)
	})

	t.Run("query error", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readConnectionsQuery).WithArgs(conn.UserID).WillReturnError(errDB)

		_, err := repo.ReadConnections(context.Background(), conn.UserID)
		assert.ErrorIs(t, err, errDB)
	})

	t.Run("scan error", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readConnectionsQuery).WithArgs(conn.UserID).
			WillReturnRows(pgxmock.NewRows(connectionColumns).
				AddRow("not uuid", conn.Provider, conn.Model, conn.KeyHint, conn.CreatedAt, conn.UpdatedAt))

		_, err := repo.ReadConnections(context.Background(), conn.UserID)
		assert.Error(t, err)
	})
}

func TestSaveConnection(t *testing.T) {
	conn := newConnection()
	encrypted := []byte{1, 2, 3}

	t.Run("ok", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(saveConnectionQuery).
			WithArgs(conn.UserID, conn.Provider, encrypted, conn.KeyHint, conn.Model).
			WillReturnRows(pgxmock.NewRows([]string{"created_at", "updated_at"}).AddRow(conn.CreatedAt, conn.UpdatedAt))

		input := conn
		input.CreatedAt, input.UpdatedAt = time.Time{}, time.Time{}
		got, err := repo.SaveConnection(context.Background(), input, encrypted)
		require.NoError(t, err)
		assert.Equal(t, conn, got)
	})

	t.Run("error", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(saveConnectionQuery).
			WithArgs(conn.UserID, conn.Provider, encrypted, conn.KeyHint, conn.Model).
			WillReturnError(errDB)

		_, err := repo.SaveConnection(context.Background(), conn, encrypted)
		assert.ErrorIs(t, err, errDB)
	})
}

func TestDeleteConnection(t *testing.T) {
	userID := uuid.NewV4()

	t.Run("ok", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectExec(deleteConnectionQuery).WithArgs(userID, "openai").WillReturnResult(pgxmock.NewResult("DELETE", 1))

		assert.NoError(t, repo.DeleteConnection(context.Background(), userID, "openai"))
	})

	t.Run("not found", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectExec(deleteConnectionQuery).WithArgs(userID, "openai").WillReturnResult(pgxmock.NewResult("DELETE", 0))

		assert.ErrorIs(t, repo.DeleteConnection(context.Background(), userID, "openai"), models.ErrAIConnectionNotFound)
	})

	t.Run("error", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectExec(deleteConnectionQuery).WithArgs(userID, "openai").WillReturnError(errDB)

		assert.ErrorIs(t, repo.DeleteConnection(context.Background(), userID, "openai"), errDB)
	})
}
