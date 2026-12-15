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
	"github.com/jackc/pgx/v5/pgconn"
	uuid "github.com/satori/go.uuid"
)

//go:embed queries/create_attachment.sql
var createAttachmentQuery string

//go:embed queries/read_attachment.sql
var readAttachmentQuery string

//go:embed queries/delete_attachment.sql
var deleteAttachmentQuery string

//go:embed queries/read_block_note_id.sql
var readBlockNoteIDQuery string

type Repo struct {
	db          database.DB
	mergeWindow time.Duration
}

func NewRepo(db database.DB) *Repo {
	return &Repo{db: db, mergeWindow: database.DefaultMergeWindow}
}

func (r *Repo) WithMergeWindow(window time.Duration) *Repo {
	r.mergeWindow = window
	return r
}

func (r *Repo) CreateAttachment(ctx context.Context, attachment models.Attachment, userID uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	noteID, err := NewRepo(tx).ReadBlockNoteID(ctx, attachment.BlockID)
	if err != nil {
		return err
	}
	if err := database.LockNoteForEdit(ctx, tx, noteID, userID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, createAttachmentQuery, attachment.ID, attachment.BlockID, attachment.Path)
	if err != nil {
		var databaseError *pgconn.PgError
		if errors.As(err, &databaseError) && databaseError.Code == "23503" {
			return models.ErrBlockNotFound
		}
		return fmt.Errorf("create attachment: %w", err)
	}
	if err := database.RecordNoteEdit(ctx, tx, noteID, userID, r.mergeWindow); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *Repo) ReadAttachment(ctx context.Context, id uuid.UUID) (models.Attachment, error) {
	var attachment models.Attachment

	err := r.db.QueryRow(ctx, readAttachmentQuery, id).Scan(
		&attachment.ID,
		&attachment.BlockID,
		&attachment.Path,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Attachment{}, models.ErrAttachmentNotFound
	}
	if err != nil {
		return models.Attachment{}, fmt.Errorf("read attachment: %w", err)
	}

	return attachment, nil
}

func (r *Repo) DeleteAttachment(ctx context.Context, id uuid.UUID, userID uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	reader := NewRepo(tx)
	attachment, err := reader.ReadAttachment(ctx, id)
	if err != nil {
		return err
	}
	noteID, err := reader.ReadBlockNoteID(ctx, attachment.BlockID)
	if err != nil {
		return err
	}
	if err := database.LockNoteForEdit(ctx, tx, noteID, userID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, deleteAttachmentQuery, id)
	if err != nil {
		return fmt.Errorf("delete attachment: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return models.ErrAttachmentNotFound
	}
	if err := database.RecordNoteEdit(ctx, tx, noteID, userID, r.mergeWindow); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *Repo) ReadBlockNoteID(ctx context.Context, blockID uuid.UUID) (uuid.UUID, error) {
	var noteID uuid.UUID

	err := r.db.QueryRow(ctx, readBlockNoteIDQuery, blockID).Scan(&noteID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, models.ErrBlockNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("read block note id: %w", err)
	}

	return noteID, nil
}
