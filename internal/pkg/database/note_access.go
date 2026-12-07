package database

import (
	"context"
	"errors"

	"bnn/internal/models"

	"github.com/jackc/pgx/v5"
	uuid "github.com/satori/go.uuid"
)

// LockNoteForEdit serializes document writes with permission changes on the same note.
func LockNoteForEdit(ctx context.Context, tx pgx.Tx, noteID, userID uuid.UUID) error {
	var ownerID uuid.UUID
	err := tx.QueryRow(ctx, "SELECT created_by FROM notes WHERE id = $1 FOR UPDATE", noteID).Scan(&ownerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.ErrNoteNotFound
	}
	if err != nil {
		return err
	}
	if ownerID == userID {
		return nil
	}
	var role string
	err = tx.QueryRow(ctx, "SELECT role FROM note_collaborators WHERE note_id = $1 AND user_id = $2", noteID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.ErrNoteNotFound
	}
	if err != nil {
		return err
	}
	if role != "editor" {
		return models.ErrForbidden
	}
	return nil
}
