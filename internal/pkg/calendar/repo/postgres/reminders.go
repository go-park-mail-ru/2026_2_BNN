package postgres

import (
	"context"
	"time"

	"bnn/internal/models"

	"github.com/jackc/pgx/v5"
	uuid "github.com/satori/go.uuid"
)

type PendingReminder struct {
	ReminderID uuid.UUID
	UserID     uuid.UUID
	NoteID     uuid.UUID
	NoteTitle  string
	RemindAt   time.Time
}

func ClaimReminder(ctx context.Context, tx pgx.Tx) (PendingReminder, error) {
	var reminder PendingReminder
	err := tx.QueryRow(ctx, claimReminderQuery).Scan(
		&reminder.ReminderID, &reminder.UserID, &reminder.NoteID,
		&reminder.NoteTitle, &reminder.RemindAt,
	)
	return reminder, err
}

func CreateReminderNotification(ctx context.Context, tx pgx.Tx, reminder PendingReminder) (uuid.UUID, error) {
	var notificationID uuid.UUID
	err := tx.QueryRow(ctx, createReminderNotificationQuery, reminder.UserID, models.NotificationTypeReminder,
		reminder.NoteID, reminder.NoteTitle).Scan(&notificationID)
	return notificationID, err
}

func EnqueuePush(
	ctx context.Context,
	tx pgx.Tx,
	reminder PendingReminder,
	notificationID uuid.UUID,
	expiresAt time.Time,
) error {
	_, err := tx.Exec(ctx, enqueuePushQuery, reminder.UserID, reminder.ReminderID, notificationID, expiresAt)
	return err
}

func MarkReminderCreated(ctx context.Context, tx pgx.Tx, reminderID uuid.UUID) error {
	_, err := tx.Exec(ctx, markReminderCreatedQuery, reminderID)
	return err
}
