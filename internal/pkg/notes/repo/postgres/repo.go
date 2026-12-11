package postgres

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/database"

	"github.com/jackc/pgx/v5"
	uuid "github.com/satori/go.uuid"
)

//go:embed queries/insert_initial_block.sql
var insertInitialBlockQuery string

//go:embed queries/read_note.sql
var readNoteQuery string

//go:embed queries/read_notes.sql
var readNotesQuery string

//go:embed queries/read_blocks.sql
var readBlocksQuery string

//go:embed queries/create_note.sql
var createNoteQuery string

//go:embed queries/update_note.sql
var updateNoteQuery string

//go:embed queries/delete_note.sql
var deleteNoteQuery string

//go:embed queries/delete_blocks.sql
var deleteBlocksQuery string

//go:embed queries/upsert_block.sql
var upsertBlockQuery string

//go:embed queries/read_note_tags.sql
var readNoteTagsQuery string

//go:embed queries/read_user_tags.sql
var readUserTagsQuery string

//go:embed queries/delete_note_tags.sql
var deleteNoteTagsQuery string

//go:embed queries/create_note_tags.sql
var createNoteTagsQuery string

//go:embed queries/add_favorite.sql
var addFavoriteQuery string

//go:embed queries/remove_favorite.sql
var removeFavoriteQuery string

//go:embed queries/read_favorites.sql
var readFavoritesQuery string

//go:embed queries/get_note_updated_at.sql
var getNoteUpdatedAtQuery string

//go:embed queries/add_collaborator.sql
var addCollaboratorQuery string

//go:embed queries/remove_collaborator.sql
var removeCollaboratorQuery string

//go:embed queries/read_collaborator_role.sql
var readCollaboratorRoleQuery string

//go:embed queries/update_block.sql
var updateBlockQuery string

//go:embed queries/read_collaborators.sql
var readCollaboratorsQuery string

//go:embed queries/deny_current_invite.sql
var denyCurrentInviteQuery string

type Repo struct {
	db database.DB
}

func NewRepo(db database.DB) *Repo {
	return &Repo{db: db}
}

func (r *Repo) ReadNote(ctx context.Context, id uuid.UUID) (models.Note, error) {
	var note models.Note
	err := r.db.QueryRow(ctx, readNoteQuery, id).Scan(
		&note.ID, &note.ParentNoteID, &note.CreatedBy, &note.Title,
		&note.Header, &note.CoverPreset, &note.CoverColor, &note.Icon,
		&note.IconPreset, &note.IconColor, &note.IconImage, &note.CreatedAt, &note.UpdatedAt, &note.Version,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Note{}, models.ErrNoteNotFound
	}
	return note, err
}

func (r *Repo) ReadNotes(ctx context.Context, userID uuid.UUID, limit, offset int64) ([]models.Note, error) {
	rows, err := r.db.Query(ctx, readNotesQuery, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("read notes: %w", err)
	}
	defer rows.Close()

	notes := make([]models.Note, 0)
	for rows.Next() {
		var n models.Note
		err := rows.Scan(
			&n.ID,
			&n.ParentNoteID,
			&n.CreatedBy,
			&n.Title,
			&n.Header,
			&n.CoverPreset,
			&n.CoverColor,
			&n.Icon,
			&n.IconPreset,
			&n.IconColor,
			&n.IconImage,
			&n.CreatedAt,
			&n.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan note: %w", err)
		}
		notes = append(notes, n)
	}

	return notes, rows.Err()
}

func (r *Repo) ReadBlocks(ctx context.Context, noteID uuid.UUID) ([]models.Block, error) {
	rows, err := r.db.Query(ctx, readBlocksQuery, noteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	blocks := make([]models.Block, 0)
	for rows.Next() {
		var block models.Block
		err := rows.Scan(&block.ID, &block.Content, &block.CreatedAt, &block.UpdatedAt, &block.Version)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, block)
	}
	return blocks, rows.Err()
}

