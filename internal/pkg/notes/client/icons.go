package client

import (
	"context"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcerr"

	uuid "github.com/satori/go.uuid"
)

func (c *Client) UpdateIcon(ctx context.Context, userID, noteID uuid.UUID, data []byte, contentType string) (models.Note, error) {
	resp, err := c.client.UpdateIcon(ctx, &gen.UpdateIconRequest{
		UserId:      userID.String(),
		NoteId:      noteID.String(),
		Data:        data,
		ContentType: contentType,
	})
	if err != nil {
		return models.Note{}, grpcerr.FromStatus(err)
	}
	return fullNoteFromProto(resp)
}

func (c *Client) SetIconPreset(ctx context.Context, userID, noteID uuid.UUID, presetID, color string) (models.Note, error) {
	resp, err := c.client.SetIconPreset(ctx, &gen.SetIconPresetRequest{
		UserId:   userID.String(),
		NoteId:   noteID.String(),
		PresetId: presetID,
		Color:    color,
	})
	if err != nil {
		return models.Note{}, grpcerr.FromStatus(err)
	}
	return fullNoteFromProto(resp)
}

func (c *Client) DeleteIcon(ctx context.Context, userID, noteID uuid.UUID) (models.Note, error) {
	resp, err := c.client.DeleteIcon(ctx, &gen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()})
	if err != nil {
		return models.Note{}, grpcerr.FromStatus(err)
	}
	return fullNoteFromProto(resp)
}
