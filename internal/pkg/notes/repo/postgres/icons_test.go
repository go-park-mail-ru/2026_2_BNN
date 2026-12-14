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

func TestUpdateIcon(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()

	t.Run("ok", func(t *testing.T) {
		mockDB, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mockDB.Close()

		mockDB.ExpectBegin()
		mockDB.ExpectQuery(`SELECT created_by FROM notes`).WithArgs(noteID).
			WillReturnRows(pgxmock.NewRows([]string{"created_by"}).AddRow(userID))
		mockDB.ExpectQuery(`UPDATE notes`).WithArgs(noteID, "bookmark", "#A98BF0FF", "").
			WillReturnRows(pgxmock.NewRows([]string{"icon_image"}).AddRow("/note-icons/old.webp"))
		mockDB.ExpectCommit()

		oldImage, err := postgres.NewRepo(mockDB).UpdateIcon(context.Background(), userID, noteID, "bookmark", "#A98BF0FF", "")
		require.NoError(t, err)
		assert.Equal(t, "/note-icons/old.webp", oldImage)
		assert.NoError(t, mockDB.ExpectationsWereMet())
	})

	t.Run("note not found", func(t *testing.T) {
		mockDB, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mockDB.Close()

		mockDB.ExpectBegin()
		mockDB.ExpectQuery(`SELECT created_by FROM notes`).WithArgs(noteID).WillReturnError(pgx.ErrNoRows)
		mockDB.ExpectRollback()

		_, err = postgres.NewRepo(mockDB).UpdateIcon(context.Background(), userID, noteID, "", "", "")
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
		mockDB.ExpectQuery(`UPDATE notes`).WithArgs(noteID, "", "", "").WillReturnError(errors.New("db error"))
		mockDB.ExpectRollback()

		_, err = postgres.NewRepo(mockDB).UpdateIcon(context.Background(), userID, noteID, "", "", "")
		assert.Error(t, err)
		assert.NoError(t, mockDB.ExpectationsWereMet())
	})
}