func (r *Repo) CreateNote(ctx context.Context, note models.Note, blocks []models.Block) error {
	if note.ParentNoteID == nil && len(blocks) == 0 {
		return r.insertNote(ctx, note, nil)
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if note.ParentNoteID != nil {
		if err := database.LockNoteForEdit(ctx, tx, *note.ParentNoteID, note.CreatedBy); err != nil {
			return err
		}
	}

	if err := NewRepo(tx).insertNote(ctx, note, blocks); err != nil {
		return err
	}

	versions := make([]int64, len(blocks))
	for i, block := range blocks {
		err := tx.QueryRow(ctx, insertInitialBlockQuery,
			block.ID, note.ID, block.Content, block.CreatedAt, block.UpdatedAt,
		).Scan(&versions[i])
		if err != nil {
			return fmt.Errorf("insert initial block %s: %w", block.ID, err)
		}
	}

	if note.ParentNoteID != nil {
		if err := database.RecordNoteEdit(ctx, tx, *note.ParentNoteID, note.CreatedBy); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	for i, version := range versions {
		blocks[i].Version = version
	}
	return nil
}

func (r *Repo) insertNote(ctx context.Context, note models.Note, blocks []models.Block) error {
	blockIDs := make([]uuid.UUID, len(blocks))
	for i, b := range blocks {
		blockIDs[i] = b.ID
	}

	_, err := r.db.Exec(ctx, createNoteQuery, note.ID, note.ParentNoteID, note.CreatedBy, note.Title, note.Header, note.Icon, blockIDs, note.CreatedAt, note.UpdatedAt)
	return err
}

func (r *Repo) ReadNoteTags(ctx context.Context, noteID uuid.UUID) ([]models.Tag, error) {
	return r.readTags(ctx, readNoteTagsQuery, noteID)
}

func (r *Repo) ReadUserTags(ctx context.Context, userID uuid.UUID, tagIDs []uuid.UUID) ([]models.Tag, error) {
	return r.readTags(ctx, readUserTagsQuery, userID, tagIDs)
}

func (r *Repo) readTags(ctx context.Context, query string, args ...any) ([]models.Tag, error) {
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read tags: %w", err)
	}
	defer rows.Close()

	tags := make([]models.Tag, 0)
	for rows.Next() {
		var tag models.Tag
		err := rows.Scan(&tag.ID, &tag.CreatedBy, &tag.Name, &tag.Color, &tag.CreatedAt, &tag.UpdatedAt)
		if err != nil {
			return nil, fmt.Errorf("scan tag: %w", err)
		}
		tags = append(tags, tag)
	}

	return tags, rows.Err()
}

func (r *Repo) UpdateNote(ctx context.Context, note models.Note, blocks []models.Block, deletedBlockIDs []uuid.UUID, expectedUpdatedAt *time.Time, expectedVersion int64, userID uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tagIDsToLock := make([]uuid.UUID, 0, len(note.Tags))
	for _, tag := range note.Tags {
		tagIDsToLock = append(tagIDsToLock, tag.ID)
	}
	rows, err := tx.Query(ctx, "SELECT id FROM tags WHERE id IN (SELECT tag_id FROM note_tags WHERE note_id=$1) OR id=ANY($2::uuid[]) ORDER BY id FOR KEY SHARE", note.ID, tagIDsToLock)
	if err != nil {
		return err
	}
	for rows.Next() {
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if err := database.LockNoteForEdit(ctx, tx, note.ID, userID); err != nil {
		return err
	}

	blockIDs := make([]uuid.UUID, len(blocks))
	for i, b := range blocks {
		blockIDs[i] = b.ID
	}

	tag, err := tx.Exec(ctx, updateNoteQuery, note.Title, note.Header, note.Icon, blockIDs, note.UpdatedAt, note.ID, expectedUpdatedAt, expectedVersion)
	if err != nil {
		return fmt.Errorf("update note: %w", err)
	}
	// Version comparison precedes all block and tag writes.
	if tag.RowsAffected() == 0 {
		return models.ErrNoteConflict
	}
	for _, b := range blocks {
		if _, err := tx.Exec(ctx, upsertBlockQuery, b.ID, note.ID, b.Content, b.CreatedAt, b.UpdatedAt); err != nil {
			return fmt.Errorf("upsert block: %w", err)
		}
	}

	if len(deletedBlockIDs) > 0 {
		_, err = tx.Exec(ctx, deleteBlocksQuery, deletedBlockIDs)
		if err != nil {
			return fmt.Errorf("delete removed blocks: %w", err)
		}
	}

	tagIDs := make([]uuid.UUID, len(note.Tags))
	for i, t := range note.Tags {
		tagIDs[i] = t.ID
	}

	_, err = tx.Exec(ctx, deleteNoteTagsQuery, note.ID)
	if err != nil {
		return fmt.Errorf("delete note tags: %w", err)
	}

	_, err = tx.Exec(ctx, createNoteTagsQuery, note.ID, tagIDs)
	if err != nil {
		return fmt.Errorf("create note tags: %w", err)
	}
	if err := database.RecordNoteEdit(ctx, tx, note.ID, userID); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *Repo) DeleteNote(ctx context.Context, noteID, userID uuid.UUID) error {
	tx, err := r.ownedNoteTx(ctx, userID, noteID)
	if err != nil {
		return err
	}
	defer rollbackNoteTx(ctx, tx)
	var ids []uuid.UUID
	previousCount := -1
	for previousCount != len(ids) {
		previousCount = len(ids)
		rows, err := tx.Query(ctx, "WITH RECURSIVE subtree AS (SELECT id FROM notes WHERE id=$1 UNION ALL SELECT n.id FROM notes n JOIN subtree s ON n.parent_note_id=s.id) SELECT n.id FROM notes n JOIN subtree s ON s.id=n.id ORDER BY n.id FOR UPDATE OF n", noteID)
		if err != nil {
			return err
		}
		ids = nil
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	events, err := database.CaptureNoteEvents(ctx, tx, ids, userID, "note_deleted")
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, deleteNoteQuery, noteID); err != nil {
		return err
	}
	if err := database.RecordNoteEvents(ctx, tx, userID, events); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repo) AddFavorite(ctx context.Context, userID, noteID uuid.UUID) error {
	_, err := r.db.Exec(ctx, addFavoriteQuery, userID, noteID)
	if err != nil {
		return fmt.Errorf("add favorite: %w", err)
	}
	return nil
}

func (r *Repo) RemoveFavorite(ctx context.Context, userID, noteID uuid.UUID) error {
	_, err := r.db.Exec(ctx, removeFavoriteQuery, userID, noteID)
	if err != nil {
		return fmt.Errorf("remove favorite: %w", err)
	}
	return nil
}

func (r *Repo) ReadFavorites(ctx context.Context, userID uuid.UUID) ([]models.Note, error) {
	rows, err := r.db.Query(ctx, readFavoritesQuery, userID)
	if err != nil {
		return nil, fmt.Errorf("read favorites: %w", err)
	}
	defer rows.Close()

	notes := make([]models.Note, 0)
	for rows.Next() {
		var note models.Note
		err := rows.Scan(
			&note.ID, &note.ParentNoteID, &note.CreatedBy, &note.Title,
			&note.Header, &note.CoverPreset, &note.CoverColor, &note.Icon,
			&note.IconPreset, &note.IconColor, &note.IconImage, &note.CreatedAt, &note.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan favorite note: %w", err)
		}
		notes = append(notes, note)
	}
	return notes, rows.Err()
}

func (r *Repo) GetNoteUpdatedAt(ctx context.Context, noteID uuid.UUID) (time.Time, error) {
	var updatedAt time.Time
	err := r.db.QueryRow(ctx, getNoteUpdatedAtQuery, noteID).Scan(&updatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return time.Time{}, models.ErrNoteNotFound
		}
		return time.Time{}, fmt.Errorf("get note updated_at: %w", err)
	}
	return updatedAt, nil
}

func (r *Repo) AddCollaborator(ctx context.Context, noteID, userID uuid.UUID, role string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var existing uuid.UUID
	if err := tx.QueryRow(ctx, "SELECT id FROM notes WHERE id=$1 FOR UPDATE", noteID).Scan(&existing); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.ErrNoteNotFound
		}
		return err
	}
	if _, err := tx.Exec(ctx, addCollaboratorQuery, noteID, userID, role); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repo) RemoveCollaborator(
	ctx context.Context,
	noteID, userID uuid.UUID,
) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var existing uuid.UUID
	err = tx.QueryRow(
		ctx,
		"SELECT id FROM notes WHERE id=$1 FOR UPDATE",
		noteID,
	).Scan(&existing)

	if errors.Is(err, pgx.ErrNoRows) {
		return models.ErrNoteNotFound
	}
	if err != nil {
		return err
	}

	tag, err := tx.Exec(
		ctx,
		removeCollaboratorQuery,
		noteID,
		userID,
	)
	if err != nil {
		return fmt.Errorf("remove collaborator: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return models.ErrNoteNotFound
	}

	_, err = tx.Exec(
		ctx,
		denyCurrentInviteQuery,
		noteID,
		userID,
	)
	if err != nil {
		return fmt.Errorf("deny current note invite: %w", err)
	}

	return tx.Commit(ctx)
}

