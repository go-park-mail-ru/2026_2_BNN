package delivery

import (
	"context"
	"errors"
	"net/http"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/delivery/http/api"
	"bnn/internal/pkg/utils/ctxutil"
	"bnn/internal/pkg/utils/upload"

	uuid "github.com/satori/go.uuid"
)

const (
	iconField      = "icon"
	maxIconSize5MB = 5 << 20
)

func (h *Handler) UpdateIcon(ctx context.Context, req api.UpdateIconRequestObject) (api.UpdateIconResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.UpdateIcon401Response{}, nil
	}

	data, err := upload.ReadFile(req.Body, iconField, maxIconSize5MB)
	if errors.Is(err, upload.ErrFileTooLarge) || errors.As(err, new(*http.MaxBytesError)) {
		return api.UpdateIcon413Response{}, nil
	}
	if err != nil {
		return api.UpdateIcon400Response{}, nil
	}

	note, err := h.uc.UpdateIcon(ctx, userID, uuid.UUID(req.Id), data, http.DetectContentType(data))
	if errors.Is(err, models.ErrUnsupportedFileType) {
		return api.UpdateIcon415Response{}, nil
	}
	if errors.Is(err, models.ErrForbidden) {
		return api.UpdateIcon403Response{}, nil
	}
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.UpdateIcon404Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.UpdateIcon200JSONResponse(toAPINote(note)), nil
}

func (h *Handler) SetIconPreset(ctx context.Context, req api.SetIconPresetRequestObject) (api.SetIconPresetResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.SetIconPreset401Response{}, nil
	}
	if req.Body == nil {
		return api.SetIconPreset400Response{}, nil
	}

	note, err := h.uc.SetIconPreset(ctx, userID, uuid.UUID(req.Id), req.Body.Id, req.Body.Background)
	if errors.Is(err, models.ErrValidation) {
		return api.SetIconPreset400Response{}, nil
	}
	if errors.Is(err, models.ErrForbidden) {
		return api.SetIconPreset403Response{}, nil
	}
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.SetIconPreset404Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.SetIconPreset200JSONResponse(toAPINote(note)), nil
}

func (h *Handler) DeleteIcon(ctx context.Context, req api.DeleteIconRequestObject) (api.DeleteIconResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.DeleteIcon401Response{}, nil
	}

	note, err := h.uc.DeleteIcon(ctx, userID, uuid.UUID(req.Id))
	if errors.Is(err, models.ErrForbidden) {
		return api.DeleteIcon403Response{}, nil
	}
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.DeleteIcon404Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.DeleteIcon200JSONResponse(toAPINote(note)), nil
}
