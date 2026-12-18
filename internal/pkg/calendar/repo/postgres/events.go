package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	uuid "github.com/satori/go.uuid"
)

type Repo struct {
	db *pgxpool.Pool
}

func NewRepo(db *pgxpool.Pool) *Repo {
	return &Repo{db: db}
}

type Event struct {
	NoteID      string
	NoteTitle   string
	NoteIcon    string
	ScheduledAt time.Time
	Offset      *int32
	RemindAt    *time.Time
	RemindedAt  *time.Time
}

type Reminder struct {
	ID        string
	CreatedAt time.Time
	ReadAt    *time.Time
}

func (r *Repo) Begin(ctx context.Context, options pgx.TxOptions) (pgx.Tx, error) {
	return r.db.BeginTx(ctx, options)
}

func (r *Repo) ListEvents(ctx context.Context, userID uuid.UUID, from, to time.Time) ([]*Event, error) {
	rows, err := r.db.Query(ctx, listEventsQuery, userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]*Event, 0)
	for rows.Next() {
		event, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func ReadEvent(ctx context.Context, tx pgx.Tx, userID, noteID uuid.UUID) (*Event, error) {
	return scanEvent(tx.QueryRow(ctx, readEventQuery, userID, noteID))
}

func LockNote(ctx context.Context, tx pgx.Tx, userID, noteID uuid.UUID) error {
	var id uuid.UUID
	return tx.QueryRow(ctx, lockNoteQuery, userID, noteID).Scan(&id)
}

func IsFuture(ctx context.Context, tx pgx.Tx, at time.Time) (bool, error) {
	var future bool
	err := tx.QueryRow(ctx, isFutureQuery, at).Scan(&future)
	return future, err
}

func SaveEvent(ctx context.Context, tx pgx.Tx, userID, noteID uuid.UUID, scheduledAt time.Time, offset *int32, remindAt *time.Time) error {
	_, err := tx.Exec(ctx, saveEventQuery, userID, noteID, scheduledAt, offset, remindAt)
	return err
}

func (r *Repo) DeleteEvent(ctx context.Context, userID, noteID uuid.UUID) error {
	_, err := r.db.Exec(ctx, deleteEventQuery, userID, noteID)
	return err
}

func ReadReminderHistory(ctx context.Context, tx pgx.Tx, userID, noteID uuid.UUID, limit int) ([]Reminder, error) {
	rows, err := tx.Query(ctx, readReminderHistoryQuery, userID, noteID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	reminders := make([]Reminder, 0)
	for rows.Next() {
		var reminder Reminder
		if err := rows.Scan(&reminder.ID, &reminder.CreatedAt, &reminder.ReadAt); err != nil {
			return nil, err
		}
		reminders = append(reminders, reminder)
	}
	return reminders, rows.Err()
}

func scanEvent(row pgx.Row) (*Event, error) {
	var event Event
	var scheduledAt *time.Time
	err := row.Scan(&event.NoteID, &event.NoteTitle, &event.NoteIcon, &scheduledAt,
		&event.Offset, &event.RemindAt, &event.RemindedAt)
	if err != nil || scheduledAt == nil {
		return nil, err
	}

	event.ScheduledAt = *scheduledAt
	return &event, nil
}
