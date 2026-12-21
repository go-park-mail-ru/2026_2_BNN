package database

import (
	"context"
	_ "embed"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	uuid "github.com/satori/go.uuid"
)

const DefaultMergeWindow = 5 * time.Minute

//go:embed queries/read_note_recipients.sql
var readNoteRecipientsQuery string

//go:embed queries/read_notification_lock_keys.sql
var readNotificationLockKeysQuery string

//go:embed queries/advisory_xact_lock.sql
var advisoryXactLockQuery string

//go:embed queries/read_user_login.sql
var readUserLoginQuery string

//go:embed queries/read_last_notification.sql
var readLastNotificationQuery string

//go:embed queries/read_notification_note.sql
var readNotificationNoteQuery string

//go:embed queries/merge_notification.sql
var mergeNotificationQuery string

//go:embed queries/create_notification.sql
var createNotificationQuery string

type NoteEvent struct {
	NoteID     uuid.UUID
	Title      string
	Kind       string
	Recipients []uuid.UUID
}

func CaptureNoteEvents(ctx context.Context, tx pgx.Tx, ids []uuid.UUID, actor uuid.UUID, kind string) ([]NoteEvent, error) {
	rows, err := tx.Query(ctx, readNoteRecipientsQuery, ids, actor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []NoteEvent
	for rows.Next() {
		var noteID, userID uuid.UUID
		var title string
		if err := rows.Scan(&noteID, &title, &userID); err != nil {
			return nil, err
		}
		if len(events) == 0 || events[len(events)-1].NoteID != noteID {
			events = append(events, NoteEvent{NoteID: noteID, Title: title, Kind: kind})
		}
		last := &events[len(events)-1]
		last.Recipients = append(last.Recipients, userID)
	}
	return events, rows.Err()
}

func LockNotifications(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, readNotificationLockKeysQuery, ids)
	if err != nil {
		return err
	}
	var keys []int64
	for rows.Next() {
		var key int64
		if err := rows.Scan(&key); err != nil {
			rows.Close()
			return err
		}
		keys = append(keys, key)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, key := range keys {
		if _, err := tx.Exec(ctx, advisoryXactLockQuery, key); err != nil {
			return err
		}
	}
	return nil
}

func RecordNoteEvents(ctx context.Context, tx pgx.Tx, actor uuid.UUID, events []NoteEvent, mergeWindow time.Duration) error {
	var ids []uuid.UUID
	for _, event := range events {
		ids = append(ids, event.Recipients...)
	}
	if len(ids) == 0 {
		return nil
	}
	if err := LockNotifications(ctx, tx, ids); err != nil {
		return err
	}
	var login string
	if err := tx.QueryRow(ctx, readUserLoginQuery, actor).Scan(&login); err != nil {
		return err
	}
	for _, event := range events {
		for _, recipient := range event.Recipients {
			var previousID uuid.UUID
			var kind string
			var sameActor, withinWindow bool
			var readAt *time.Time
			err := tx.QueryRow(ctx, readLastNotificationQuery, recipient, actor, mergeWindow).
				Scan(&previousID, &kind, &sameActor, &readAt, &withinWindow)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			merge := false
			if err == nil && event.Kind == "note_edited" && kind == "note_edited" && sameActor && readAt == nil && withinWindow {
				var previousNote uuid.UUID
				if err := tx.QueryRow(ctx, readNotificationNoteQuery, previousID).Scan(&previousNote); err != nil {
					return err
				}
				merge = previousNote == event.NoteID
			}
			if merge {
				_, err = tx.Exec(ctx, mergeNotificationQuery, previousID, event.Title, login)
			} else {
				_, err = tx.Exec(ctx, createNotificationQuery, recipient, event.Kind, actor, login, event.NoteID, event.Title)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func RecordNoteEdit(ctx context.Context, tx pgx.Tx, noteID, actor uuid.UUID, mergeWindow time.Duration) error {
	events, err := CaptureNoteEvents(ctx, tx, []uuid.UUID{noteID}, actor, "note_edited")
	if err != nil {
		return err
	}
	return RecordNoteEvents(ctx, tx, actor, events, mergeWindow)
}
