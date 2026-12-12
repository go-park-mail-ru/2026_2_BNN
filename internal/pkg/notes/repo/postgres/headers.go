package postgres

import (
	"context"
	_ "embed"
	"fmt"

	"bnn/internal/pkg/database"

	uuid "github.com/satori/go.uuid"
)

//go:embed queries/update_header.sql
var updateHeaderQuery string

func (r *Repo) UpdateHeader(ctx context.Context, userID, noteID uuid.UUID, header, preset, color string) (string, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin update header: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := database.LockNoteForEdit(ctx, tx, noteID, userID); err != nil {
		return "", err
	}

	var oldHeader string
	if err := tx.QueryRow(ctx, updateHeaderQuery, noteID, header, preset, color).Scan(&oldHeader); err != nil {
		return "", fmt.Errorf("update header: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit update header: %w", err)
	}
	return oldHeader, nil
}
