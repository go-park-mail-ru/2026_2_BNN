package usecase

import (
	"context"
	"errors"
	"path"
	"strings"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	uuid "github.com/satori/go.uuid"
)

var allowedImageTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

var headerPresets = map[string]bool{
	"lagoon":   true,
	"dunes":    true,
	"arches":   true,
	"pebbles":  true,
	"ribbon":   true,
	"terraces": true,
	"tide":     true,
	"halo":     true,
	"folds":    true,
	"islands":  true,
	"vault":    true,
	"petals":   true,
}

var paletteColors = map[string]bool{
	"#73B0FFFF": true,
	"#5CC9A7FF": true,
	"#8BCF6AFF": true,
	"#F5C451FF": true,
	"#FF9F5AFF": true,
	"#F47C7CFF": true,
	"#F28FC5FF": true,
	"#A98BF0FF": true,
	"#9AA8BAFF": true,
}

var errHeadersUnconfigured = errors.New("note headers storage is not configured")

func (u *Usecase) SetHeaderStorage(storage notes.FileStorage) {
	u.headers = storage
}

func (u *Usecase) UpdateHeader(ctx context.Context, userID, noteID uuid.UUID, data []byte, contentType string) (models.Note, error) {
	if u.headers == nil {
		return models.Note{}, errHeadersUnconfigured
	}
	ext, ok := allowedImageTypes[contentType]
	if !ok {
		return models.Note{}, models.ErrUnsupportedFileType
	}
	if err := u.checkCanEdit(ctx, userID, noteID); err != nil {
		return models.Note{}, err
	}

	key := uuid.NewV4().String() + ext
	header, err := u.headers.PublicPath(key)
	if err != nil {
		return models.Note{}, err
	}
	if err := u.headers.PutFile(ctx, key, data, contentType); err != nil {
		return models.Note{}, err
	}

	oldHeader, err := u.repo.UpdateHeader(ctx, userID, noteID, header, "", "")
	if err != nil {
		_ = u.headers.DeleteFile(ctx, key)
		return models.Note{}, err
	}
	deleteStoredFile(ctx, u.headers, oldHeader)

	return u.GetNote(ctx, userID, noteID)
}

func (u *Usecase) SetHeaderPreset(ctx context.Context, userID, noteID uuid.UUID, presetID, color string) (models.Note, error) {
	if u.headers == nil {
		return models.Note{}, errHeadersUnconfigured
	}
	color = strings.ToUpper(color)
	if !headerPresets[presetID] || !paletteColors[color] {
		return models.Note{}, models.ErrValidation
	}
	if err := u.checkCanEdit(ctx, userID, noteID); err != nil {
		return models.Note{}, err
	}

	oldHeader, err := u.repo.UpdateHeader(ctx, userID, noteID, "", presetID, color)
	if err != nil {
		return models.Note{}, err
	}
	deleteStoredFile(ctx, u.headers, oldHeader)

	return u.GetNote(ctx, userID, noteID)
}

func (u *Usecase) DeleteHeader(ctx context.Context, userID, noteID uuid.UUID) (models.Note, error) {
	if u.headers == nil {
		return models.Note{}, errHeadersUnconfigured
	}
	if err := u.checkCanEdit(ctx, userID, noteID); err != nil {
		return models.Note{}, err
	}

	oldHeader, err := u.repo.UpdateHeader(ctx, userID, noteID, "", "", "")
	if err != nil {
		return models.Note{}, err
	}
	deleteStoredFile(ctx, u.headers, oldHeader)

	return u.GetNote(ctx, userID, noteID)
}

func (u *Usecase) checkCanEdit(ctx context.Context, userID, noteID uuid.UUID) error {
	role, err := u.CheckAccess(ctx, userID, noteID)
	if err != nil {
		return err
	}
	if role != RoleOwner && role != RoleEditor {
		return models.ErrForbidden
	}
	return nil
}

func deleteStoredFile(ctx context.Context, storage notes.FileStorage, publicPath string) {
	if publicPath == "" {
		return
	}
	_ = storage.DeleteFile(ctx, path.Base(publicPath))
}
