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
	headerField      = "header"
	maxHeaderSize5MB = 5 << 20
)

func (h *Handler) UpdateHeader(ctx context.Context, req api.UpdateHeaderRequestObject) (api.UpdateHeaderResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.UpdateHeader401Response{}, nil
	}

	data, err := upload.ReadFile(req.Body, headerField, maxHeaderSize5MB)
	if errors.Is(err, upload.ErrFileTooLarge) || errors.As(err, new(*http.MaxBytesError)) {
		return api.UpdateHeader413Response{}, nil
	}
	if err != nil {
		return api.UpdateHeader400Response{}, nil
	}

	note, err := h.uc.UpdateHeader(ctx, userID, uuid.UUID(req.Id), data, http.DetectContentType(data))
	if errors.Is(err, models.ErrUnsupportedFileType) {
		return api.UpdateHeader415Response{}, nil
	}
	if errors.Is(err, models.ErrForbidden) {
		return api.UpdateHeader403Response{}, nil
	}
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.UpdateHeader404Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.UpdateHeader200JSONResponse(toAPINote(note)), nil
}

func (h *Handler) SetHeaderPreset(ctx context.Context, req api.SetHeaderPresetRequestObject) (api.SetHeaderPresetResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.SetHeaderPreset401Response{}, nil
	}
	if req.Body == nil {
		return api.SetHeaderPreset400Response{}, nil
	}

	note, err := h.uc.SetHeaderPreset(ctx, userID, uuid.UUID(req.Id), string(req.Body.PresetId), req.Body.Color)
	if errors.Is(err, models.ErrValidation) {
		return api.SetHeaderPreset400Response{}, nil
	}
	if errors.Is(err, models.ErrForbidden) {
		return api.SetHeaderPreset403Response{}, nil
	}
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.SetHeaderPreset404Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.SetHeaderPreset200JSONResponse(toAPINote(note)), nil
}

func (h *Handler) DeleteHeader(ctx context.Context, req api.DeleteHeaderRequestObject) (api.DeleteHeaderResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.DeleteHeader401Response{}, nil
	}

	note, err := h.uc.DeleteHeader(ctx, userID, uuid.UUID(req.Id))
	if errors.Is(err, models.ErrForbidden) {
		return api.DeleteHeader403Response{}, nil
	}
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.DeleteHeader404Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.DeleteHeader200JSONResponse(toAPINote(note)), nil
}
