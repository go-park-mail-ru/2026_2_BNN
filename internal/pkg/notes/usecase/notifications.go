package usecase

import (
	"context"
	"encoding/base64"
	"encoding/binary"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
)

func (u *Usecase) GetNotifications(ctx context.Context, userID uuid.UUID, limit int64, cursor string) (models.NotificationPage, error) {
	if limit < 1 || limit > 100 {
		return models.NotificationPage{}, models.ErrValidation
	}
	var before int64
	if cursor != "" {
		if len(cursor) != 11 {
			return models.NotificationPage{}, models.ErrValidation
		}
		raw, err := base64.RawURLEncoding.Strict().DecodeString(cursor)
		if err != nil || len(raw) != 8 {
			return models.NotificationPage{}, models.ErrValidation
		}
		before = int64(binary.BigEndian.Uint64(raw))
		if before <= 0 {
			return models.NotificationPage{}, models.ErrValidation
		}
	}
	return u.repo.ReadNotifications(ctx, userID, limit, before)
}

func (u *Usecase) ReadNotification(ctx context.Context, userID, notificationID uuid.UUID) error {
	return u.repo.MarkNotificationRead(ctx, userID, notificationID)
}

func (u *Usecase) DeleteNotification(ctx context.Context, userID, notificationID uuid.UUID) error {
	return u.repo.DeleteNotification(ctx, userID, notificationID)
}
