package grpc

import (
	"context"
	"testing"

	"bnn/internal/pkg/notes/delivery/grpc/gen"
	"bnn/internal/pkg/notes/mocks"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestAssistantHandlersRejectBadIDs(t *testing.T) {
	h := NewHandler(mocks.NewMockUsecase(gomock.NewController(t)))
	ctx := context.Background()
	good := uuid.NewV4().String()
	bad := "bad"

	calls := map[string]func() error{
		"tag user": func() error {
			_, err := h.GetNotesByTag(ctx, &gen.GetNotesByTagRequest{UserId: bad})
			return err
		},
		"children": func() error {
			_, err := h.GetChildNotes(ctx, &gen.NoteRequest{UserId: good, NoteId: bad})
			return err
		},
		"search user": func() error {
			_, err := h.SearchNotes(ctx, &gen.SearchNotesRequest{UserId: bad})
			return err
		},
		"tasks user": func() error {
			_, err := h.GetOpenTasks(ctx, &gen.GetOpenTasksRequest{UserId: bad})
			return err
		},
		"tasks note": func() error {
			_, err := h.GetOpenTasks(ctx, &gen.GetOpenTasksRequest{UserId: good, NoteId: &bad})
			return err
		},
		"add tag user": func() error {
			_, err := h.AddNoteTag(ctx, &gen.NoteTagRequest{UserId: bad, NoteId: good})
			return err
		},
		"remove tag note": func() error {
			_, err := h.RemoveNoteTag(ctx, &gen.NoteTagRequest{UserId: good, NoteId: bad})
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, codes.InvalidArgument, status.Code(call()))
		})
	}
}
