package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"bnn/internal/pkg/notes/repo/postgres"

	"github.com/pashagolub/pgxmock/v3"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAddFavorite(t *testing.T) {
	mockDB, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockDB.Close()

	repo := postgres.NewRepo(mockDB)
	userID := uuid.NewV4()
	noteID := uuid.NewV4()

	t.Run("ok", func(t *testing.T) {
		mockDB.ExpectExec(`INSERT INTO favorite`).
			WithArgs(userID, noteID).
			WillReturnResult(pgxmock.NewResult("INSERT", 1))

		err := repo.AddFavorite(context.Background(), userID, noteID)
		require.NoError(t, err)
		assert.NoError(t, mockDB.ExpectationsWereMet())
	})

	t.Run("db error", func(t *testing.T) {
		mockDB.ExpectExec(`INSERT INTO favorite`).
			WithArgs(userID, noteID).
			WillReturnError(errors.New("db error"))

		err := repo.AddFavorite(context.Background(), userID, noteID)
		assert.Error(t, err)
		assert.NoError(t, mockDB.ExpectationsWereMet())
	})
}

func TestRemoveFavorite(t *testing.T) {
	mockDB, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockDB.Close()

	repo := postgres.NewRepo(mockDB)
	userID := uuid.NewV4()
	noteID := uuid.NewV4()

	t.Run("ok", func(t *testing.T) {
		mockDB.ExpectExec(`DELETE FROM favorite`).
			WithArgs(userID, noteID).
			WillReturnResult(pgxmock.NewResult("DELETE", 1))

		err := repo.RemoveFavorite(context.Background(), userID, noteID)
		require.NoError(t, err)
		assert.NoError(t, mockDB.ExpectationsWereMet())
	})

	t.Run("db error", func(t *testing.T) {
		mockDB.ExpectExec(`DELETE FROM favorite`).
			WithArgs(userID, noteID).
			WillReturnError(errors.New("db error"))

		err := repo.RemoveFavorite(context.Background(), userID, noteID)
		assert.Error(t, err)
		assert.NoError(t, mockDB.ExpectationsWereMet())
	})
}

func TestReadFavorites(t *testing.T) {
	mockDB, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockDB.Close()

	repo := postgres.NewRepo(mockDB)
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	now := time.Now().UTC()
	columns := []string{"id", "parent_note_id", "created_by", "title", "header", "cover_preset", "cover_color", "icon", "icon_preset", "icon_color", "icon_image", "created_at", "updated_at"}

	t.Run("ok", func(t *testing.T) {
		var noParent *uuid.UUID
		rows := pgxmock.NewRows(columns).
			AddRow(noteID, noParent, userID, "Заметка", "", "lagoon", "#73B0FFFF", "📌", "", "", "/note-icons/a.webp", now, now)
		mockDB.ExpectQuery(`FROM favorite`).WithArgs(userID).WillReturnRows(rows)

		list, err := repo.ReadFavorites(context.Background(), userID)
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Equal(t, noteID, list[0].ID)
		assert.Equal(t, "Заметка", list[0].Title)
		assert.Equal(t, "📌", list[0].Icon)
		assert.Equal(t, "/note-icons/a.webp", list[0].IconImage)
		assert.NoError(t, mockDB.ExpectationsWereMet())
	})

	t.Run("empty", func(t *testing.T) {
		mockDB.ExpectQuery(`FROM favorite`).WithArgs(userID).WillReturnRows(pgxmock.NewRows(columns))

		list, err := repo.ReadFavorites(context.Background(), userID)
		require.NoError(t, err)
		assert.Empty(t, list)
		assert.NoError(t, mockDB.ExpectationsWereMet())
	})

	t.Run("query error", func(t *testing.T) {
		mockDB.ExpectQuery(`FROM favorite`).WithArgs(userID).WillReturnError(errors.New("db error"))

		_, err := repo.ReadFavorites(context.Background(), userID)
		assert.Error(t, err)
		assert.NoError(t, mockDB.ExpectationsWereMet())
	})
}
