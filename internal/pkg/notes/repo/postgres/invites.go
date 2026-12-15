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

//go:embed queries/lock_note_owner.sql
var lockNoteOwnerQuery string

//go:embed queries/read_active_invite.sql
var readActiveInviteQuery string

//go:embed queries/revoke_invites.sql
var revokeInvitesQuery string

//go:embed queries/create_invite.sql
var createInviteQuery string

//go:embed queries/read_invite_note.sql
var readInviteNoteQuery string

//go:embed queries/read_invite_state.sql
var readInviteStateQuery string

//go:embed queries/is_invite_denied.sql
var isInviteDeniedQuery string

//go:embed queries/add_invited_collaborator.sql
var addInvitedCollaboratorQuery string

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
	err = tx.QueryRow(ctx, lockNoteOwnerQuery, noteID).Scan(&owner)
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
	err = tx.QueryRow(ctx, readActiveInviteQuery, noteID).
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

func (r *Repo) RotateInvite(ctx context.Context, userID, noteID, inviteID uuid.UUID, ttl time.Duration) (models.NoteInvite, error) {
	tx, err := r.ownedNoteTx(ctx, userID, noteID)
	if err != nil {
		return models.NoteInvite{}, err
	}
	defer rollbackNoteTx(ctx, tx)
	_, err = tx.Exec(ctx, revokeInvitesQuery, noteID)
	if err != nil {
		return models.NoteInvite{}, err
	}
	var invite models.NoteInvite
	err = tx.QueryRow(ctx, createInviteQuery, inviteID, noteID, ttl).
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
	_, err = tx.Exec(ctx, revokeInvitesQuery, noteID)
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
	err = tx.QueryRow(ctx, readInviteNoteQuery, inviteID).Scan(&result.NoteID)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, models.ErrNoteInviteNotFound
	}
	if err != nil {
		return result, err
	}

	var owner uuid.UUID
	err = tx.QueryRow(ctx, lockNoteOwnerQuery, result.NoteID).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, models.ErrNoteInviteNotFound
	}
	if err != nil {
		return result, err
	}

	var active bool
	var invitedRole string
	err = tx.QueryRow(ctx, readInviteStateQuery, inviteID, result.NoteID).Scan(&invitedRole, &active)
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
			err = tx.QueryRow(ctx, isInviteDeniedQuery, inviteID, userID).Scan(&denied)
			if err != nil {
				return result, err
			}
			if denied {
				return result, models.ErrForbidden
			}
			_, err = tx.Exec(ctx, addInvitedCollaboratorQuery, result.NoteID, userID, invitedRole)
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
