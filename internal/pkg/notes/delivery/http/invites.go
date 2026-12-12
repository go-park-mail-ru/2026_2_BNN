package delivery

import (
	"context"
	"errors"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/delivery/http/api"
	"bnn/internal/pkg/utils/ctxutil"

	openapi_types "github.com/oapi-codegen/runtime/types"
	uuid "github.com/satori/go.uuid"
)

func toAPIInviteLink(link *models.NoteInviteLink) api.InviteLinkResponse {
	response := api.InviteLinkResponse{}
	if link != nil {
		response.Invite = &api.NoteInviteLink{Url: link.URL, Role: api.NoteInviteLinkRole(link.Role), ExpiresAt: link.ExpiresAt}
	}
	return response
}

func (h *Handler) GetInviteLink(ctx context.Context, req api.GetInviteLinkRequestObject) (api.GetInviteLinkResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.GetInviteLink401Response{}, nil
	}
	link, err := h.uc.GetInviteLink(ctx, userID, uuid.UUID(req.Id))
	if errors.Is(err, models.ErrForbidden) {
		return api.GetInviteLink403Response{}, nil
	}
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.GetInviteLink404Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetInviteLink200JSONResponse(toAPIInviteLink(link)), nil
}

func (h *Handler) RotateInviteLink(ctx context.Context, req api.RotateInviteLinkRequestObject) (api.RotateInviteLinkResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.RotateInviteLink401Response{}, nil
	}
	link, err := h.uc.RotateInviteLink(ctx, userID, uuid.UUID(req.Id))
	if errors.Is(err, models.ErrForbidden) {
		return api.RotateInviteLink403Response{}, nil
	}
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.RotateInviteLink404Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.RotateInviteLink200JSONResponse(toAPIInviteLink(link)), nil
}

func (h *Handler) RevokeInviteLink(ctx context.Context, req api.RevokeInviteLinkRequestObject) (api.RevokeInviteLinkResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.RevokeInviteLink401Response{}, nil
	}
	err := h.uc.RevokeInviteLink(ctx, userID, uuid.UUID(req.Id))
	if errors.Is(err, models.ErrForbidden) {
		return api.RevokeInviteLink403Response{}, nil
	}
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.RevokeInviteLink404Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.RevokeInviteLink204Response{}, nil
}

func (h *Handler) AcceptNoteInvite(ctx context.Context, req api.AcceptNoteInviteRequestObject) (api.AcceptNoteInviteResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.AcceptNoteInvite401Response{}, nil
	}
	result, err := h.uc.AcceptNoteInvite(ctx, userID, req.Token)
	if errors.Is(err, models.ErrForbidden) {
		return api.AcceptNoteInvite403Response{}, nil
	}
	if errors.Is(err, models.ErrNoteInviteNotFound) {
		return api.AcceptNoteInvite404Response{}, nil
	}
	if errors.Is(err, models.ErrNoteInviteGone) {
		return api.AcceptNoteInvite410Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.AcceptNoteInvite200JSONResponse{NoteId: openapi_types.UUID(result.NoteID), Role: api.NoteInviteAcceptanceRole(result.Role)}, nil
}
