package delivery

import (
	"context"
	"errors"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/delivery/http/api"
	"bnn/internal/pkg/utils/ctxutil"
)

func (h *Handler) ListNotifications(ctx context.Context, req api.ListNotificationsRequestObject) (api.ListNotificationsResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.ListNotifications401Response{}, nil
	}
	limit := int64(20)
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	cursor := ""
	if req.Params.Cursor != nil {
		cursor = *req.Params.Cursor
	}
	page, err := h.uc.GetNotifications(ctx, userID, limit, cursor)
	if errors.Is(err, models.ErrValidation) {
		return api.ListNotifications400Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	result := api.NotificationPage{Items: make([]api.Notification, 0, len(page.Items)), UnreadCount: page.UnreadCount}
	if page.NextCursor != "" {
		result.NextCursor = &page.NextCursor
	}
	for _, item := range page.Items {
		result.Items = append(result.Items, api.Notification{Id: item.ID, Type: api.NotificationType(item.Type), Actor: api.NotificationActor{Login: item.ActorLogin}, NoteId: item.NoteID, NoteTitle: item.NoteTitle, NoteAvailable: item.NoteAvailable, CreatedAt: item.CreatedAt, ReadAt: item.ReadAt})
	}
	return api.ListNotifications200JSONResponse(result), nil
}

func (h *Handler) ReadNotification(ctx context.Context, req api.ReadNotificationRequestObject) (api.ReadNotificationResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.ReadNotification401Response{}, nil
	}
	err := h.uc.ReadNotification(ctx, userID, req.Id)
	if errors.Is(err, models.ErrNotificationNotFound) {
		return api.ReadNotification404Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.ReadNotification204Response{}, nil
}

func (h *Handler) DeleteNotification(ctx context.Context, req api.DeleteNotificationRequestObject) (api.DeleteNotificationResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.DeleteNotification401Response{}, nil
	}
	err := h.uc.DeleteNotification(ctx, userID, req.Id)
	if errors.Is(err, models.ErrNotificationNotFound) {
		return api.DeleteNotification404Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.DeleteNotification204Response{}, nil
}
