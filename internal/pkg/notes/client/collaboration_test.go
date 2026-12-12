package client

import (
	"context"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestClientHeaders(t *testing.T) {
	c, uc := newClient(t)
	ctx := context.Background()
	userID, noteID := uuid.NewV4(), uuid.NewV4()

	uc.EXPECT().UpdateHeader(gomock.Any(), userID, noteID, []byte("img"), "image/webp").
		Return(models.Note{ID: noteID, CreatedBy: userID, Header: "/headers/a.webp"}, nil)
	note, err := c.UpdateHeader(ctx, userID, noteID, []byte("img"), "image/webp")
	require.NoError(t, err)
	assert.Equal(t, "/headers/a.webp", note.Header)

	uc.EXPECT().UpdateHeader(gomock.Any(), userID, noteID, gomock.Any(), gomock.Any()).Return(models.Note{}, models.ErrUnsupportedFileType)
	_, err = c.UpdateHeader(ctx, userID, noteID, []byte("pdf"), "application/pdf")
	assert.ErrorIs(t, err, models.ErrUnsupportedFileType)

	uc.EXPECT().SetHeaderPreset(gomock.Any(), userID, noteID, "lagoon", "#73B0FFFF").
		Return(models.Note{ID: noteID, CreatedBy: userID, CoverPreset: "lagoon", CoverColor: "#73B0FFFF"}, nil)
	note, err = c.SetHeaderPreset(ctx, userID, noteID, "lagoon", "#73B0FFFF")
	require.NoError(t, err)
	assert.Equal(t, "lagoon", note.CoverPreset)
	assert.Equal(t, "#73B0FFFF", note.CoverColor)

	uc.EXPECT().SetHeaderPreset(gomock.Any(), userID, noteID, "sea", "#73B0FFFF").Return(models.Note{}, models.ErrValidation)
	_, err = c.SetHeaderPreset(ctx, userID, noteID, "sea", "#73B0FFFF")
	assert.ErrorIs(t, err, models.ErrValidation)

	uc.EXPECT().DeleteHeader(gomock.Any(), userID, noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
	note, err = c.DeleteHeader(ctx, userID, noteID)
	require.NoError(t, err)
	assert.Empty(t, note.Header)

	uc.EXPECT().DeleteHeader(gomock.Any(), userID, noteID).Return(models.Note{}, models.ErrForbidden)
	_, err = c.DeleteHeader(ctx, userID, noteID)
	assert.ErrorIs(t, err, models.ErrForbidden)
}

func TestClientInvites(t *testing.T) {
	c, uc := newClient(t)
	ctx := context.Background()
	userID, noteID := uuid.NewV4(), uuid.NewV4()
	expires := time.Now().UTC().Truncate(time.Microsecond)
	link := &models.NoteInviteLink{URL: "https://example.test/invite/x", Role: "editor", ExpiresAt: expires}

	uc.EXPECT().GetInviteLink(gomock.Any(), userID, noteID).Return(link, nil)
	got, err := c.GetInviteLink(ctx, userID, noteID)
	require.NoError(t, err)
	assert.Equal(t, link, got)

	uc.EXPECT().GetInviteLink(gomock.Any(), userID, noteID).Return(nil, nil)
	got, err = c.GetInviteLink(ctx, userID, noteID)
	require.NoError(t, err)
	assert.Nil(t, got)

	uc.EXPECT().RotateInviteLink(gomock.Any(), userID, noteID).Return(link, nil)
	got, err = c.RotateInviteLink(ctx, userID, noteID)
	require.NoError(t, err)
	assert.Equal(t, link, got)

	uc.EXPECT().RotateInviteLink(gomock.Any(), userID, noteID).Return(nil, models.ErrForbidden)
	_, err = c.RotateInviteLink(ctx, userID, noteID)
	assert.ErrorIs(t, err, models.ErrForbidden)

	uc.EXPECT().RevokeInviteLink(gomock.Any(), userID, noteID).Return(models.ErrNoteNotFound)
	assert.ErrorIs(t, c.RevokeInviteLink(ctx, userID, noteID), models.ErrNoteNotFound)

	uc.EXPECT().AcceptNoteInvite(gomock.Any(), userID, "token").Return(models.NoteInviteAcceptance{NoteID: noteID, Role: "viewer"}, nil)
	accepted, err := c.AcceptNoteInvite(ctx, userID, "token")
	require.NoError(t, err)
	assert.Equal(t, models.NoteInviteAcceptance{NoteID: noteID, Role: "viewer"}, accepted)

	uc.EXPECT().AcceptNoteInvite(gomock.Any(), userID, "old").Return(models.NoteInviteAcceptance{}, models.ErrNoteInviteGone)
	_, err = c.AcceptNoteInvite(ctx, userID, "old")
	assert.ErrorIs(t, err, models.ErrNoteInviteGone)
}

func TestClientNotifications(t *testing.T) {
	c, uc := newClient(t)
	ctx := context.Background()
	userID, id := uuid.NewV4(), uuid.NewV4()
	created := time.Now().UTC().Truncate(time.Microsecond)
	page := models.NotificationPage{
		Items:       []models.Notification{{ID: id, Type: "invite_accepted", ActorLogin: "liza", NoteID: uuid.NewV4(), NoteTitle: "Заметка", NoteAvailable: true, CreatedAt: created}},
		UnreadCount: 1,
		NextCursor:  "next",
	}

	uc.EXPECT().GetNotifications(gomock.Any(), userID, int64(10), "c").Return(page, nil)
	got, err := c.GetNotifications(ctx, userID, 10, "c")
	require.NoError(t, err)
	assert.Equal(t, page, got)

	uc.EXPECT().GetNotifications(gomock.Any(), userID, int64(10), "bad").Return(models.NotificationPage{}, models.ErrValidation)
	_, err = c.GetNotifications(ctx, userID, 10, "bad")
	assert.ErrorIs(t, err, models.ErrValidation)

	uc.EXPECT().ReadNotification(gomock.Any(), userID, id).Return(models.ErrNotificationNotFound)
	assert.ErrorIs(t, c.ReadNotification(ctx, userID, id), models.ErrNotificationNotFound)
}

func TestClientApplyOperations(t *testing.T) {
	c, uc := newClient(t)
	ctx := context.Background()
	userID, noteID, blockID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	req := notes.ApplyOperationsRequest{
		BaseVersion: 1,
		RequestID:   uuid.NewV4(),
		Operations:  []notes.NoteOperation{{Type: "update_block", BlockID: blockID, Content: []byte(`{"text":"a"}`)}},
	}

	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).
		Return(models.NoteOperationResult{Version: 2, OrderVersion: 1, AppliedBlockIDs: []uuid.UUID{blockID}}, nil)
	result, err := c.ApplyOperations(ctx, userID, noteID, req)
	require.NoError(t, err)
	assert.Equal(t, models.NoteOperationResult{Version: 2, OrderVersion: 1, AppliedBlockIDs: []uuid.UUID{blockID}}, result)

	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).
		Return(models.NoteOperationResult{}, &models.NoteOperationConflict{Code: "version_conflict", CurrentVersion: 4, ConflictingBlockIDs: []uuid.UUID{blockID}})
	_, err = c.ApplyOperations(ctx, userID, noteID, req)
	var conflict *models.NoteOperationConflict
	require.ErrorAs(t, err, &conflict)
	assert.Equal(t, int64(4), conflict.CurrentVersion)
	assert.Equal(t, []uuid.UUID{blockID}, conflict.ConflictingBlockIDs)

	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).Return(models.NoteOperationResult{}, models.ErrForbidden)
	_, err = c.ApplyOperations(ctx, userID, noteID, req)
	assert.ErrorIs(t, err, models.ErrForbidden)
}

