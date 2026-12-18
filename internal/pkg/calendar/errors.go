package calendar

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	codeInvalidTimeZone          = "invalid_time_zone"
	codeReminderOutsideDate      = "reminder_outside_event_date"
	codeInvalidUserID            = "invalid_user_id"
	codeInvalidNoteID            = "invalid_note_id"
	codeInvalidDateRange         = "invalid_date_range"
	codeInvalidScheduledAt       = "invalid_scheduled_at"
	codeInvalidReminderOffset    = "invalid_reminder_offset"
	codeReminderInPast           = "reminder_in_past"
	codeNoteNotFound             = "note_not_found"
	codeScheduleNotFound         = "schedule_not_found"
	codeCalendarInternal         = "calendar_internal_error"
	codeCalendarUnavailable      = "calendar_unavailable"
	codeCalendarTimeout          = "calendar_timeout"
	codeBodyTooLarge             = "body_too_large"
	codeInvalidBody              = "invalid_body"
	codePushDisabled             = "push_disabled"
	codeInvalidPushEndpoint      = "invalid_push_endpoint"
	codeInvalidPushKeys          = "invalid_push_keys"
	codePushSubscriptionConflict = "push_subscription_conflict"
)

func calendarError(ctx context.Context, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return status.Error(codes.NotFound, codeNoteNotFound)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return status.FromContextError(err).Err()
	}
	slog.ErrorContext(ctx, "Calendar operation failed", "error", err)
	return status.Error(codes.Internal, codeCalendarInternal)
}
