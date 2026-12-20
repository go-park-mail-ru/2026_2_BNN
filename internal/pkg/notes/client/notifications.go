package client

import (
	"context"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"
	"bnn/internal/pkg/utils/grpcerr"

	uuid "github.com/satori/go.uuid"
)

func (c *Client) GetNotifications(ctx context.Context, userID uuid.UUID, limit int64, cursor string) (models.NotificationPage, error) {
	result := models.NotificationPage{Items: []models.Notification{}}
	page, err := c.client.GetNotifications(ctx, &gen.GetNotificationsRequest{UserId: userID.String(), Limit: limit, Cursor: cursor})
	if err != nil {
		return result, grpcerr.FromStatus(err)
	}
	result.UnreadCount = page.GetUnreadCount()
	result.NextCursor = page.GetNextCursor()
	for _, item := range page.GetItems() {
		id, err := grpcconv.ParseUUID(item.GetId())
		if err != nil {
			return result, err
		}
		noteID, err := grpcconv.ParseUUID(item.GetNoteId())
		if err != nil {
			return result, err
		}
		result.Items = append(result.Items, models.Notification{ID: id, Type: item.GetType(), ActorLogin: item.GetActorLogin(), NoteID: noteID, NoteTitle: item.GetNoteTitle(), NoteAvailable: item.GetNoteAvailable(), CreatedAt: grpcconv.TimeFromProto(item.GetCreatedAt()), ReadAt: grpcconv.OptionalTimeFromProto(item.GetReadAt())})
	}
	return result, nil
}

func (c *Client) ReadNotification(ctx context.Context, userID, id uuid.UUID) error {
	_, err := c.client.ReadNotification(ctx, &gen.ReadNotificationRequest{UserId: userID.String(), NotificationId: id.String()})
	return grpcerr.FromStatus(err)
}

func (c *Client) DeleteNotification(ctx context.Context, userID, id uuid.UUID) error {
	_, err := c.client.DeleteNotification(ctx, &gen.DeleteNotificationRequest{UserId: userID.String(), NotificationId: id.String()})
	return grpcerr.FromStatus(err)
}
