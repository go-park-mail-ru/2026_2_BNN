package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/repo/postgres"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v3"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var noteWithRoleColumns = []string{"id", "parent_note_id", "created_by", "title", "header", "cover_preset", "cover_color", "icon", "icon_preset", "icon_color", "icon_image", "created_at", "updated_at", "role"}

func noteWithRoleRow(rows *pgxmock.Rows, id, owner uuid.UUID, title, role string) *pgxmock.Rows {
	var noParent *uuid.UUID
	now := time.Now().UTC()
	return rows.AddRow(id, noParent, owner, title, "", "", "", "", "", "", "", now, now, role)
}

func TestReadNotesWithRole(t *testing.T) {
	mockDB, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockDB.Close()
	repo := postgres.NewRepo(mockDB)
	ctx := context.Background()
	userID, noteID := uuid.NewV4(), uuid.NewV4()

	mockDB.ExpectQuery(`AS role`).WithArgs(userID, int64(10), int64(0)).
		WillReturnRows(noteWithRoleRow(pgxmock.NewRows(noteWithRoleColumns), noteID, userID, "План", "owner"))
	list, err := repo.ReadNotes(ctx, userID, 10, 0)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "owner", list[0].Role)

	mockDB.ExpectQuery(`lower\(t.name\) = lower\(\$2\)`).WithArgs(userID, "учёба", int64(10), int64(0)).
		WillReturnRows(noteWithRoleRow(pgxmock.NewRows(noteWithRoleColumns), noteID, userID, "План", "editor"))
	list, err = repo.ReadNotesByTag(ctx, userID, "учёба", 10, 0)
	require.NoError(t, err)
	assert.Equal(t, "editor", list[0].Role)

	mockDB.ExpectQuery(`parent_note_id = \$2`).WithArgs(userID, noteID).WillReturnRows(pgxmock.NewRows(noteWithRoleColumns))
	list, err = repo.ReadChildNotes(ctx, userID, noteID)
	require.NoError(t, err)
	assert.Empty(t, list)

	mockDB.ExpectQuery(`AS role`).WithArgs(userID, int64(10), int64(0)).WillReturnError(errors.New("db down"))
	_, err = repo.ReadNotes(ctx, userID, 10, 0)
	assert.Error(t, err)

	mockDB.ExpectQuery(`lower\(t.name\)`).WithArgs(userID, "x", int64(1), int64(0)).WillReturnError(errors.New("db down"))
	_, err = repo.ReadNotesByTag(ctx, userID, "x", 1, 0)
	assert.Error(t, err)

	mockDB.ExpectQuery(`parent_note_id = \$2`).WithArgs(userID, noteID).WillReturnError(errors.New("db down"))
	_, err = repo.ReadChildNotes(ctx, userID, noteID)
	assert.Error(t, err)

	mockDB.ExpectQuery(`AS role`).WithArgs(userID, int64(10), int64(0)).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(noteID))
	_, err = repo.ReadNotes(ctx, userID, 10, 0)
	assert.Error(t, err)

	assert.NoError(t, mockDB.ExpectationsWereMet())
}

