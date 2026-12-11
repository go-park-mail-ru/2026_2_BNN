package postgres_test

import (
	"context"
	"errors"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/repo/postgres"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v3"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpdateHeader(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	header := "/headers/new.png"

	t.Run("ok", func(t *testing.T) {
		mockDB, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mockDB.Close()

		mockDB.ExpectBegin()
		mockDB.ExpectQuery(`SELECT created_by FROM notes`).WithArgs(noteID).
			WillReturnRows(pgxmock.NewRows([]string{"created_by"}).AddRow(userID))
		mockDB.ExpectQuery(`UPDATE notes`).WithArgs(noteID, header, "", "").
			WillReturnRows(pgxmock.NewRows([]string{"header"}).AddRow("/headers/old.jpg"))
		mockDB.ExpectCommit()

		oldHeader, err := postgres.NewRepo(mockDB).UpdateHeader(context.Background(), userID, noteID, header, "", "")
		require.NoError(t, err)
		assert.Equal(t, "/headers/old.jpg", oldHeader)
		assert.NoError(t, mockDB.ExpectationsWereMet())
	})

	t.Run("note not found", func(t *testing.T) {
		mockDB, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mockDB.Close()

		mockDB.ExpectBegin()
		mockDB.ExpectQuery(`SELECT created_by FROM notes`).WithArgs(noteID).WillReturnError(pgx.ErrNoRows)
		mockDB.ExpectRollback()

		_, err = postgres.NewRepo(mockDB).UpdateHeader(context.Background(), userID, noteID, header, "", "")
		assert.ErrorIs(t, err, models.ErrNoteNotFound)
		assert.NoError(t, mockDB.ExpectationsWereMet())
	})

	t.Run("update error", func(t *testing.T) {
		mockDB, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mockDB.Close()

		mockDB.ExpectBegin()
		mockDB.ExpectQuery(`SELECT created_by FROM notes`).WithArgs(noteID).
			WillReturnRows(pgxmock.NewRows([]string{"created_by"}).AddRow(userID))
		mockDB.ExpectQuery(`UPDATE notes`).WithArgs(noteID, header, "", "").WillReturnError(errors.New("db error"))
		mockDB.ExpectRollback()

		_, err = postgres.NewRepo(mockDB).UpdateHeader(context.Background(), userID, noteID, header, "", "")
		assert.Error(t, err)
		assert.NoError(t, mockDB.ExpectationsWereMet())
	})
}
