package grpc

import (
	"context"

	"bnn/internal/pkg/notes/delivery/grpc/convert"
	"bnn/internal/pkg/notes/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"
	"bnn/internal/pkg/utils/grpcerr"
)

func (h *Handler) UpdateIcon(ctx context.Context, in *gen.UpdateIconRequest) (*gen.Note, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	noteID, err := grpcconv.ParseUUID(in.GetNoteId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	note, err := h.uc.UpdateIcon(ctx, userID, noteID, in.GetData(), in.GetContentType())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	h.publishNoteChange(noteID)
	return convert.NoteToProto(note), nil
}

func (h *Handler) SetIconPreset(ctx context.Context, in *gen.SetIconPresetRequest) (*gen.Note, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	noteID, err := grpcconv.ParseUUID(in.GetNoteId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	note, err := h.uc.SetIconPreset(ctx, userID, noteID, in.GetPresetId(), in.GetColor())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	h.publishNoteChange(noteID)
	return convert.NoteToProto(note), nil
}

func (h *Handler) DeleteIcon(ctx context.Context, in *gen.NoteRequest) (*gen.Note, error) {
	userID, noteID, err := parseNoteRequest(in)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	note, err := h.uc.DeleteIcon(ctx, userID, noteID)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	h.publishNoteChange(noteID)
	return convert.NoteToProto(note), nil
}
