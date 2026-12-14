package grpc

import (
	"context"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/delivery/grpc/gen"
	"bnn/internal/pkg/notes/mocks"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestIcons(t *testing.T) {
	ctx := context.Background()
	userID, noteID := uuid.NewV4(), uuid.NewV4()

	uc := mocks.NewMockUsecase(gomock.NewController(t))
	h := NewHandler(uc)

	uc.EXPECT().UpdateIcon(gomock.Any(), userID, noteID, []byte("img"), "image/webp").
		Return(models.Note{ID: noteID, CreatedBy: userID, IconImage: "/note-icons/a.webp"}, nil)
	resp, err := h.UpdateIcon(ctx, &gen.UpdateIconRequest{UserId: userID.String(), NoteId: noteID.String(), Data: []byte("img"), ContentType: "image/webp"})
	require.NoError(t, err)
	assert.Equal(t, "/note-icons/a.webp", resp.GetIconImage())

	uc.EXPECT().UpdateIcon(gomock.Any(), userID, noteID, gomock.Any(), gomock.Any()).Return(models.Note{}, models.ErrUnsupportedFileType)
	_, err = h.UpdateIcon(ctx, &gen.UpdateIconRequest{UserId: userID.String(), NoteId: noteID.String()})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = h.UpdateIcon(ctx, &gen.UpdateIconRequest{UserId: "bad", NoteId: noteID.String()})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = h.UpdateIcon(ctx, &gen.UpdateIconRequest{UserId: userID.String(), NoteId: "bad"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	presetReq := &gen.SetIconPresetRequest{UserId: userID.String(), NoteId: noteID.String(), PresetId: "bookmark", Color: "#A98BF0FF"}
	uc.EXPECT().SetIconPreset(gomock.Any(), userID, noteID, "bookmark", "#A98BF0FF").
		Return(models.Note{ID: noteID, CreatedBy: userID, IconPreset: "bookmark", IconColor: "#A98BF0FF"}, nil)
	resp, err = h.SetIconPreset(ctx, presetReq)
	require.NoError(t, err)
	assert.Equal(t, "bookmark", resp.GetIconPreset())
	assert.Equal(t, "#A98BF0FF", resp.GetIconColor())

	uc.EXPECT().SetIconPreset(gomock.Any(), userID, noteID, "bookmark", "#A98BF0FF").Return(models.Note{}, models.ErrValidation)
	_, err = h.SetIconPreset(ctx, presetReq)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = h.SetIconPreset(ctx, &gen.SetIconPresetRequest{UserId: "bad", NoteId: noteID.String()})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = h.SetIconPreset(ctx, &gen.SetIconPresetRequest{UserId: userID.String(), NoteId: "bad"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	uc.EXPECT().DeleteIcon(gomock.Any(), userID, noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
	resp, err = h.DeleteIcon(ctx, &gen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()})
	require.NoError(t, err)
	assert.Empty(t, resp.GetIconImage())

	uc.EXPECT().DeleteIcon(gomock.Any(), userID, noteID).Return(models.Note{}, models.ErrForbidden)
	_, err = h.DeleteIcon(ctx, &gen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	_, err = h.DeleteIcon(ctx, &gen.NoteRequest{UserId: "bad"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}
