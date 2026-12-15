package database

import (
	"context"
	_ "embed"
	"errors"

	"bnn/internal/models"

	"github.com/jackc/pgx/v5"
	uuid "github.com/satori/go.uuid"
)

//go:embed queries/lock_note_owner.sql
var lockNoteOwnerQuery string

//go:embed queries/read_collaborator_role.sql
var readCollaboratorRoleQuery string

// LockNoteForEdit serializes document writes with permission changes on the same note.
func LockNoteForEdit(ctx context.Context, tx pgx.Tx, noteID, userID uuid.UUID) error {
	var ownerID uuid.UUID
	err := tx.QueryRow(ctx, lockNoteOwnerQuery, noteID).Scan(&ownerID)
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
	err = tx.QueryRow(ctx, readCollaboratorRoleQuery, noteID, userID).Scan(&role)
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
