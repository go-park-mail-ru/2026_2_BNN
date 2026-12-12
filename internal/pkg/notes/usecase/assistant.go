package usecase

import (
	"context"
	"strings"
	"unicode/utf8"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
)

const (
	maxListLimit      = 100
	maxOpenTasksLimit = 200
	maxQueryLength    = 100
)

func (u *Usecase) GetNotesByTag(ctx context.Context, userID uuid.UUID, tag string, limit, offset int64) ([]models.Note, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" || limit < 1 || limit > maxListLimit || offset < 0 {
		return nil, models.ErrValidation
	}

	return u.repo.ReadNotesByTag(ctx, userID, tag, limit, offset)
}

func (u *Usecase) GetChildNotes(ctx context.Context, userID, noteID uuid.UUID) ([]models.Note, error) {
	// Сначала проверяем доступ к родителю, чтобы чужая заметка давала «не найдена».
	if _, err := u.CheckAccess(ctx, userID, noteID); err != nil {
		return nil, err
	}

	return u.repo.ReadChildNotes(ctx, userID, noteID)
}

func (u *Usecase) SearchNotes(ctx context.Context, userID uuid.UUID, query string, limit int64) ([]models.Note, error) {
	query = strings.TrimSpace(query)
	if query == "" || utf8.RuneCountInString(query) > maxQueryLength || limit < 1 || limit > maxListLimit {
		return nil, models.ErrValidation
	}

	return u.repo.SearchNotes(ctx, userID, query, limit)
}

func (u *Usecase) GetOpenTasks(ctx context.Context, userID uuid.UUID, noteID *uuid.UUID, limit int64) ([]models.Note, error) {
	if limit < 1 || limit > maxOpenTasksLimit {
		return nil, models.ErrValidation
	}
	if noteID != nil {
		if _, err := u.CheckAccess(ctx, userID, *noteID); err != nil {
			return nil, err
		}
	}

	return u.repo.ReadOpenTasks(ctx, userID, noteID, limit)
}

func (u *Usecase) AddNoteTag(ctx context.Context, userID, noteID uuid.UUID, tag string) error {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return models.ErrValidation
	}

	return u.repo.AddNoteTag(ctx, userID, noteID, tag)
}

func (u *Usecase) RemoveNoteTag(ctx context.Context, userID, noteID uuid.UUID, tag string) error {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return models.ErrValidation
	}

	return u.repo.RemoveNoteTag(ctx, userID, noteID, tag)
}