func TestClientUpdatesAndChecklist(t *testing.T) {
	c, uc := newClient(t)
	ctx := context.Background()
	userID, noteID, blockID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	updatedAt := time.Now().UTC().Truncate(time.Microsecond)

	uc.EXPECT().GetNoteUpdates(gomock.Any(), noteID, gomock.Not(gomock.Nil())).
		Return(updatedAt, []models.Block{{ID: blockID, Content: []byte(`{"text":"a"}`)}}, nil)
	gotTime, blocks, err := c.GetNoteUpdates(ctx, noteID, &updatedAt)
	require.NoError(t, err)
	assert.Equal(t, updatedAt, gotTime)
	require.Len(t, blocks, 1)
	assert.Equal(t, blockID, blocks[0].ID)

	uc.EXPECT().GetNoteUpdates(gomock.Any(), noteID, gomock.Nil()).Return(time.Time{}, nil, models.ErrNoteNotFound)
	_, _, err = c.GetNoteUpdates(ctx, noteID, nil)
	assert.ErrorIs(t, err, models.ErrNoteNotFound)

	uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, blockID, true).Return(nil)
	require.NoError(t, c.SetChecklistItem(ctx, userID, noteID, blockID, true))

	uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, blockID, false).Return(models.ErrForbidden)
	assert.ErrorIs(t, c.SetChecklistItem(ctx, userID, noteID, blockID, false), models.ErrForbidden)
}
