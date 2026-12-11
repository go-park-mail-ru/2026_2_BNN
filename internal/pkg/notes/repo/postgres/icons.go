package postgres

import (
	"context"
	_ "embed"
	"fmt"

	"bnn/internal/pkg/database"

	uuid "github.com/satori/go.uuid"
)

//go:embed queries/update_icon.sql
var updateIconQuery string

func (r *Repo) UpdateIcon(ctx context.Context, userID, noteID uuid.UUID, preset, color, image string) (string, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin update icon: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := database.LockNoteForEdit(ctx, tx, noteID, userID); err != nil {
		return "", err
	}

	var oldImage string
	if err := tx.QueryRow(ctx, updateIconQuery, noteID, preset, color, image).Scan(&oldImage); err != nil {
		return "", fmt.Errorf("update icon: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit update icon: %w", err)
	}
	return oldImage, nil
}
