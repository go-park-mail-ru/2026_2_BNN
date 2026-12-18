package postgres

import (
	"context"
	_ "embed"
	"errors"
	"time"

	"bnn/internal/models"

	"github.com/jackc/pgx/v5"
	uuid "github.com/satori/go.uuid"
)

//go:embed queries/read_share_expiry.sql
var readShareExpiryQuery string

//go:embed queries/rotate_share.sql
var rotateShareQuery string

//go:embed queries/revoke_share.sql
var revokeShareQuery string

//go:embed queries/read_shared_note.sql
var readSharedNoteQuery string

//go:embed queries/read_shared_attachment_path.sql
var readSharedAttachmentPathQuery string

func (r *Repo) ReadShareExpiry(
	ctx context.Context,
	userID, noteID uuid.UUID,
) (*time.Time, error) {
	tx, err := r.ownedNoteTx(ctx, userID, noteID)
	if err != nil {
		return nil, err
	}
	defer rollbackNoteTx(ctx, tx)

	var expires time.Time
	err = tx.QueryRow(ctx, readShareExpiryQuery, noteID).Scan(&expires)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &expires, nil
}

func (r *Repo) RotateShare(
	ctx context.Context,
	userID, noteID uuid.UUID,
	tokenHash []byte,
	ttl time.Duration,
) (time.Time, error) {
	tx, err := r.ownedNoteTx(ctx, userID, noteID)
	if err != nil {
		return time.Time{}, err
	}
	defer rollbackNoteTx(ctx, tx)

	var expires time.Time
	err = tx.QueryRow(ctx, rotateShareQuery, noteID, tokenHash, ttl).Scan(&expires)
	if err != nil {
		return time.Time{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return time.Time{}, err
	}
	return expires, nil
}

func (r *Repo) RevokeShare(ctx context.Context, userID, noteID uuid.UUID) error {
	tx, err := r.ownedNoteTx(ctx, userID, noteID)
	if err != nil {
		return err
	}
	defer rollbackNoteTx(ctx, tx)

	_, err = tx.Exec(ctx, revokeShareQuery, noteID)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repo) ReadSharedNote(ctx context.Context, tokenHash []byte) ([]byte, error) {
	var body []byte
	err := r.db.QueryRow(ctx, readSharedNoteQuery, tokenHash).Scan(&body)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrNoteNotFound
	}
	return body, err
}

func (r *Repo) ReadSharedAttachmentPath(
	ctx context.Context,
	tokenHash []byte,
	attachmentID uuid.UUID,
) (string, error) {
	var path string
	err := r.db.QueryRow(ctx, readSharedAttachmentPathQuery, tokenHash, attachmentID).Scan(&path)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", models.ErrAttachmentNotFound
	}
	return path, err
}
