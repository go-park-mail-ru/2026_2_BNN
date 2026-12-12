package grpc

import (
	"context"
	"errors"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/notes/delivery/grpc/gen"
	"bnn/internal/pkg/notes/mocks"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestHeaders(t *testing.T) {
	ctx := context.Background()
	userID, noteID := uuid.NewV4(), uuid.NewV4()
	note := models.Note{ID: noteID, CreatedBy: userID, Header: "/headers/a.png"}

	uc := mocks.NewMockUsecase(gomock.NewController(t))
	h := NewHandler(uc)

	uc.EXPECT().UpdateHeader(gomock.Any(), userID, noteID, []byte("img"), "image/png").Return(note, nil)
	resp, err := h.UpdateHeader(ctx, &gen.UpdateHeaderRequest{UserId: userID.String(), NoteId: noteID.String(), Data: []byte("img"), ContentType: "image/png"})
	require.NoError(t, err)
	assert.Equal(t, "/headers/a.png", resp.GetHeader())

	uc.EXPECT().UpdateHeader(gomock.Any(), userID, noteID, gomock.Any(), gomock.Any()).Return(models.Note{}, models.ErrUnsupportedFileType)
	_, err = h.UpdateHeader(ctx, &gen.UpdateHeaderRequest{UserId: userID.String(), NoteId: noteID.String()})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = h.UpdateHeader(ctx, &gen.UpdateHeaderRequest{UserId: "bad", NoteId: noteID.String()})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = h.UpdateHeader(ctx, &gen.UpdateHeaderRequest{UserId: userID.String(), NoteId: "bad"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	presetReq := &gen.SetHeaderPresetRequest{UserId: userID.String(), NoteId: noteID.String(), PresetId: "lagoon", Color: "#73B0FFFF"}
	uc.EXPECT().SetHeaderPreset(gomock.Any(), userID, noteID, "lagoon", "#73B0FFFF").
		Return(models.Note{ID: noteID, CreatedBy: userID, CoverPreset: "lagoon", CoverColor: "#73B0FFFF"}, nil)
	resp, err = h.SetHeaderPreset(ctx, presetReq)
	require.NoError(t, err)
	assert.Equal(t, "lagoon", resp.GetCoverPreset())
	assert.Equal(t, "#73B0FFFF", resp.GetCoverColor())

	uc.EXPECT().SetHeaderPreset(gomock.Any(), userID, noteID, "lagoon", "#73B0FFFF").Return(models.Note{}, models.ErrValidation)
	_, err = h.SetHeaderPreset(ctx, presetReq)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = h.SetHeaderPreset(ctx, &gen.SetHeaderPresetRequest{UserId: "bad", NoteId: noteID.String()})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = h.SetHeaderPreset(ctx, &gen.SetHeaderPresetRequest{UserId: userID.String(), NoteId: "bad"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	uc.EXPECT().DeleteHeader(gomock.Any(), userID, noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
	resp, err = h.DeleteHeader(ctx, &gen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()})
	require.NoError(t, err)
	assert.Empty(t, resp.GetHeader())

	uc.EXPECT().DeleteHeader(gomock.Any(), userID, noteID).Return(models.Note{}, models.ErrForbidden)
	_, err = h.DeleteHeader(ctx, &gen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	_, err = h.DeleteHeader(ctx, &gen.NoteRequest{UserId: "bad"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestInviteLinks(t *testing.T) {
	ctx := context.Background()
	userID, noteID := uuid.NewV4(), uuid.NewV4()
	in := &gen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()}
	link := &models.NoteInviteLink{URL: "https://example.test/invite/x", Role: "editor", ExpiresAt: time.Now().UTC()}

	uc := mocks.NewMockUsecase(gomock.NewController(t))
	h := NewHandler(uc)

	uc.EXPECT().GetInviteLink(gomock.Any(), userID, noteID).Return(link, nil)
	resp, err := h.GetInviteLink(ctx, in)
	require.NoError(t, err)
	assert.Equal(t, link.URL, resp.GetInvite().GetUrl())

	uc.EXPECT().GetInviteLink(gomock.Any(), userID, noteID).Return(nil, nil)
	resp, err = h.GetInviteLink(ctx, in)
	require.NoError(t, err)
	assert.Nil(t, resp.GetInvite())

	uc.EXPECT().GetInviteLink(gomock.Any(), userID, noteID).Return(nil, models.ErrForbidden)
	_, err = h.GetInviteLink(ctx, in)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	uc.EXPECT().RotateInviteLink(gomock.Any(), userID, noteID).Return(link, nil)
	resp, err = h.RotateInviteLink(ctx, in)
	require.NoError(t, err)
	assert.Equal(t, "editor", resp.GetInvite().GetRole())

	uc.EXPECT().RotateInviteLink(gomock.Any(), userID, noteID).Return(nil, models.ErrNoteNotFound)
	_, err = h.RotateInviteLink(ctx, in)
	assert.Equal(t, codes.NotFound, status.Code(err))

	uc.EXPECT().RevokeInviteLink(gomock.Any(), userID, noteID).Return(nil)
	_, err = h.RevokeInviteLink(ctx, in)
	require.NoError(t, err)

	uc.EXPECT().RevokeInviteLink(gomock.Any(), userID, noteID).Return(models.ErrForbidden)
	_, err = h.RevokeInviteLink(ctx, in)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	bad := &gen.NoteRequest{UserId: "bad"}
	_, err = h.GetInviteLink(ctx, bad)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = h.RotateInviteLink(ctx, bad)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = h.RevokeInviteLink(ctx, bad)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestAcceptNoteInvite(t *testing.T) {
	ctx := context.Background()
	userID, noteID := uuid.NewV4(), uuid.NewV4()

	uc := mocks.NewMockUsecase(gomock.NewController(t))
	h := NewHandler(uc)

	uc.EXPECT().AcceptNoteInvite(gomock.Any(), userID, "token").Return(models.NoteInviteAcceptance{NoteID: noteID, Role: "viewer"}, nil)
	resp, err := h.AcceptNoteInvite(ctx, &gen.AcceptNoteInviteRequest{UserId: userID.String(), Token: "token"})
	require.NoError(t, err)
	assert.Equal(t, noteID.String(), resp.GetNoteId())
	assert.Equal(t, "viewer", resp.GetRole())

	uc.EXPECT().AcceptNoteInvite(gomock.Any(), userID, "old").Return(models.NoteInviteAcceptance{}, models.ErrNoteInviteGone)
	_, err = h.AcceptNoteInvite(ctx, &gen.AcceptNoteInviteRequest{UserId: userID.String(), Token: "old"})
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))

	_, err = h.AcceptNoteInvite(ctx, &gen.AcceptNoteInviteRequest{UserId: "bad"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestNotifications(t *testing.T) {
	ctx := context.Background()
	userID, id := uuid.NewV4(), uuid.NewV4()
	readAt := time.Now().UTC()
	page := models.NotificationPage{
		Items:       []models.Notification{{ID: id, Type: "invite_accepted", ActorLogin: "liza", NoteID: uuid.NewV4(), CreatedAt: time.Now().UTC(), ReadAt: &readAt}},
		UnreadCount: 3,
		NextCursor:  "next",
	}

	uc := mocks.NewMockUsecase(gomock.NewController(t))
	h := NewHandler(uc)

	uc.EXPECT().GetNotifications(gomock.Any(), userID, int64(10), "c").Return(page, nil)
	resp, err := h.GetNotifications(ctx, &gen.GetNotificationsRequest{UserId: userID.String(), Limit: 10, Cursor: "c"})
	require.NoError(t, err)
	require.Len(t, resp.GetItems(), 1)
	assert.Equal(t, id.String(), resp.GetItems()[0].GetId())
	assert.Equal(t, int64(3), resp.GetUnreadCount())
	assert.Equal(t, "next", resp.GetNextCursor())

	uc.EXPECT().GetNotifications(gomock.Any(), userID, int64(0), "bad").Return(models.NotificationPage{}, models.ErrValidation)
	_, err = h.GetNotifications(ctx, &gen.GetNotificationsRequest{UserId: userID.String(), Cursor: "bad"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = h.GetNotifications(ctx, &gen.GetNotificationsRequest{UserId: "bad"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	uc.EXPECT().ReadNotification(gomock.Any(), userID, id).Return(nil)
	_, err = h.ReadNotification(ctx, &gen.ReadNotificationRequest{UserId: userID.String(), NotificationId: id.String()})
	require.NoError(t, err)

	uc.EXPECT().ReadNotification(gomock.Any(), userID, id).Return(models.ErrNotificationNotFound)
	_, err = h.ReadNotification(ctx, &gen.ReadNotificationRequest{UserId: userID.String(), NotificationId: id.String()})
	assert.Equal(t, codes.NotFound, status.Code(err))

	_, err = h.ReadNotification(ctx, &gen.ReadNotificationRequest{UserId: "bad"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = h.ReadNotification(ctx, &gen.ReadNotificationRequest{UserId: userID.String(), NotificationId: "bad"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestApplyOperations(t *testing.T) {
	ctx := context.Background()
	userID, noteID, requestID, blockID, afterID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	after := afterID.String()
	in := &gen.ApplyOperationsRequest{
		UserId: userID.String(), NoteId: noteID.String(), RequestId: requestID.String(), BaseVersion: 2,
		Operations: []*gen.BlockOperation{{Type: "insert_block", BlockId: blockID.String(), Content: []byte(`{"text":"a"}`), AfterBlockId: &after}},
	}

	uc := mocks.NewMockUsecase(gomock.NewController(t))
	h := NewHandler(uc)

	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _ uuid.UUID, req notes.ApplyOperationsRequest) (models.NoteOperationResult, error) {
			require.Len(t, req.Operations, 1)
			assert.Equal(t, requestID, req.RequestID)
			assert.Equal(t, blockID, req.Operations[0].BlockID)
			assert.Equal(t, afterID, *req.Operations[0].AfterBlockID)
			return models.NoteOperationResult{Version: 3, OrderVersion: 2, AppliedBlockIDs: []uuid.UUID{blockID}}, nil
		})
	resp, err := h.ApplyOperations(ctx, in)
	require.NoError(t, err)
	assert.Equal(t, int64(3), resp.GetResult().GetVersion())
	assert.Equal(t, []string{blockID.String()}, resp.GetResult().GetAppliedBlockIds())

	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).
		Return(models.NoteOperationResult{}, &models.NoteOperationConflict{Code: "version_conflict", CurrentVersion: 5, ConflictingBlockIDs: []uuid.UUID{blockID}})
	resp, err = h.ApplyOperations(ctx, in)
	require.NoError(t, err)
	assert.Equal(t, "version_conflict", resp.GetConflict().GetCode())
	assert.Equal(t, []string{blockID.String()}, resp.GetConflict().GetConflictingBlockIds())

	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).Return(models.NoteOperationResult{}, models.ErrForbidden)
	_, err = h.ApplyOperations(ctx, in)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	bad := "bad"
	for _, req := range []*gen.ApplyOperationsRequest{
		{UserId: "bad"},
		{UserId: userID.String(), NoteId: "bad"},
		{UserId: userID.String(), NoteId: noteID.String(), RequestId: "bad"},
		{UserId: userID.String(), NoteId: noteID.String(), RequestId: requestID.String(), Operations: []*gen.BlockOperation{{BlockId: "bad"}}},
		{UserId: userID.String(), NoteId: noteID.String(), RequestId: requestID.String(), Operations: []*gen.BlockOperation{{BlockId: blockID.String(), AfterBlockId: &bad}}},
	} {
		_, err = h.ApplyOperations(ctx, req)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	}
}

func TestCollaboratorsUpdatesAndChecklist(t *testing.T) {
	ctx := context.Background()
	userID, noteID, blockID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	updatedAt := time.Now().UTC().Truncate(time.Microsecond)
	errDB := errors.New("db is down")

	uc := mocks.NewMockUsecase(gomock.NewController(t))
	h := NewHandler(uc)

	uc.EXPECT().GetCollaborators(gomock.Any(), userID, noteID).Return([]models.Collaborator{{UserID: uuid.NewV4(), Login: "liza", Role: "editor"}}, nil)
	collaborators, err := h.GetCollaborators(ctx, &gen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()})
	require.NoError(t, err)
	require.Len(t, collaborators.GetCollaborators(), 1)

	uc.EXPECT().GetCollaborators(gomock.Any(), userID, noteID).Return(nil, models.ErrForbidden)
	_, err = h.GetCollaborators(ctx, &gen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
	_, err = h.GetCollaborators(ctx, &gen.NoteRequest{UserId: "bad"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = h.GetCollaborators(ctx, &gen.NoteRequest{UserId: userID.String(), NoteId: "bad"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	uc.EXPECT().GetNoteUpdates(gomock.Any(), noteID, gomock.Not(gomock.Nil())).Return(updatedAt, []models.Block{{ID: blockID}}, nil)
	updates, err := h.GetNoteUpdates(ctx, &gen.GetNoteUpdatesRequest{NoteId: noteID.String(), Since: timestamppb.New(updatedAt)})
	require.NoError(t, err)
	assert.Equal(t, updatedAt, updates.GetUpdatedAt().AsTime())
	require.Len(t, updates.GetBlocks(), 1)

	uc.EXPECT().GetNoteUpdates(gomock.Any(), noteID, gomock.Nil()).Return(time.Time{}, nil, errDB)
	_, err = h.GetNoteUpdates(ctx, &gen.GetNoteUpdatesRequest{NoteId: noteID.String()})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = h.GetNoteUpdates(ctx, &gen.GetNoteUpdatesRequest{NoteId: "bad"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	checklist := &gen.SetChecklistItemRequest{UserId: userID.String(), NoteId: noteID.String(), BlockId: blockID.String(), Checked: true}
	uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, blockID, true).Return(nil)
	_, err = h.SetChecklistItem(ctx, checklist)
	require.NoError(t, err)

	uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, blockID, true).Return(models.ErrBlockNotFound)
	_, err = h.SetChecklistItem(ctx, checklist)
	assert.Equal(t, codes.NotFound, status.Code(err))

	for _, req := range []*gen.SetChecklistItemRequest{
		{UserId: "bad"},
		{UserId: userID.String(), NoteId: "bad"},
		{UserId: userID.String(), NoteId: noteID.String(), BlockId: "bad"},
	} {
		_, err = h.SetChecklistItem(ctx, req)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	}
}
