package database

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	uuid "github.com/satori/go.uuid"
)

type NoteEvent struct {
	NoteID     uuid.UUID
	Title      string
	Kind       string
	Recipients []uuid.UUID
}

func CaptureNoteEvents(ctx context.Context, tx pgx.Tx, ids []uuid.UUID, actor uuid.UUID, kind string) ([]NoteEvent, error) {
	rows, err := tx.Query(ctx, "SELECT n.id,n.title,p.user_id FROM notes n CROSS JOIN LATERAL (SELECT n.created_by AS user_id UNION SELECT nc.user_id FROM note_collaborators nc WHERE nc.note_id=n.id) p WHERE n.id=ANY($1::uuid[]) AND p.user_id<>$2 ORDER BY n.id,p.user_id", ids, actor)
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
	rows, err := tx.Query(ctx, "SELECT DISTINCT hashtextextended('bnn-notifications:'||id::text,0) AS key FROM unnest($1::uuid[]) ids(id) ORDER BY key", ids)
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
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", key); err != nil {
			return err
		}
	}
	return nil
}

func RecordNoteEvents(ctx context.Context, tx pgx.Tx, actor uuid.UUID, events []NoteEvent) error {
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
	if err := tx.QueryRow(ctx, "SELECT login FROM users WHERE id=$1", actor).Scan(&login); err != nil {
		return err
	}
	for _, event := range events {
		for _, recipient := range event.Recipients {
			var previousID uuid.UUID
			var kind string
			var sameActor, withinWindow bool
			var readAt *time.Time
			err := tx.QueryRow(ctx, "SELECT id,type,actor_id IS NOT DISTINCT FROM $2,read_at,created_at>=clock_timestamp()-interval '5 minutes' FROM note_notifications WHERE user_id=$1 ORDER BY sequence DESC LIMIT 1 FOR UPDATE", recipient, actor).
				Scan(&previousID, &kind, &sameActor, &readAt, &withinWindow)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			merge := false
			if err == nil && event.Kind == "note_edited" && kind == "note_edited" && sameActor && readAt == nil && withinWindow {
				var previousNote uuid.UUID
				if err := tx.QueryRow(ctx, "SELECT note_id FROM note_notifications WHERE id=$1", previousID).Scan(&previousNote); err != nil {
					return err
				}
				merge = previousNote == event.NoteID
			}
			if merge {
				_, err = tx.Exec(ctx, "UPDATE note_notifications SET sequence=nextval(pg_get_serial_sequence('note_notifications','sequence')),note_title=$2,actor_login=$3,created_at=clock_timestamp() WHERE id=$1", previousID, event.Title, login)
			} else {
				_, err = tx.Exec(ctx, "INSERT INTO note_notifications(user_id,type,actor_id,actor_login,note_id,note_title) VALUES($1,$2,$3,$4,$5,$6)", recipient, event.Kind, actor, login, event.NoteID, event.Title)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func RecordNoteEdit(ctx context.Context, tx pgx.Tx, noteID, actor uuid.UUID) error {
	events, err := CaptureNoteEvents(ctx, tx, []uuid.UUID{noteID}, actor, "note_edited")
	if err != nil {
		return err
	}
	return RecordNoteEvents(ctx, tx, actor, events)
}
