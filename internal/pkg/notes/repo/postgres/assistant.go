package postgres

import (
	"context"
	_ "embed"
	"errors"
	"fmt"

	"bnn/internal/models"
	"bnn/internal/pkg/database"

	"github.com/jackc/pgx/v5"
	uuid "github.com/satori/go.uuid"
)

// Сколько совпавших блоков показывать у каждой найденной заметки.
const searchBlocksPerNote = 3

//go:embed queries/read_notes_by_tag.sql
var readNotesByTagQuery string

//go:embed queries/read_child_notes.sql
var readChildNotesQuery string

//go:embed queries/search_notes.sql
var searchNotesQuery string

//go:embed queries/search_note_blocks.sql
var searchNoteBlocksQuery string

//go:embed queries/read_open_tasks.sql
var readOpenTasksQuery string

//go:embed queries/find_note_tag.sql
var findNoteTagQuery string

//go:embed queries/add_note_tag.sql
var addNoteTagQuery string

//go:embed queries/remove_note_tag.sql
var removeNoteTagQuery string

func (r *Repo) ReadNotesByTag(ctx context.Context, userID uuid.UUID, tag string, limit, offset int64) ([]models.Note, error) {
	rows, err := r.db.Query(ctx, readNotesByTagQuery, userID, tag, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("read notes by tag: %w", err)
	}

	return scanNotesWithRole(rows)
}

func (r *Repo) ReadChildNotes(ctx context.Context, userID, noteID uuid.UUID) ([]models.Note, error) {
	rows, err := r.db.Query(ctx, readChildNotesQuery, userID, noteID)
	if err != nil {
		return nil, fmt.Errorf("read child notes: %w", err)
	}

	return scanNotesWithRole(rows)
}

func (r *Repo) SearchNotes(ctx context.Context, userID uuid.UUID, query string, limit int64) ([]models.Note, error) {
	rows, err := r.db.Query(ctx, searchNotesQuery, userID, query, limit)
	if err != nil {
		return nil, fmt.Errorf("search notes: %w", err)
	}

	found, err := scanNotesWithRole(rows)
	if err != nil || len(found) == 0 {
		return found, err
	}

	ids := make([]uuid.UUID, len(found))
	byID := make(map[uuid.UUID]*models.Note, len(found))
	for i := range found {
		ids[i] = found[i].ID
		byID[found[i].ID] = &found[i]
	}

	rows, err = r.db.Query(ctx, searchNoteBlocksQuery, ids, query, searchBlocksPerNote)
	if err != nil {
		return nil, fmt.Errorf("search note blocks: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var noteID uuid.UUID
		var b models.Block
		if err := rows.Scan(&noteID, &b.ID, &b.Content, &b.CreatedAt, &b.UpdatedAt, &b.Version); err != nil {
			return nil, fmt.Errorf("scan found block: %w", err)
		}
		note := byID[noteID]
		note.Blocks = append(note.Blocks, b)
	}

	return found, rows.Err()
}

func (r *Repo) ReadOpenTasks(ctx context.Context, userID uuid.UUID, noteID *uuid.UUID, limit int64) ([]models.Note, error) {
	rows, err := r.db.Query(ctx, readOpenTasksQuery, userID, noteID, limit)
	if err != nil {
		return nil, fmt.Errorf("read open tasks: %w", err)
	}
	defer rows.Close()

	// Строки отсортированы по заметкам, поэтому пункты одной заметки идут подряд.
	notes := make([]models.Note, 0)
	for rows.Next() {
		var n models.Note
		var b models.Block
		err := rows.Scan(&n.ID, &n.ParentNoteID, &n.CreatedBy, &n.Title, &n.UpdatedAt, &n.Role,
			&b.ID, &b.Content, &b.CreatedAt, &b.UpdatedAt, &b.Version)
		if err != nil {
			return nil, fmt.Errorf("scan open task: %w", err)
		}

		if len(notes) == 0 || notes[len(notes)-1].ID != n.ID {
			notes = append(notes, n)
		}
		last := &notes[len(notes)-1]
		last.Blocks = append(last.Blocks, b)
	}

	return notes, rows.Err()
}

func (r *Repo) AddNoteTag(ctx context.Context, userID, noteID uuid.UUID, tag string) error {
	return r.changeNoteTag(ctx, userID, noteID, tag, addNoteTagQuery)
}

func (r *Repo) RemoveNoteTag(ctx context.Context, userID, noteID uuid.UUID, tag string) error {
	return r.changeNoteTag(ctx, userID, noteID, tag, removeNoteTagQuery)
}

func (r *Repo) changeNoteTag(ctx context.Context, userID, noteID uuid.UUID, tag, query string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Тег блокируем раньше заметки — в том же порядке, что и UpdateNote, чтобы не было взаимной блокировки.
	var tagID uuid.UUID
	err = tx.QueryRow(ctx, findNoteTagQuery, noteID, tag).Scan(&tagID)
	noTag := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !noTag {
		return fmt.Errorf("find note tag: %w", err)
	}

	// Права проверяем до ответа «тега нет», чтобы чужая заметка давала «не найдена».
	if err := database.LockNoteForEdit(ctx, tx, noteID, userID); err != nil {
		return err
	}
	if noTag {
		return models.ErrTagNotFound
	}

	result, err := tx.Exec(ctx, query, noteID, tagID)
	if err != nil {
		return fmt.Errorf("change note tag: %w", err)
	}
	if result.RowsAffected() > 0 {
		if err := database.RecordNoteEdit(ctx, tx, noteID, userID); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func scanNotesWithRole(rows pgx.Rows) ([]models.Note, error) {
	defer rows.Close()

	notes := make([]models.Note, 0)
	for rows.Next() {
		var n models.Note
		err := rows.Scan(&n.ID, &n.ParentNoteID, &n.CreatedBy, &n.Title, &n.Header, &n.CoverPreset, &n.CoverColor,
			&n.Icon, &n.IconPreset, &n.IconColor, &n.IconImage, &n.CreatedAt, &n.UpdatedAt, &n.Role)
		if err != nil {
			return nil, fmt.Errorf("scan note: %w", err)
		}
		notes = append(notes, n)
	}

	return notes, rows.Err()
}
