package calendar

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"bnn/internal/pkg/calendar/repo/postgres"
	"bnn/internal/pkg/database"

	"github.com/jackc/pgx/v5"
	uuid "github.com/satori/go.uuid"
)

const (
	reminderCheckInterval = 5 * time.Second
	reminderBatchSize     = 100
	reminderTimeout       = 10 * time.Second
	pushJobLifetime       = 10 * time.Minute
)

func (s *Service) RunReminders(ctx context.Context) {
	ticker := time.NewTicker(reminderCheckInterval)
	defer ticker.Stop()

	slog.InfoContext(ctx, "Calendar reminder worker started")
	for ctx.Err() == nil {
		s.processReminders(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) processReminders(ctx context.Context) {
	for range reminderBatchSize {
		if ctx.Err() != nil {
			return
		}

		processed, err := s.processNextReminder(ctx)
		if err != nil {
			if ctx.Err() == nil {
				slog.ErrorContext(ctx, "Failed to process calendar reminder", "error", err)
			}
			return
		}
		if !processed {
			return
		}
	}
}

func (s *Service) processNextReminder(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, reminderTimeout)
	defer cancel()

	tx, err := s.repo.Begin(ctx, pgx.TxOptions{})
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	reminder, err := postgres.ClaimReminder(ctx, tx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	if err := database.LockNotifications(ctx, tx, []uuid.UUID{reminder.UserID}); err != nil {
		return false, err
	}
	notificationID, err := postgres.CreateReminderNotification(ctx, tx, reminder)
	if err != nil {
		return false, err
	}

	if s.PushEnabled() {
		expiresAt := reminder.RemindAt.Add(pushJobLifetime)
		if err := postgres.EnqueuePush(ctx, tx, reminder, notificationID, expiresAt); err != nil {
			return false, err
		}
	}
	if err := postgres.MarkReminderCreated(ctx, tx, reminder.ReminderID); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}
