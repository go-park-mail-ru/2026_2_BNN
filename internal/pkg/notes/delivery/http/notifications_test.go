package delivery

import (
	"context"
	"errors"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/delivery/http/api"
	"bnn/internal/pkg/notes/mocks"
	"bnn/internal/pkg/utils/ctxutil"

	openapi_types "github.com/oapi-codegen/runtime/types"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestListNotifications(t *testing.T) {
	userID := uuid.NewV4()
	item := models.Notification{ID: uuid.NewV4(), Type: "invite_accepted", ActorLogin: "liza", NoteID: uuid.NewV4(), NoteTitle: "Заметка", NoteAvailable: true, CreatedAt: time.Now().UTC()}
	limit := int64(5)
	cursor := "next"

	t.Run("ok with params", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().GetNotifications(gomock.Any(), userID, limit, cursor).
			Return(models.NotificationPage{Items: []models.Notification{item}, UnreadCount: 1, NextCursor: "more"}, nil)

		resp, err := NewHandler(uc).ListNotifications(ctxutil.WithUserID(context.Background(), userID),
			api.ListNotificationsRequestObject{Params: api.ListNotificationsParams{Limit: &limit, Cursor: &cursor}})

		require.NoError(t, err)
		page, ok := resp.(api.ListNotifications200JSONResponse)
		require.True(t, ok)
		require.Len(t, page.Items, 1)
		assert.Equal(t, openapi_types.UUID(item.ID), page.Items[0].Id)
		assert.Equal(t, "liza", page.Items[0].Actor.Login)
		assert.Equal(t, int64(1), page.UnreadCount)
		require.NotNil(t, page.NextCursor)
		assert.Equal(t, "more", *page.NextCursor)
	})

	t.Run("defaults", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().GetNotifications(gomock.Any(), userID, int64(20), "").Return(models.NotificationPage{}, nil)

		resp, err := NewHandler(uc).ListNotifications(ctxutil.WithUserID(context.Background(), userID), api.ListNotificationsRequestObject{})

		require.NoError(t, err)
		page, ok := resp.(api.ListNotifications200JSONResponse)
		require.True(t, ok)
		assert.Empty(t, page.Items)
		assert.Nil(t, page.NextCursor)
	})

	t.Run("bad cursor", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().GetNotifications(gomock.Any(), userID, int64(20), "").Return(models.NotificationPage{}, models.ErrValidation)

		resp, err := NewHandler(uc).ListNotifications(ctxutil.WithUserID(context.Background(), userID), api.ListNotificationsRequestObject{})

		require.NoError(t, err)
		assert.Equal(t, api.ListNotifications400Response{}, resp)
	})
}

func TestReadNotification(t *testing.T) {
	userID := uuid.NewV4()
	id := uuid.NewV4()
	req := api.ReadNotificationRequestObject{Id: openapi_types.UUID(id)}

	tests := []struct {
		name     string
		ucErr    error
		expected api.ReadNotificationResponseObject
	}{
		{name: "ok", expected: api.ReadNotification204Response{}},
		{name: "not found", ucErr: models.ErrNotificationNotFound, expected: api.ReadNotification404Response{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			uc.EXPECT().ReadNotification(gomock.Any(), userID, id).Return(tt.ucErr)

			resp, err := NewHandler(uc).ReadNotification(ctxutil.WithUserID(context.Background(), userID), req)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, resp)
		})
	}
}

func TestNotificationsNoUserAndInternalError(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	h := NewHandler(uc)

	listResp, err := h.ListNotifications(context.Background(), api.ListNotificationsRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.ListNotifications401Response{}, listResp)

	readResp, err := h.ReadNotification(context.Background(), api.ReadNotificationRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.ReadNotification401Response{}, readResp)

	dbErr := errors.New("db is down")
	ctx := ctxutil.WithUserID(context.Background(), uuid.NewV4())
	uc.EXPECT().GetNotifications(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(models.NotificationPage{}, dbErr)
	uc.EXPECT().ReadNotification(gomock.Any(), gomock.Any(), gomock.Any()).Return(dbErr)

	_, err = h.ListNotifications(ctx, api.ListNotificationsRequestObject{})
	assert.ErrorIs(t, err, dbErr)
	_, err = h.ReadNotification(ctx, api.ReadNotificationRequestObject{})
	assert.ErrorIs(t, err, dbErr)
}
