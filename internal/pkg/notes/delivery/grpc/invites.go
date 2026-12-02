package grpc

import (
	"context"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"
	"bnn/internal/pkg/utils/grpcerr"

	"google.golang.org/protobuf/types/known/emptypb"
)

func inviteLinkToProto(link *models.NoteInviteLink) *gen.NoteInviteLink {
	if link == nil {
		return nil
	}
	return &gen.NoteInviteLink{Url: link.URL, Role: link.Role, ExpiresAt: grpcconv.TimeToProto(link.ExpiresAt)}
}

func (h *Handler) GetInviteLink(ctx context.Context, in *gen.NoteRequest) (*gen.InviteLinkResponse, error) {
	userID, noteID, err := parseNoteRequest(in)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	link, err := h.uc.GetInviteLink(ctx, userID, noteID)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	return &gen.InviteLinkResponse{Invite: inviteLinkToProto(link)}, nil
}

func (h *Handler) RotateInviteLink(ctx context.Context, in *gen.NoteRequest) (*gen.InviteLinkResponse, error) {
	userID, noteID, err := parseNoteRequest(in)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	link, err := h.uc.RotateInviteLink(ctx, userID, noteID)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	return &gen.InviteLinkResponse{Invite: inviteLinkToProto(link)}, nil
}

func (h *Handler) RevokeInviteLink(ctx context.Context, in *gen.NoteRequest) (*emptypb.Empty, error) {
	userID, noteID, err := parseNoteRequest(in)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	if err := h.uc.RevokeInviteLink(ctx, userID, noteID); err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	return &emptypb.Empty{}, nil
}

func (h *Handler) AcceptNoteInvite(ctx context.Context, in *gen.AcceptNoteInviteRequest) (*gen.NoteInviteAcceptance, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	result, err := h.uc.AcceptNoteInvite(ctx, userID, in.GetToken())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	h.publishNoteChange(result.NoteID)
	return &gen.NoteInviteAcceptance{NoteId: result.NoteID.String(), Role: result.Role}, nil
}
