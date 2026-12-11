package client

import (
	"context"
	"testing"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestClientIcons(t *testing.T) {
	c, uc := newClient(t)
	ctx := context.Background()
	userID, noteID := uuid.NewV4(), uuid.NewV4()

	uc.EXPECT().UpdateIcon(gomock.Any(), userID, noteID, []byte("img"), "image/webp").
		Return(models.Note{ID: noteID, CreatedBy: userID, IconImage: "/note-icons/a.webp"}, nil)
	note, err := c.UpdateIcon(ctx, userID, noteID, []byte("img"), "image/webp")
	require.NoError(t, err)
	assert.Equal(t, "/note-icons/a.webp", note.IconImage)

	uc.EXPECT().UpdateIcon(gomock.Any(), userID, noteID, gomock.Any(), gomock.Any()).Return(models.Note{}, models.ErrUnsupportedFileType)
	_, err = c.UpdateIcon(ctx, userID, noteID, []byte("pdf"), "application/pdf")
	assert.ErrorIs(t, err, models.ErrUnsupportedFileType)

	uc.EXPECT().SetIconPreset(gomock.Any(), userID, noteID, "bookmark", "#A98BF0FF").
		Return(models.Note{ID: noteID, CreatedBy: userID, IconPreset: "bookmark", IconColor: "#A98BF0FF"}, nil)
	note, err = c.SetIconPreset(ctx, userID, noteID, "bookmark", "#A98BF0FF")
	require.NoError(t, err)
	assert.Equal(t, "bookmark", note.IconPreset)
	assert.Equal(t, "#A98BF0FF", note.IconColor)

	uc.EXPECT().SetIconPreset(gomock.Any(), userID, noteID, "bad id", "#A98BF0FF").Return(models.Note{}, models.ErrValidation)
	_, err = c.SetIconPreset(ctx, userID, noteID, "bad id", "#A98BF0FF")
	assert.ErrorIs(t, err, models.ErrValidation)

	uc.EXPECT().DeleteIcon(gomock.Any(), userID, noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
	note, err = c.DeleteIcon(ctx, userID, noteID)
	require.NoError(t, err)
	assert.Empty(t, note.IconImage)

	uc.EXPECT().DeleteIcon(gomock.Any(), userID, noteID).Return(models.Note{}, models.ErrForbidden)
	_, err = c.DeleteIcon(ctx, userID, noteID)
	assert.ErrorIs(t, err, models.ErrForbidden)
}
