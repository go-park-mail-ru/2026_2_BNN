package client

import (
	"context"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"
	"bnn/internal/pkg/utils/grpcerr"

	uuid "github.com/satori/go.uuid"
)

func inviteLinkFromProto(link *gen.NoteInviteLink) *models.NoteInviteLink {
	if link == nil {
		return nil
	}
	return &models.NoteInviteLink{URL: link.GetUrl(), Role: link.GetRole(), ExpiresAt: grpcconv.TimeFromProto(link.GetExpiresAt())}
}

func (c *Client) GetInviteLink(ctx context.Context, userID, noteID uuid.UUID) (*models.NoteInviteLink, error) {
	resp, err := c.client.GetInviteLink(ctx, &gen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()})
	if err != nil {
		return nil, grpcerr.FromStatus(err)
	}
	return inviteLinkFromProto(resp.GetInvite()), nil
}

func (c *Client) RotateInviteLink(ctx context.Context, userID, noteID uuid.UUID) (*models.NoteInviteLink, error) {
	resp, err := c.client.RotateInviteLink(ctx, &gen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()})
	if err != nil {
		return nil, grpcerr.FromStatus(err)
	}
	return inviteLinkFromProto(resp.GetInvite()), nil
}

func (c *Client) RevokeInviteLink(ctx context.Context, userID, noteID uuid.UUID) error {
	_, err := c.client.RevokeInviteLink(ctx, &gen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()})
	return grpcerr.FromStatus(err)
}

func (c *Client) AcceptNoteInvite(ctx context.Context, userID uuid.UUID, token string) (models.NoteInviteAcceptance, error) {
	resp, err := c.client.AcceptNoteInvite(ctx, &gen.AcceptNoteInviteRequest{UserId: userID.String(), Token: token})
	if err != nil {
		return models.NoteInviteAcceptance{}, grpcerr.FromStatus(err)
	}
	noteID, err := grpcconv.ParseUUID(resp.GetNoteId())
	if err != nil {
		return models.NoteInviteAcceptance{}, err
	}
	return models.NoteInviteAcceptance{NoteID: noteID, Role: resp.GetRole()}, nil
}
