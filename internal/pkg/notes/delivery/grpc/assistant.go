package grpc

import (
	"context"

	"bnn/internal/pkg/notes/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"
	"bnn/internal/pkg/utils/grpcerr"

	uuid "github.com/satori/go.uuid"
	"google.golang.org/protobuf/types/known/emptypb"
)

func (h *Handler) GetNotesByTag(ctx context.Context, in *gen.GetNotesByTagRequest) (*gen.NotesResponse, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	list, err := h.uc.GetNotesByTag(ctx, userID, in.GetTag(), in.GetLimit(), in.GetOffset())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return toNotesResponse(list), nil
}

func (h *Handler) GetChildNotes(ctx context.Context, in *gen.NoteRequest) (*gen.NotesResponse, error) {
	userID, noteID, err := parseNoteRequest(in)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	list, err := h.uc.GetChildNotes(ctx, userID, noteID)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return toNotesResponse(list), nil
}

func (h *Handler) SearchNotes(ctx context.Context, in *gen.SearchNotesRequest) (*gen.NotesResponse, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	list, err := h.uc.SearchNotes(ctx, userID, in.GetQuery(), in.GetLimit())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return toNotesResponse(list), nil
}

func (h *Handler) GetOpenTasks(ctx context.Context, in *gen.GetOpenTasksRequest) (*gen.NotesResponse, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	noteID, err := grpcconv.ParseOptionalUUID(in.NoteId)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	list, err := h.uc.GetOpenTasks(ctx, userID, noteID, in.GetLimit())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return toNotesResponse(list), nil
}

func (h *Handler) AddNoteTag(ctx context.Context, in *gen.NoteTagRequest) (*emptypb.Empty, error) {
	return h.changeNoteTag(ctx, in, h.uc.AddNoteTag)
}

func (h *Handler) RemoveNoteTag(ctx context.Context, in *gen.NoteTagRequest) (*emptypb.Empty, error) {
	return h.changeNoteTag(ctx, in, h.uc.RemoveNoteTag)
}

type noteTagChange func(ctx context.Context, userID, noteID uuid.UUID, tag string) error

func (h *Handler) changeNoteTag(ctx context.Context, in *gen.NoteTagRequest, change noteTagChange) (*emptypb.Empty, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	noteID, err := grpcconv.ParseUUID(in.GetNoteId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	if err := change(ctx, userID, noteID, in.GetTag()); err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	h.publishNoteChange(noteID)
	return &emptypb.Empty{}, nil
}
