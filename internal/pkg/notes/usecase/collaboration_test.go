package usecase

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/notes/mocks"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestInviteTokenAndConfiguration(t *testing.T) {
	uc, err := NewUsecaseWithInvites(nil, nil, strings.Repeat("ab", 32), "https://example.test", time.Hour)
	require.NoError(t, err)
	id := uuid.NewV4()
	token := uc.inviteToken(id)
	require.Len(t, token, 66)
	got, err := uc.inviteID(token)
	require.NoError(t, err)
	require.Equal(t, id, got)
	other, err := NewUsecaseWithInvites(nil, nil, strings.Repeat("cd", 32), "https://example.test", time.Hour)
	require.NoError(t, err)
	_, err = other.inviteID(token)
	require.ErrorIs(t, err, models.ErrNoteInviteNotFound)
	for _, invalid := range []string{"", token + "\n", strings.Repeat("!", 66), token[:65]} {
		_, err := uc.inviteID(invalid)
		require.ErrorIs(t, err, models.ErrNoteInviteNotFound)
	}
	_, err = NewUsecaseWithInvites(nil, nil, "short", "https://example.test", time.Hour)
	require.Error(t, err)
	_, err = NewUsecaseWithInvites(nil, nil, strings.Repeat("ab", 32), "https://user:password@example.test", time.Hour)
	require.Error(t, err)
	_, err = NewUsecaseWithInvites(nil, nil, strings.Repeat("ab", 32), "https://example.test", 0)
	require.Error(t, err)
}

func TestRotateInviteLinkUsesTTL(t *testing.T) {
	repo := mocks.NewMockRepo(gomock.NewController(t))
	uc, err := NewUsecaseWithInvites(repo, nil, strings.Repeat("ab", 32), "https://example.test", 3*time.Hour)
	require.NoError(t, err)
	userID, noteID := uuid.NewV4(), uuid.NewV4()
	invite := models.NoteInvite{ID: uuid.NewV4(), NoteID: noteID, Role: "viewer", ExpiresAt: time.Now().Add(3 * time.Hour)}
	repo.EXPECT().RotateInvite(gomock.Any(), userID, noteID, gomock.Any(), 3*time.Hour).Return(invite, nil)

	link, err := uc.RotateInviteLink(context.Background(), userID, noteID)
	require.NoError(t, err)
	require.Equal(t, invite.ExpiresAt, link.ExpiresAt)
}

func TestOperationValidationAndCanonicalBody(t *testing.T) {
	version := int64(1)
	base := func() notes.ApplyOperationsRequest {
		return notes.ApplyOperationsRequest{
			BaseVersion: 1, RequestID: uuid.NewV4(),
			Operations: []notes.NoteOperation{{Type: "update_block", BlockID: uuid.NewV4(), ExpectedBlockVersion: &version, Content: json.RawMessage("{\"b\":9007199254740993,\"a\":\"text\"}")}},
		}
	}
	tests := []struct {
		name   string
		change func(*notes.ApplyOperationsRequest)
	}{
		{"missing version", func(r *notes.ApplyOperationsRequest) { r.BaseVersion = 0 }},
		{"missing request ID", func(r *notes.ApplyOperationsRequest) { r.RequestID = uuid.Nil }},
		{"empty package", func(r *notes.ApplyOperationsRequest) { r.Operations = nil }},
		{"unknown operation", func(r *notes.ApplyOperationsRequest) { r.Operations[0].Type = "unknown" }},
		{"missing block version", func(r *notes.ApplyOperationsRequest) { r.Operations[0].ExpectedBlockVersion = nil }},
		{"array content", func(r *notes.ApplyOperationsRequest) { r.Operations[0].Content = json.RawMessage("[]") }},
		{"null content", func(r *notes.ApplyOperationsRequest) { r.Operations[0].Content = json.RawMessage("null") }},
		{"missing order version", func(r *notes.ApplyOperationsRequest) {
			r.Operations[0].Type = "insert_block"
			r.Operations[0].ExpectedBlockVersion = nil
		}},
		{"self anchor", func(r *notes.ApplyOperationsRequest) {
			id := r.Operations[0].BlockID
			r.Operations[0].AfterBlockID = &id
		}},
		{"oversized block", func(r *notes.ApplyOperationsRequest) {
			r.Operations[0].Content, _ = json.Marshal(map[string]string{"text": strings.Repeat("x", notes.MaxOperationContentBytes)})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockRepo(gomock.NewController(t))
			request := base()
			tt.change(&request)
			_, err := NewUsecase(repo, nil).ApplyOperations(context.Background(), uuid.NewV4(), uuid.NewV4(), request)
			require.ErrorIs(t, err, models.ErrValidation)
		})
	}
	repo := mocks.NewMockRepo(gomock.NewController(t))
	request := base()
	original := string(request.Operations[0].Content)
	repo.EXPECT().ApplyOperations(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, _ uuid.UUID, _ uuid.UUID, normalized notes.ApplyOperationsRequest, hash []byte) (models.NoteOperationResult, error) {
			require.Equal(t, "{\"a\":\"text\",\"b\":9007199254740993}", string(normalized.Operations[0].Content))
			require.Len(t, hash, 32)
			return models.NoteOperationResult{Version: 2}, nil
		})
	result, err := NewUsecase(repo, nil).ApplyOperations(context.Background(), uuid.NewV4(), uuid.NewV4(), request)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Version)
	require.Equal(t, original, string(request.Operations[0].Content))
}

func TestNotificationCursorValidation(t *testing.T) {
	for _, cursor := range []string{"bad", "AAAAAAAAAAA", "__________8", "AAAAAAAAACo\n"} {
		repo := mocks.NewMockRepo(gomock.NewController(t))
		_, err := NewUsecase(repo, nil).GetNotifications(context.Background(), uuid.NewV4(), 20, cursor)
		require.ErrorIs(t, err, models.ErrValidation)
	}
	repo := mocks.NewMockRepo(gomock.NewController(t))
	user := uuid.NewV4()
	repo.EXPECT().ReadNotifications(gomock.Any(), user, int64(20), int64(42)).Return(models.NotificationPage{Items: []models.Notification{}}, nil)
	_, err := NewUsecase(repo, nil).GetNotifications(context.Background(), user, 20, "AAAAAAAAACo")
	require.NoError(t, err)
}
