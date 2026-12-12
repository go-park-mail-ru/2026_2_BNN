package client

import (
	"context"
	"testing"
	"time"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestAssistantMethods(t *testing.T) {
	client, uc := newClient(t)
	ctx := context.Background()
	userID, noteID := uuid.NewV4(), uuid.NewV4()
	now := time.Now().UTC().Truncate(time.Microsecond)
	note := models.Note{
		ID: noteID, CreatedBy: userID, Title: "План", Role: "editor", CreatedAt: now, UpdatedAt: now,
		Blocks: []models.Block{{ID: uuid.NewV4(), Content: []byte(`{"type":"checklist","text":"a"}`), CreatedAt: now, UpdatedAt: now, Version: 2}},
	}

	uc.EXPECT().GetNotesByTag(gomock.Any(), userID, "учёба", int64(10), int64(2)).Return([]models.Note{note}, nil)
	list, err := client.GetNotesByTag(ctx, userID, "учёба", 10, 2)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "editor", list[0].Role)

	uc.EXPECT().GetChildNotes(gomock.Any(), userID, noteID).Return([]models.Note{note}, nil)
	list, err = client.GetChildNotes(ctx, userID, noteID)
	require.NoError(t, err)
	assert.Len(t, list, 1)

	uc.EXPECT().SearchNotes(gomock.Any(), userID, "план", int64(5)).Return([]models.Note{note}, nil)
	list, err = client.SearchNotes(ctx, userID, "план", 5)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, note.Blocks[0].ID, list[0].Blocks[0].ID)

	uc.EXPECT().GetOpenTasks(gomock.Any(), userID, &noteID, int64(50)).Return([]models.Note{note}, nil)
	list, err = client.GetOpenTasks(ctx, userID, &noteID, 50)
	require.NoError(t, err)
	assert.Len(t, list, 1)

	uc.EXPECT().GetOpenTasks(gomock.Any(), userID, (*uuid.UUID)(nil), int64(50)).Return(nil, nil)
	list, err = client.GetOpenTasks(ctx, userID, nil, 50)
	require.NoError(t, err)
	assert.Empty(t, list)

	uc.EXPECT().AddNoteTag(gomock.Any(), userID, noteID, "учёба").Return(nil)
	require.NoError(t, client.AddNoteTag(ctx, userID, noteID, "учёба"))

	uc.EXPECT().RemoveNoteTag(gomock.Any(), userID, noteID, "учёба").Return(nil)
	require.NoError(t, client.RemoveNoteTag(ctx, userID, noteID, "учёба"))
}

func TestAssistantMethodsErrors(t *testing.T) {
	client, uc := newClient(t)
	ctx := context.Background()
	userID, noteID := uuid.NewV4(), uuid.NewV4()

	uc.EXPECT().GetNotesByTag(gomock.Any(), userID, "x", int64(1), int64(0)).Return(nil, models.ErrValidation)
	_, err := client.GetNotesByTag(ctx, userID, "x", 1, 0)
	assert.ErrorIs(t, err, models.ErrValidation)

	uc.EXPECT().GetChildNotes(gomock.Any(), userID, noteID).Return(nil, models.ErrNoteNotFound)
	_, err = client.GetChildNotes(ctx, userID, noteID)
	assert.ErrorIs(t, err, models.ErrNoteNotFound)

	uc.EXPECT().SearchNotes(gomock.Any(), userID, "x", int64(1)).Return(nil, models.ErrValidation)
	_, err = client.SearchNotes(ctx, userID, "x", 1)
	assert.ErrorIs(t, err, models.ErrValidation)

	uc.EXPECT().GetOpenTasks(gomock.Any(), userID, (*uuid.UUID)(nil), int64(1)).Return(nil, models.ErrValidation)
	_, err = client.GetOpenTasks(ctx, userID, nil, 1)
	assert.ErrorIs(t, err, models.ErrValidation)

	uc.EXPECT().AddNoteTag(gomock.Any(), userID, noteID, "x").Return(models.ErrTagNotFound)
	assert.ErrorIs(t, client.AddNoteTag(ctx, userID, noteID, "x"), models.ErrTagNotFound)

	uc.EXPECT().RemoveNoteTag(gomock.Any(), userID, noteID, "x").Return(models.ErrForbidden)
	assert.ErrorIs(t, client.RemoveNoteTag(ctx, userID, noteID, "x"), models.ErrForbidden)
}
