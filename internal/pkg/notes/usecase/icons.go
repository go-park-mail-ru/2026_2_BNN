package usecase

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	uuid "github.com/satori/go.uuid"
)

var iconPresetPattern = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

var errIconsUnconfigured = errors.New("note icons storage is not configured")

func (u *Usecase) SetIconStorage(storage notes.FileStorage) {
	u.icons = storage
}

func (u *Usecase) UpdateIcon(ctx context.Context, userID, noteID uuid.UUID, data []byte, contentType string) (models.Note, error) {
	if u.icons == nil {
		return models.Note{}, errIconsUnconfigured
	}
	ext, ok := allowedImageTypes[contentType]
	if !ok {
		return models.Note{}, models.ErrUnsupportedFileType
	}
	if err := u.checkCanEdit(ctx, userID, noteID); err != nil {
		return models.Note{}, err
	}

	key := uuid.NewV4().String() + ext
	image, err := u.icons.PublicPath(key)
	if err != nil {
		return models.Note{}, err
	}
	if err := u.icons.PutFile(ctx, key, data, contentType); err != nil {
		return models.Note{}, err
	}

	oldImage, err := u.repo.UpdateIcon(ctx, userID, noteID, "", "", image)
	if err != nil {
		_ = u.icons.DeleteFile(ctx, key)
		return models.Note{}, err
	}
	deleteStoredFile(ctx, u.icons, oldImage)

	return u.GetNote(ctx, userID, noteID)
}

func (u *Usecase) SetIconPreset(ctx context.Context, userID, noteID uuid.UUID, presetID, color string) (models.Note, error) {
	if u.icons == nil {
		return models.Note{}, errIconsUnconfigured
	}
	color = strings.ToUpper(color)
	if !iconPresetPattern.MatchString(presetID) || !notes.HasPreset(notes.PaletteColors, color) {
		return models.Note{}, models.ErrValidation
	}
	if err := u.checkCanEdit(ctx, userID, noteID); err != nil {
		return models.Note{}, err
	}

	oldImage, err := u.repo.UpdateIcon(ctx, userID, noteID, presetID, color, "")
	if err != nil {
		return models.Note{}, err
	}
	deleteStoredFile(ctx, u.icons, oldImage)

	return u.GetNote(ctx, userID, noteID)
}

func (u *Usecase) DeleteIcon(ctx context.Context, userID, noteID uuid.UUID) (models.Note, error) {
	if u.icons == nil {
		return models.Note{}, errIconsUnconfigured
	}
	if err := u.checkCanEdit(ctx, userID, noteID); err != nil {
		return models.Note{}, err
	}

	oldImage, err := u.repo.UpdateIcon(ctx, userID, noteID, "", "", "")
	if err != nil {
		return models.Note{}, err
	}
	deleteStoredFile(ctx, u.icons, oldImage)

	return u.GetNote(ctx, userID, noteID)
}