func TestSearchNotesRepo(t *testing.T) {
	mockDB, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockDB.Close()
	repo := postgres.NewRepo(mockDB)
	ctx := context.Background()
	userID, firstID, secondID, blockID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	now := time.Now().UTC()
	blockColumns := []string{"note_id", "id", "content", "created_at", "updated_at", "version"}

	notesRows := pgxmock.NewRows(noteWithRoleColumns)
	noteWithRoleRow(notesRows, firstID, userID, "Покупки", "owner")
	noteWithRoleRow(notesRows, secondID, userID, "Молоко", "owner")
	mockDB.ExpectQuery(`strpos\(lower\(n.title\)`).WithArgs(userID, "молоко", int64(10)).WillReturnRows(notesRows)
	mockDB.ExpectQuery(`row_number\(\)`).WithArgs([]uuid.UUID{firstID, secondID}, "молоко", 3).
		WillReturnRows(pgxmock.NewRows(blockColumns).AddRow(firstID, blockID, []byte(`{"text":"молоко"}`), now, now, int64(1)))
	list, err := repo.SearchNotes(ctx, userID, "молоко", 10)
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Len(t, list[0].Blocks, 1)
	assert.Equal(t, blockID, list[0].Blocks[0].ID)
	assert.Empty(t, list[1].Blocks)

	mockDB.ExpectQuery(`strpos\(lower\(n.title\)`).WithArgs(userID, "нет", int64(10)).WillReturnRows(pgxmock.NewRows(noteWithRoleColumns))
	list, err = repo.SearchNotes(ctx, userID, "нет", 10)
	require.NoError(t, err)
	assert.Empty(t, list)

	mockDB.ExpectQuery(`strpos\(lower\(n.title\)`).WithArgs(userID, "x", int64(10)).WillReturnError(errors.New("db down"))
	_, err = repo.SearchNotes(ctx, userID, "x", 10)
	assert.Error(t, err)

	mockDB.ExpectQuery(`strpos\(lower\(n.title\)`).WithArgs(userID, "x", int64(10)).
		WillReturnRows(noteWithRoleRow(pgxmock.NewRows(noteWithRoleColumns), firstID, userID, "x", "owner"))
	mockDB.ExpectQuery(`row_number\(\)`).WithArgs([]uuid.UUID{firstID}, "x", 3).WillReturnError(errors.New("db down"))
	_, err = repo.SearchNotes(ctx, userID, "x", 10)
	assert.Error(t, err)

	mockDB.ExpectQuery(`strpos\(lower\(n.title\)`).WithArgs(userID, "x", int64(10)).
		WillReturnRows(noteWithRoleRow(pgxmock.NewRows(noteWithRoleColumns), firstID, userID, "x", "owner"))
	mockDB.ExpectQuery(`row_number\(\)`).WithArgs([]uuid.UUID{firstID}, "x", 3).
		WillReturnRows(pgxmock.NewRows([]string{"note_id"}).AddRow(firstID))
	_, err = repo.SearchNotes(ctx, userID, "x", 10)
	assert.Error(t, err)

	assert.NoError(t, mockDB.ExpectationsWereMet())
}

func TestReadOpenTasksRepo(t *testing.T) {
	mockDB, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockDB.Close()
	repo := postgres.NewRepo(mockDB)
	ctx := context.Background()
	userID, firstID, secondID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	now := time.Now().UTC()
	var noParent *uuid.UUID
	columns := []string{"id", "parent_note_id", "created_by", "title", "updated_at", "role", "block_id", "content", "block_created_at", "block_updated_at", "version"}
	task := []byte(`{"type":"checklist","text":"a"}`)

	rows := pgxmock.NewRows(columns).
		AddRow(firstID, noParent, userID, "Первая", now, "owner", uuid.NewV4(), task, now, now, int64(1)).
		AddRow(firstID, noParent, userID, "Первая", now, "owner", uuid.NewV4(), task, now, now, int64(1)).
		AddRow(secondID, noParent, userID, "Вторая", now, "viewer", uuid.NewV4(), task, now, now, int64(1))
	mockDB.ExpectQuery(`IS DISTINCT FROM 'true'`).WithArgs(userID, (*uuid.UUID)(nil), int64(100)).WillReturnRows(rows)
	list, err := repo.ReadOpenTasks(ctx, userID, nil, 100)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Len(t, list[0].Blocks, 2)
	assert.Len(t, list[1].Blocks, 1)
	assert.Equal(t, "viewer", list[1].Role)

	mockDB.ExpectQuery(`IS DISTINCT FROM 'true'`).WithArgs(userID, &firstID, int64(100)).WillReturnError(errors.New("db down"))
	_, err = repo.ReadOpenTasks(ctx, userID, &firstID, 100)
	assert.Error(t, err)

	mockDB.ExpectQuery(`IS DISTINCT FROM 'true'`).WithArgs(userID, (*uuid.UUID)(nil), int64(100)).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(firstID))
	_, err = repo.ReadOpenTasks(ctx, userID, nil, 100)
	assert.Error(t, err)

	assert.NoError(t, mockDB.ExpectationsWereMet())
}

