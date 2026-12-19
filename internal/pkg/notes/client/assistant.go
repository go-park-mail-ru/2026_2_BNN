package client

import (
	"context"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/delivery/grpc/convert"
	"bnn/internal/pkg/notes/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"
	"bnn/internal/pkg/utils/grpcerr"

	uuid "github.com/satori/go.uuid"
)

func (c *Client) GetNotesByTag(ctx context.Context, userID uuid.UUID, tag string, limit, offset int64) ([]models.Note, error) {
	resp, err := c.client.GetNotesByTag(ctx, &gen.GetNotesByTagRequest{
		UserId: userID.String(),
		Tag:    tag,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return nil, grpcerr.FromStatus(err)
	}
	return convert.NotesFromProto(resp.GetNotes())
}

func (c *Client) GetChildNotes(ctx context.Context, userID, noteID uuid.UUID) ([]models.Note, error) {
	resp, err := c.client.GetChildNotes(ctx, &gen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()})
	if err != nil {
		return nil, grpcerr.FromStatus(err)
	}
	return convert.NotesFromProto(resp.GetNotes())
}

func (c *Client) SearchNotes(ctx context.Context, userID uuid.UUID, query string, limit int64) ([]models.Note, error) {
	resp, err := c.client.SearchNotes(ctx, &gen.SearchNotesRequest{
		UserId: userID.String(),
		Query:  query,
		Limit:  limit,
	})
	if err != nil {
		return nil, grpcerr.FromStatus(err)
	}
	return convert.NotesFromProto(resp.GetNotes())
}

func (c *Client) GetOpenTasks(ctx context.Context, userID uuid.UUID, noteID *uuid.UUID, limit int64) ([]models.Note, error) {
	resp, err := c.client.GetOpenTasks(ctx, &gen.GetOpenTasksRequest{
		UserId: userID.String(),
		NoteId: grpcconv.OptionalUUIDToString(noteID),
		Limit:  limit,
	})
	if err != nil {
		return nil, grpcerr.FromStatus(err)
	}
	return convert.NotesFromProto(resp.GetNotes())
}

func (c *Client) AddNoteTag(ctx context.Context, userID, noteID uuid.UUID, tag string) error {
	_, err := c.client.AddNoteTag(ctx, &gen.NoteTagRequest{UserId: userID.String(), NoteId: noteID.String(), Tag: tag})
	return grpcerr.FromStatus(err)
}

func (c *Client) RemoveNoteTag(ctx context.Context, userID, noteID uuid.UUID, tag string) error {
	_, err := c.client.RemoveNoteTag(ctx, &gen.NoteTagRequest{UserId: userID.String(), NoteId: noteID.String(), Tag: tag})
	return grpcerr.FromStatus(err)
}
