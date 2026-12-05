package postgres

import (
	"context"
	"encoding/base64"
	"encoding/binary"

	"bnn/internal/models"
	"bnn/internal/pkg/database"

	uuid "github.com/satori/go.uuid"
)

func (r *Repo) ReadNotifications(ctx context.Context, userID uuid.UUID, limit, before int64) (models.NotificationPage, error) {
	result := models.NotificationPage{Items: []models.Notification{}}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer rollbackNoteTx(ctx, tx)
	if _, err := tx.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY"); err != nil {
		return result, err
	}
	rows, err := tx.Query(ctx, "SELECT f.id,f.sequence,f.type,f.actor_login,f.note_id,f.note_title,f.created_at,f.read_at,EXISTS(SELECT 1 FROM notes n WHERE n.id=f.note_id AND (n.created_by=$1 OR EXISTS(SELECT 1 FROM note_collaborators nc WHERE nc.note_id=n.id AND nc.user_id=$1))) FROM note_notifications f WHERE f.user_id=$1 AND ($2::bigint=0 OR f.sequence<$2) ORDER BY f.sequence DESC LIMIT $3", userID, before, limit+1)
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
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM note_notifications WHERE user_id=$1 AND read_at IS NULL", userID).Scan(&result.UnreadCount); err != nil {
		return result, err
	}
	if err := tx.Commit(ctx); err != nil {
		return result, err
	}
	return result, nil
}

func (r *Repo) MarkNotificationRead(ctx context.Context, userID, notificationID uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer rollbackNoteTx(ctx, tx)
	if err := database.LockNotifications(ctx, tx, []uuid.UUID{userID}); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, "UPDATE note_notifications SET read_at=COALESCE(read_at,clock_timestamp()) WHERE id=$1 AND user_id=$2", notificationID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return models.ErrNotificationNotFound
	}
	return tx.Commit(ctx)
}
