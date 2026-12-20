package aitools

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	calendarGen "bnn/internal/pkg/calendar/gen"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	maxReminders   = 10
	defaultPeriod  = 7 * 24 * time.Hour
	scheduleLayout = "2006-01-02 15:04"

	noSchedule = "У заметки нет даты в календаре"
	noEvents   = "В календаре на эти даты ничего нет"
)

var (
	errInvalidTime      = errors.New("время укажи в формате RFC 3339 со смещением, например 2026-12-24T15:00:00+03:00")
	errTooManyReminders = errors.New("напоминаний может быть не больше " + strconv.Itoa(maxReminders))
	errInvalidSchedule  = errors.New("календарь не принял данные: время — с точностью до минуты, " +
		"напоминания — не в прошлом и в тот же день, что событие, период — до 62 дней, часовой пояс — в формате IANA")
	errScheduleNotFound = errors.New("заметка не найдена или к ней нет доступа, найди нужную через list_notes")
)

type listScheduleArgs struct {
	From string `json:"from" jsonschema:"начало периода в формате RFC 3339 со смещением, например 2026-12-21T00:00:00+03:00"`
	To   string `json:"to,omitempty" jsonschema:"конец периода в том же формате, не дальше 62 дней от начала; если не указан — неделя от начала"`
}

type scheduleNoteArgs struct {
	NoteID    string  `json:"note_id" jsonschema:"id заметки"`
	At        string  `json:"at" jsonschema:"дата и время события в формате RFC 3339 со смещением, с точностью до минуты, например 2026-12-24T15:00:00+03:00"`
	TimeZone  string  `json:"time_zone,omitempty" jsonschema:"часовой пояс в формате IANA, например Europe/Moscow; если не указан — прежний или UTC"`
	Reminders []int32 `json:"reminders,omitempty" jsonschema:"за сколько минут до события напомнить, например [30, 60]; пустой список убирает напоминания; если не указан — остаются прежние"`
}

func listSchedule(cl calendarGen.CalendarClient) runFunc[listScheduleArgs] {
	return func(ctx context.Context, userID uuid.UUID, args listScheduleArgs) (string, error) {
		from, err := time.Parse(time.RFC3339, args.From)
		if err != nil {
			return "", errInvalidTime
		}

		to := from.Add(defaultPeriod)
		if args.To != "" {
			if to, err = time.Parse(time.RFC3339, args.To); err != nil {
				return "", errInvalidTime
			}
		}

		resp, err := cl.List(ctx, &calendarGen.ListRequest{
			UserId: userID.String(),
			From:   timestamppb.New(from),
			To:     timestamppb.New(to),
		})
		if err != nil {
			return "", scheduleError(ctx, err)
		}
		if len(resp.GetItems()) == 0 {
			return noEvents, nil
		}

		lines := lo.Map(resp.GetItems(), func(e *calendarGen.Event, _ int) string { return "- " + formatEvent(e) })
		return strings.Join(lines, "\n"), nil
	}
}

func getNoteSchedule(cl calendarGen.CalendarClient) runFunc[getNoteArgs] {
	return func(ctx context.Context, userID uuid.UUID, args getNoteArgs) (string, error) {
		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return "", errInvalidNoteID
		}

		resp, err := cl.Get(ctx, &calendarGen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()})
		if err != nil {
			return "", scheduleError(ctx, err)
		}
		if resp.GetEvent() == nil {
			return noSchedule, nil
		}

		return formatEvent(resp.GetEvent()), nil
	}
}

func scheduleNote(cl calendarGen.CalendarClient) runFunc[scheduleNoteArgs] {
	return func(ctx context.Context, userID uuid.UUID, args scheduleNoteArgs) (string, error) {
		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return "", errInvalidNoteID
		}

		at, err := time.Parse(time.RFC3339, args.At)
		if err != nil {
			return "", errInvalidTime
		}
		if len(args.Reminders) > maxReminders {
			return "", errTooManyReminders
		}

		req := &calendarGen.PutRequest{
			UserId:                 userID.String(),
			NoteId:                 noteID.String(),
			ScheduledAt:            timestamppb.New(at),
			TimeZone:               strings.TrimSpace(args.TimeZone),
			ReminderOffsetsMinutes: args.Reminders,
		}
		if args.Reminders == nil {
			current, err := cl.Get(ctx, &calendarGen.NoteRequest{UserId: req.UserId, NoteId: req.NoteId})
			if err != nil {
				return "", scheduleError(ctx, err)
			}
			req.KeepReminderOffset = current.GetEvent() != nil
		}

		event, err := cl.Put(ctx, req)
		if err != nil {
			return "", scheduleError(ctx, err)
		}

		return "Готово: " + formatEvent(event), nil
	}
}

func unscheduleNote(cl calendarGen.CalendarClient) runFunc[getNoteArgs] {
	return func(ctx context.Context, userID uuid.UUID, args getNoteArgs) (string, error) {
		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return "", errInvalidNoteID
		}

		req := &calendarGen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()}
		current, err := cl.Get(ctx, req)
		if err != nil {
			return "", scheduleError(ctx, err)
		}
		if current.GetEvent() == nil {
			return noSchedule, nil
		}

		if _, err := cl.Delete(ctx, req); err != nil {
			return "", scheduleError(ctx, err)
		}

		return "Готово: заметка убрана из календаря", nil
	}
}

func formatEvent(e *calendarGen.Event) string {
	location, err := time.LoadLocation(e.GetTimeZone())
	if err != nil {
		location = time.UTC
	}

	text := e.GetScheduledAt().AsTime().In(location).Format(scheduleLayout) + " (" + location.String() + ") — " +
		lo.CoalesceOrEmpty(e.GetNoteTitle(), untitled) + " (id: " + e.GetNoteId() + ")"

	offsets := lo.Map(e.GetScheduledReminders(), func(r *calendarGen.ScheduledReminder, _ int) string {
		return strconv.Itoa(int(r.GetOffsetMinutes()))
	})
	if len(offsets) > 0 {
		text += ", напоминания за " + strings.Join(offsets, ", ") + " мин"
	}

	return text
}

func scheduleError(ctx context.Context, err error) error {
	switch status.Code(err) {
	case codes.InvalidArgument:
		return fmt.Errorf("%w (код: %s)", errInvalidSchedule, status.Convert(err).Message())
	case codes.NotFound:
		return errScheduleNotFound
	default:
		slog.ErrorContext(ctx, "AI calendar tool failed", "error", err)
		return errInternal
	}
}