func (r *Repo) ReadCollaboratorRole(ctx context.Context, noteID, userID uuid.UUID) (string, error) {
	var role string
	err := r.db.QueryRow(ctx, readCollaboratorRoleQuery, noteID, userID).Scan(&role)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", models.ErrNoteNotFound
		}
		return "", err
	}
	return role, nil
}

func (r *Repo) ReadCollaborators(ctx context.Context, noteID uuid.UUID) ([]models.Collaborator, error) {
	rows, err := r.db.Query(ctx, readCollaboratorsQuery, noteID)
	if err != nil {
		return nil, fmt.Errorf("read collaborators: %w", err)
	}
	defer rows.Close()

	collaborators := make([]models.Collaborator, 0)
	for rows.Next() {
		var c models.Collaborator
		if err := rows.Scan(&c.UserID, &c.Role); err != nil {
			return nil, fmt.Errorf("scan collaborator: %w", err)
		}
		collaborators = append(collaborators, c)
	}
	return collaborators, rows.Err()
}

func (r *Repo) UpdateBlock(ctx context.Context, noteID uuid.UUID, block models.Block, userID uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := database.LockNoteForEdit(ctx, tx, noteID, userID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, updateBlockQuery, block.ID, noteID, block.Content, block.UpdatedAt)
	if err != nil {
		return fmt.Errorf("update block: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return models.ErrBlockNotFound
	}
	if err := database.RecordNoteEdit(ctx, tx, noteID, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repo) ReadSnapshot(
	ctx context.Context,
	noteID uuid.UUID,
) (models.Note, error) {
	return r.readSnapshot(ctx, noteID, nil)
}

func (r *Repo) ReadAccessibleSnapshot(ctx context.Context, userID, noteID uuid.UUID) (models.Note, error) {
	return r.readSnapshot(ctx, noteID, &userID)
}

func (r *Repo) readSnapshot(ctx context.Context, noteID uuid.UUID, userID *uuid.UUID) (models.Note, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return models.Note{}, fmt.Errorf("begin note snapshot: %w", err)
	}

	defer func() {
		rollbackCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			3*time.Second,
		)
		defer cancel()

		_ = tx.Rollback(rollbackCtx)
	}()

	_, err = tx.Exec(
		ctx,
		"SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY",
	)
	if err != nil {
		return models.Note{}, fmt.Errorf("configure note snapshot: %w", err)
	}

	note, err := NewRepo(tx).readSnapshotData(ctx, noteID, userID)
	if err != nil {
		return models.Note{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return models.Note{}, fmt.Errorf("commit note snapshot: %w", err)
	}
	return note, nil
}

func (r *Repo) readSnapshotData(ctx context.Context, noteID uuid.UUID, userID *uuid.UUID) (models.Note, error) {
	reader := r

	note, err := reader.ReadNote(ctx, noteID)
	if err != nil {
		return models.Note{}, fmt.Errorf("read snapshot note: %w", err)
	}
	if err := r.db.QueryRow(ctx, "SELECT order_version FROM notes WHERE id = $1", noteID).Scan(&note.OrderVersion); err != nil {
		return models.Note{}, fmt.Errorf("read snapshot version: %w", err)
	}
	if userID != nil {
		if note.CreatedBy == *userID {
			note.Role = "owner"
		} else {
			note.Role, err = reader.ReadCollaboratorRole(ctx, noteID, *userID)
			if err != nil {
				return models.Note{}, err
			}
		}
	}

	note.Blocks, err = reader.ReadBlocks(ctx, noteID)
	if err != nil {
		return models.Note{}, fmt.Errorf("read snapshot blocks: %w", err)
	}

	note.Tags, err = reader.ReadNoteTags(ctx, noteID)
	if err != nil {
		return models.Note{}, fmt.Errorf("read snapshot tags: %w", err)
	}
	rows, err := r.db.Query(ctx, "SELECT a.id, a.block_id, a.path FROM attachments a JOIN blocks b ON b.id = a.block_id WHERE b.note_id = $1 ORDER BY a.id", noteID)
	if err != nil {
		return models.Note{}, err
	}
	note.Attachments = make([]models.Attachment, 0)
	for rows.Next() {
		var attachment models.Attachment
		if err := rows.Scan(&attachment.ID, &attachment.BlockID, &attachment.Path); err != nil {
			rows.Close()
			return models.Note{}, err
		}
		note.Attachments = append(note.Attachments, attachment)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return models.Note{}, err
	}

	return note, nil
}