func TestChangeNoteTagRepo(t *testing.T) {
	ctx := context.Background()
	userID, noteID, tagID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	findTag := `FOR KEY SHARE OF t`
	lockNote := `SELECT created_by FROM notes WHERE id = \$1 FOR UPDATE`

	tests := []struct {
		name  string
		setup func(m pgxmock.PgxPoolIface)
		call  func(r *postgres.Repo) error
		want  error
	}{
		{
			name: "already attached",
			setup: func(m pgxmock.PgxPoolIface) {
				m.ExpectBegin()
				m.ExpectQuery(findTag).WithArgs(noteID, "учёба").WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(tagID))
				m.ExpectQuery(lockNote).WithArgs(noteID).WillReturnRows(pgxmock.NewRows([]string{"created_by"}).AddRow(userID))
				m.ExpectExec(`ON CONFLICT DO NOTHING`).WithArgs(noteID, tagID).WillReturnResult(pgxmock.NewResult("INSERT", 0))
				m.ExpectCommit()
			},
			call: func(r *postgres.Repo) error { return r.AddNoteTag(ctx, userID, noteID, "учёба") },
		},
		{
			name: "tag not found",
			setup: func(m pgxmock.PgxPoolIface) {
				m.ExpectBegin()
				m.ExpectQuery(findTag).WithArgs(noteID, "нет").WillReturnError(pgx.ErrNoRows)
				m.ExpectQuery(lockNote).WithArgs(noteID).WillReturnRows(pgxmock.NewRows([]string{"created_by"}).AddRow(userID))
				m.ExpectRollback()
			},
			call: func(r *postgres.Repo) error { return r.RemoveNoteTag(ctx, userID, noteID, "нет") },
			want: models.ErrTagNotFound,
		},
		{
			name: "note not found",
			setup: func(m pgxmock.PgxPoolIface) {
				m.ExpectBegin()
				m.ExpectQuery(findTag).WithArgs(noteID, "учёба").WillReturnError(pgx.ErrNoRows)
				m.ExpectQuery(lockNote).WithArgs(noteID).WillReturnError(pgx.ErrNoRows)
				m.ExpectRollback()
			},
			call: func(r *postgres.Repo) error { return r.AddNoteTag(ctx, userID, noteID, "учёба") },
			want: models.ErrNoteNotFound,
		},
		{
			name: "find error",
			setup: func(m pgxmock.PgxPoolIface) {
				m.ExpectBegin()
				m.ExpectQuery(findTag).WithArgs(noteID, "учёба").WillReturnError(errors.New("db down"))
				m.ExpectRollback()
			},
			call: func(r *postgres.Repo) error { return r.AddNoteTag(ctx, userID, noteID, "учёба") },
		},
		{
			name: "exec error",
			setup: func(m pgxmock.PgxPoolIface) {
				m.ExpectBegin()
				m.ExpectQuery(findTag).WithArgs(noteID, "учёба").WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(tagID))
				m.ExpectQuery(lockNote).WithArgs(noteID).WillReturnRows(pgxmock.NewRows([]string{"created_by"}).AddRow(userID))
				m.ExpectExec(`DELETE FROM note_tags`).WithArgs(noteID, tagID).WillReturnError(errors.New("db down"))
				m.ExpectRollback()
			},
			call: func(r *postgres.Repo) error { return r.RemoveNoteTag(ctx, userID, noteID, "учёба") },
		},
		{
			name: "begin error",
			setup: func(m pgxmock.PgxPoolIface) {
				m.ExpectBegin().WillReturnError(errors.New("db down"))
			},
			call: func(r *postgres.Repo) error { return r.AddNoteTag(ctx, userID, noteID, "учёба") },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockDB, err := pgxmock.NewPool()
			require.NoError(t, err)
			defer mockDB.Close()
			tt.setup(mockDB)

			err = tt.call(postgres.NewRepo(mockDB))
			switch {
			case tt.want != nil:
				assert.ErrorIs(t, err, tt.want)
			case tt.name == "already attached":
				assert.NoError(t, err)
			default:
				assert.Error(t, err)
			}
			assert.NoError(t, mockDB.ExpectationsWereMet())
		})
	}
}
