package postgres

import (
	"context"
	"errors"
	"time"

	"bnn/internal/models"

	"github.com/jackc/pgx/v5"
	uuid "github.com/satori/go.uuid"
)

func rollbackNoteTx(ctx context.Context, tx pgx.Tx) {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	_ = tx.Rollback(cleanup)
}

func (r *Repo) ownedNoteTx(ctx context.Context, userID, noteID uuid.UUID) (pgx.Tx, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	var owner uuid.UUID
	err = tx.QueryRow(ctx, "SELECT created_by FROM notes WHERE id=$1 FOR UPDATE", noteID).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		err = models.ErrNoteNotFound
	}
	if err == nil && owner != userID {
		err = models.ErrForbidden
	}
	if err != nil {
		rollbackNoteTx(ctx, tx)
		return nil, err
	}
	return tx, nil
}

func (r *Repo) ReadInvite(ctx context.Context, userID, noteID uuid.UUID) (*models.NoteInvite, error) {
	tx, err := r.ownedNoteTx(ctx, userID, noteID)
	if err != nil {
		return nil, err
	}
	defer rollbackNoteTx(ctx, tx)
	var invite models.NoteInvite
	err = tx.QueryRow(ctx, "SELECT id,note_id,role,expires_at FROM note_invites WHERE note_id=$1 AND revoked_at IS NULL AND expires_at>clock_timestamp()", noteID).
		Scan(&invite.ID, &invite.NoteID, &invite.Role, &invite.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &invite, nil
}

func (r *Repo) RotateInvite(ctx context.Context, userID, noteID, inviteID uuid.UUID) (models.NoteInvite, error) {
	tx, err := r.ownedNoteTx(ctx, userID, noteID)
	if err != nil {
		return models.NoteInvite{}, err
	}
	defer rollbackNoteTx(ctx, tx)
	_, err = tx.Exec(ctx, "UPDATE note_invites SET revoked_at=clock_timestamp() WHERE note_id=$1 AND revoked_at IS NULL", noteID)
	if err != nil {
		return models.NoteInvite{}, err
	}
	var invite models.NoteInvite
	err = tx.QueryRow(ctx, "INSERT INTO note_invites(id,note_id,expires_at) VALUES($1,$2,clock_timestamp()+interval '168 hours') RETURNING id,note_id,role,expires_at", inviteID, noteID).
		Scan(&invite.ID, &invite.NoteID, &invite.Role, &invite.ExpiresAt)
	if err != nil {
		return models.NoteInvite{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return models.NoteInvite{}, err
	}
	return invite, nil
}

func (r *Repo) RevokeInvite(ctx context.Context, userID, noteID uuid.UUID) error {
	tx, err := r.ownedNoteTx(ctx, userID, noteID)
	if err != nil {
		return err
	}
	defer rollbackNoteTx(ctx, tx)
	_, err = tx.Exec(ctx, "UPDATE note_invites SET revoked_at=clock_timestamp() WHERE note_id=$1 AND revoked_at IS NULL", noteID)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repo) AcceptInvite(ctx context.Context, userID, inviteID uuid.UUID) (models.NoteInviteAcceptance, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return models.NoteInviteAcceptance{}, err
	}
	defer rollbackNoteTx(ctx, tx)

	var result models.NoteInviteAcceptance
	err = tx.QueryRow(ctx, "SELECT note_id FROM note_invites WHERE id=$1", inviteID).Scan(&result.NoteID)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, models.ErrNoteInviteNotFound
	}
	if err != nil {
		return result, err
	}

	var owner uuid.UUID
	err = tx.QueryRow(ctx, "SELECT created_by FROM notes WHERE id=$1 FOR UPDATE", result.NoteID).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, models.ErrNoteInviteNotFound
	}
	if err != nil {
		return result, err
	}

	var active bool
	var invitedRole string
	err = tx.QueryRow(ctx, "SELECT role,revoked_at IS NULL AND expires_at>clock_timestamp() FROM note_invites WHERE id=$1 AND note_id=$2", inviteID, result.NoteID).Scan(&invitedRole, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, models.ErrNoteInviteNotFound
	}
	if err != nil {
		return result, err
	}
	if !active {
		return result, models.ErrNoteInviteGone
	}

	result.Role = "owner"
	if owner != userID {
		err = tx.QueryRow(ctx, readCollaboratorRoleQuery, result.NoteID, userID).Scan(&result.Role)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return result, err
		}
		if errors.Is(err, pgx.ErrNoRows) {
			var denied bool
			err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM note_invite_denials WHERE invite_id=$1 AND user_id=$2)", inviteID, userID).Scan(&denied)
			if err != nil {
				return result, err
			}
			if denied {
				return result, models.ErrForbidden
			}
			_, err = tx.Exec(ctx, "INSERT INTO note_collaborators(note_id,user_id,role) VALUES($1,$2,$3) ON CONFLICT(note_id,user_id) DO NOTHING", result.NoteID, userID, invitedRole)
			if err != nil {
				return result, err
			}
			err = tx.QueryRow(ctx, readCollaboratorRoleQuery, result.NoteID, userID).Scan(&result.Role)
			if err != nil {
				return result, err
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return result, err
	}
	return result, nil
}
