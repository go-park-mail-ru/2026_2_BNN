package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/repo/postgres"

	"github.com/pashagolub/pgxmock/v3"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateNote(t *testing.T) {
	for _, tc := range []struct {
		name      string
		failBlock bool
	}{
		{name: "commits note and blocks"},
		{name: "rolls back after a block insert fails", failBlock: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := pgxmock.NewPool()
			require.NoError(t, err)
			defer db.Close()

			now := time.Now().UTC()
			note := models.Note{
				ID:        uuid.NewV4(),
				CreatedBy: uuid.NewV4(),
				Title:     "Imported note",
				CreatedAt: now,
				UpdatedAt: now,
			}
			blocks := []models.Block{
				{ID: uuid.NewV4(), Content: []byte(`{"type":"text","text":"A"}`), CreatedAt: now, UpdatedAt: now},
				{ID: uuid.NewV4(), Content: []byte(`{"type":"text","text":"B"}`), CreatedAt: now, UpdatedAt: now},
			}

			var nilParent *uuid.UUID
			db.ExpectBegin()
			db.ExpectExec(`INSERT INTO notes`).
				WithArgs(note.ID, nilParent, note.CreatedBy, note.Title, "", "",
					[]uuid.UUID{blocks[0].ID, blocks[1].ID}, now, now).
				WillReturnResult(pgxmock.NewResult("INSERT", 1))
			db.ExpectQuery(`INSERT INTO blocks`).
				WithArgs(blocks[0].ID, note.ID, blocks[0].Content, now, now).
				WillReturnRows(pgxmock.NewRows([]string{"version"}).AddRow(int64(11)))

			insertSecond := db.ExpectQuery(`INSERT INTO blocks`).
				WithArgs(blocks[1].ID, note.ID, blocks[1].Content, now, now)
			insertErr := errors.New("block insert failed")
			if tc.failBlock {
				insertSecond.WillReturnError(insertErr)
				db.ExpectRollback()
			} else {
				insertSecond.WillReturnRows(pgxmock.NewRows([]string{"version"}).AddRow(int64(12)))
				db.ExpectCommit()
			}

			err = postgres.NewRepo(db).CreateNote(context.Background(), note, blocks)
			if tc.failBlock {
				require.ErrorIs(t, err, insertErr)
				assert.Zero(t, blocks[0].Version)
				assert.Zero(t, blocks[1].Version)
			} else {
				require.NoError(t, err)
				assert.Equal(t, int64(11), blocks[0].Version)
				assert.Equal(t, int64(12), blocks[1].Version)
			}
			require.NoError(t, db.ExpectationsWereMet())
		})
	}
}
