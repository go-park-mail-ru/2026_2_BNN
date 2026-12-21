package postgres

import (
	"context"
	_ "embed"
	"errors"
	"fmt"

	"bnn/internal/models"

	"github.com/jackc/pgx/v5"
	uuid "github.com/satori/go.uuid"
)

//go:embed queries/read_shared_copy_version.sql
var readSharedCopyVersionQuery string

//go:embed queries/create_shared_note_copy.sql
var createSharedNoteCopyQuery string

//go:embed queries/insert_shared_copy_attachment.sql
var insertSharedCopyAttachmentQuery string

var ErrSharedCopyCommitUncertain = errors.New(
	"shared copy commit result is unknown",
)

type SharedNoteSnapshot struct {
	NoteID  uuid.UUID
	Version int64
	Body    []byte
}

func (r *Repo) ReadSharedNoteSnapshot(
	ctx context.Context,
	tokenHash []byte,
) (SharedNoteSnapshot, error) {
	var snapshot SharedNoteSnapshot

	err := r.db.QueryRow(
		ctx,
		readSharedNoteQuery,
		tokenHash,
	).Scan(
		&snapshot.NoteID,
		&snapshot.Version,
		&snapshot.Body,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return SharedNoteSnapshot{}, models.ErrNoteNotFound
	}
	if err != nil {
		return SharedNoteSnapshot{}, err
	}

	return snapshot, nil
}

func verifySharedCopySource(
	ctx context.Context,
	tx pgx.Tx,
	tokenHash []byte,
	source SharedNoteSnapshot,
) error {
	var version int64

	err := tx.QueryRow(
		ctx,
		readSharedCopyVersionQuery,
		source.NoteID,
		tokenHash,
	).Scan(&version)

	if errors.Is(err, pgx.ErrNoRows) {
		return models.ErrNoteNotFound
	}
	if err != nil {
		return err
	}
	if version != source.Version {
		return models.ErrNoteConflict
	}

	return nil
}

func (r *Repo) CreateSharedNoteCopy(
	ctx context.Context,
	tokenHash []byte,
	source SharedNoteSnapshot,
	note models.Note,
) error {
	if note.ID == uuid.Nil ||
		note.ID == source.NoteID ||
		note.CreatedBy == uuid.Nil ||
		note.ParentNoteID != nil {
		return models.ErrValidation
	}

	blockIDs := make([]uuid.UUID, 0, len(note.Blocks))
	seenBlocks := make(map[uuid.UUID]struct{}, len(note.Blocks))

	for _, block := range note.Blocks {
		if block.ID == uuid.Nil {
			return models.ErrValidation
		}

		if _, exists := seenBlocks[block.ID]; exists {
			return models.ErrValidation
		}

		seenBlocks[block.ID] = struct{}{}
		blockIDs = append(blockIDs, block.ID)
	}

	for _, attachment := range note.Attachments {
		if attachment.ID == uuid.Nil || attachment.Path == "" {
			return models.ErrValidation
		}

		if _, exists := seenBlocks[attachment.BlockID]; !exists {
			return models.ErrValidation
		}
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer rollbackNoteTx(ctx, tx)

	var lockedNoteID uuid.UUID

	err = tx.QueryRow(
		ctx,
		lockNoteQuery,
		source.NoteID,
	).Scan(&lockedNoteID)

	if errors.Is(err, pgx.ErrNoRows) {
		return models.ErrNoteNotFound
	}
	if err != nil {
		return err
	}

	if err := verifySharedCopySource(
		ctx,
		tx,
		tokenHash,
		source,
	); err != nil {
		return err
	}

	_, err = tx.Exec(
		ctx,
		createSharedNoteCopyQuery,
		note.ID,
		note.CreatedBy,
		note.Title,
		note.Header,
		note.CoverPreset,
		note.CoverColor,
		note.Icon,
		note.IconPreset,
		note.IconColor,
		note.IconImage,
		blockIDs,
	)
	if err != nil {
		return fmt.Errorf("create shared note copy: %w", err)
	}

	for _, block := range note.Blocks {
		_, err = tx.Exec(
			ctx,
			insertBlockQuery,
			block.ID,
			note.ID,
			block.Content,
		)
		if err != nil {
			return fmt.Errorf("insert copied block: %w", err)
		}
	}

	for _, attachment := range note.Attachments {
		_, err = tx.Exec(
			ctx,
			insertSharedCopyAttachmentQuery,
			attachment.ID,
			attachment.BlockID,
			attachment.Path,
		)
		if err != nil {
			return fmt.Errorf("insert copied attachment: %w", err)
		}
	}

	if err := verifySharedCopySource(
		ctx,
		tx,
		tokenHash,
		source,
	); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		if errors.Is(err, pgx.ErrTxCommitRollback) {
			return err
		}

		return fmt.Errorf(
			"%w: %w",
			ErrSharedCopyCommitUncertain,
			err,
		)
	}

	return nil
}
