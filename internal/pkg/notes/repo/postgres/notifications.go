package postgres

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/binary"

	"bnn/internal/models"
	"bnn/internal/pkg/database"

	uuid "github.com/satori/go.uuid"
)

//go:embed queries/read_notifications.sql
var readNotificationsQuery string

//go:embed queries/count_unread_notifications.sql
var countUnreadNotificationsQuery string

//go:embed queries/mark_notification_read.sql
var markNotificationReadQuery string

//go:embed queries/delete_notification.sql
var deleteNotificationQuery string

func (r *Repo) ReadNotifications(ctx context.Context, userID uuid.UUID, limit, before int64) (models.NotificationPage, error) {
	result := models.NotificationPage{Items: []models.Notification{}}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer rollbackNoteTx(ctx, tx)
	if _, err := tx.Exec(ctx, setSnapshotTransactionQuery); err != nil {
		return result, err
	}
	rows, err := tx.Query(ctx, readNotificationsQuery, userID, before, limit+1)
	if err != nil {
		return result, err
	}
	var sequences []int64
	for rows.Next() {
		var item models.Notification
		var sequence int64
		if err := rows.Scan(&item.ID, &sequence, &item.Type, &item.ActorLogin, &item.NoteID, &item.NoteTitle, &item.CreatedAt, &item.ReadAt, &item.NoteAvailable); err != nil {
			rows.Close()
			return result, err
		}
		result.Items = append(result.Items, item)
		sequences = append(sequences, sequence)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return result, err
	}
	if int64(len(result.Items)) > limit {
		result.Items = result.Items[:limit]
		var raw [8]byte
		binary.BigEndian.PutUint64(raw[:], uint64(sequences[limit-1]))
		result.NextCursor = base64.RawURLEncoding.EncodeToString(raw[:])
	}
	if err := tx.QueryRow(ctx, countUnreadNotificationsQuery, userID).Scan(&result.UnreadCount); err != nil {
		return result, err
	}
	if err := tx.Commit(ctx); err != nil {
		return result, err
	}
	return result, nil
}

func (r *Repo) MarkNotificationRead(ctx context.Context, userID, notificationID uuid.UUID) error {
	return r.updateNotification(ctx, userID, notificationID, markNotificationReadQuery)
}

func (r *Repo) DeleteNotification(ctx context.Context, userID, notificationID uuid.UUID) error {
	return r.updateNotification(ctx, userID, notificationID, deleteNotificationQuery)
}

func (r *Repo) updateNotification(ctx context.Context, userID, notificationID uuid.UUID, query string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer rollbackNoteTx(ctx, tx)
	if err := database.LockNotifications(ctx, tx, []uuid.UUID{userID}); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, query, notificationID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return models.ErrNotificationNotFound
	}
	return tx.Commit(ctx)
}
