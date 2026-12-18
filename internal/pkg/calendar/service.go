package calendar

import (
	"context"
	"slices"
	"time"

	"bnn/internal/pkg/calendar/gen"
	"bnn/internal/pkg/calendar/repo/postgres"
	"bnn/internal/pkg/utils/grpcconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	uuid "github.com/satori/go.uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

const (
	maxCalendarRange     = 62 * 24 * time.Hour
	reminderHistoryLimit = 20
	maxReminderOffset    = 48 * 60
)

type Service struct {
	gen.UnimplementedCalendarServer

	repo *postgres.Repo
	push *PushSender
}

func NewService(db *pgxpool.Pool, push *PushSender) *Service {
	return &Service{
		repo: postgres.NewRepo(db),
		push: push,
	}
}

func (s *Service) PushEnabled() bool {
	return s.push != nil
}

func (s *Service) List(ctx context.Context, req *gen.ListRequest) (*gen.ListResponse, error) {
	userID, err := parseUserID(req.GetUserId())
	if err != nil {
		return nil, err
	}
	if req.GetFrom().CheckValid() != nil || req.GetTo().CheckValid() != nil {
		return nil, status.Error(codes.InvalidArgument, codeInvalidDateRange)
	}

	from := req.GetFrom().AsTime()
	to := req.GetTo().AsTime()
	if !from.Before(to) || to.Sub(from) > maxCalendarRange {
		return nil, status.Error(codes.InvalidArgument, codeInvalidDateRange)
	}

	events, err := s.repo.ListEvents(ctx, userID, from, to)
	if err != nil {
		return nil, calendarError(ctx, err)
	}
	items := make([]*gen.Event, 0, len(events))
	for _, event := range events {
		items = append(items, eventToProto(event))
	}
	return &gen.ListResponse{Items: items}, nil
}

func (s *Service) Get(ctx context.Context, req *gen.NoteRequest) (*gen.NoteResponse, error) {
	userID, noteID, err := parseCalendarIDs(req.GetUserId(), req.GetNoteId())
	if err != nil {
		return nil, err
	}

	tx, err := s.repo.Begin(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, calendarError(ctx, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	event, err := postgres.ReadEvent(ctx, tx, userID, noteID)
	if err != nil {
		return nil, calendarError(ctx, err)
	}
	history, err := postgres.ReadReminderHistory(ctx, tx, userID, noteID, reminderHistoryLimit)
	if err != nil {
		return nil, calendarError(ctx, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, calendarError(ctx, err)
	}

	reminders := make([]*gen.Reminder, 0, len(history))
	for _, entry := range history {
		reminders = append(reminders, &gen.Reminder{
			Id:        entry.ID,
			CreatedAt: grpcconv.TimeToProto(entry.CreatedAt),
			ReadAt:    grpcconv.OptionalTimeToProto(entry.ReadAt),
		})
	}
	return &gen.NoteResponse{Event: eventToProto(event), Reminders: reminders}, nil
}

func (s *Service) Put(ctx context.Context, req *gen.PutRequest) (*gen.Event, error) {
	userID, noteID, err := parseCalendarIDs(req.GetUserId(), req.GetNoteId())
	if err != nil {
		return nil, err
	}
	if req.GetScheduledAt().CheckValid() != nil {
		return nil, status.Error(codes.InvalidArgument, codeInvalidScheduledAt)
	}

	offsets := req.GetReminderOffsetsMinutes()
	move := req.GetKeepReminderOffset()
	if move && len(offsets) != 0 {
		return nil, status.Error(codes.InvalidArgument, codeInvalidReminderOffset)
	}

	scheduledAt := req.GetScheduledAt().AsTime().UTC().Truncate(time.Microsecond)
	tx, err := s.repo.Begin(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, calendarError(ctx, err)
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanupCtx)
	}()

	if err := postgres.LockNote(ctx, tx, userID, noteID); err != nil {
		return nil, calendarError(ctx, err)
	}
	existing, err := postgres.ReadEvent(ctx, tx, userID, noteID)
	if err != nil {
		return nil, calendarError(ctx, err)
	}

	timeZone := req.GetTimeZone()
	if timeZone == "" && existing != nil {
		timeZone = existing.TimeZone
	}
	if timeZone == "" {
		timeZone = "UTC"
	}
	location, err := time.LoadLocation(timeZone)
	if err != nil || timeZone == "Local" {
		return nil, status.Error(codes.InvalidArgument, codeInvalidTimeZone)
	}

	if move {
		if existing == nil {
			return nil, status.Error(codes.NotFound, codeScheduleNotFound)
		}
		for _, reminder := range existing.ScheduledReminders {
			offsets = append(offsets, reminder.OffsetMinutes)
		}
	}

	existingTimes := make(map[int32]time.Time)
	if existing != nil {
		for _, reminder := range existing.ScheduledReminders {
			existingTimes[reminder.OffsetMinutes] = reminder.RemindAt
		}
	}

	dateExceptions := existingTimes
	if existing != nil && existing.TimeZone != timeZone {
		dateExceptions = nil
	}
	reminders, err := calculateReminders(scheduledAt, offsets, location, dateExceptions)
	if err != nil {
		return nil, err
	}

	for _, reminder := range reminders {
		if oldTime, ok := existingTimes[reminder.OffsetMinutes]; ok && oldTime.Equal(reminder.RemindAt) {
			continue
		}
		future, err := postgres.IsFuture(ctx, tx, reminder.RemindAt)
		if err != nil {
			return nil, calendarError(ctx, err)
		}
		if !future {
			return nil, status.Error(codes.InvalidArgument, codeReminderInPast)
		}
		break
	}

	if err := postgres.SaveEvent(ctx, tx, userID, noteID, scheduledAt, timeZone, reminders); err != nil {
		return nil, calendarError(ctx, err)
	}
	event, err := postgres.ReadEvent(ctx, tx, userID, noteID)
	if err != nil {
		return nil, calendarError(ctx, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, calendarError(ctx, err)
	}
	return eventToProto(event), nil
}

func (s *Service) Delete(ctx context.Context, req *gen.NoteRequest) (*emptypb.Empty, error) {
	userID, noteID, err := parseCalendarIDs(req.GetUserId(), req.GetNoteId())
	if err != nil {
		return nil, err
	}
	if err := s.repo.DeleteEvent(ctx, userID, noteID); err != nil {
		return nil, calendarError(ctx, err)
	}
	return &emptypb.Empty{}, nil
}

func eventToProto(event *postgres.Event) *gen.Event {
	if event == nil {
		return nil
	}
	result := &gen.Event{
		NoteId:             event.NoteID,
		NoteTitle:          event.NoteTitle,
		NoteIcon:           event.NoteIcon,
		ScheduledAt:        grpcconv.TimeToProto(event.ScheduledAt),
		TimeZone:           event.TimeZone,
		ScheduledReminders: make([]*gen.ScheduledReminder, 0, len(event.ScheduledReminders)),
	}
	for _, reminder := range event.ScheduledReminders {
		result.ScheduledReminders = append(result.ScheduledReminders, &gen.ScheduledReminder{
			OffsetMinutes: reminder.OffsetMinutes,
			RemindAt:      grpcconv.TimeToProto(reminder.RemindAt),
			RemindedAt:    grpcconv.OptionalTimeToProto(reminder.RemindedAt),
		})
	}
	return result
}

func parseUserID(value string) (uuid.UUID, error) {
	userID, err := grpcconv.ParseUUID(value)
	if err != nil {
		return uuid.Nil, status.Error(codes.InvalidArgument, codeInvalidUserID)
	}
	return userID, nil
}

func parseCalendarIDs(user, note string) (uuid.UUID, uuid.UUID, error) {
	userID, err := parseUserID(user)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	noteID, err := grpcconv.ParseUUID(note)
	if err != nil {
		return uuid.Nil, uuid.Nil, status.Error(codes.InvalidArgument, codeInvalidNoteID)
	}
	return userID, noteID, nil
}

func calculateReminders(
	scheduledAt time.Time,
	offsets []int32,
	location *time.Location,
	existingTimes map[int32]time.Time,
) ([]postgres.ScheduledReminder, error) {
	year, month, day := scheduledAt.In(location).Date()
	result := make([]postgres.ScheduledReminder, 0, len(offsets))
	seen := make(map[int32]struct{}, len(offsets))

	for _, offset := range offsets {
		if offset < -maxReminderOffset || offset > maxReminderOffset {
			return nil, status.Error(codes.InvalidArgument, codeInvalidReminderOffset)
		}
		if _, duplicate := seen[offset]; duplicate {
			return nil, status.Error(codes.InvalidArgument, codeInvalidReminderOffset)
		}
		seen[offset] = struct{}{}

		remindAt := scheduledAt.Add(-time.Duration(offset) * time.Minute)
		oldTime, exists := existingTimes[offset]
		if !exists || !oldTime.Equal(remindAt) {
			if !scheduledAt.Equal(scheduledAt.Truncate(time.Minute)) {
				return nil, status.Error(codes.InvalidArgument, codeInvalidScheduledAt)
			}
			ry, rm, rd := remindAt.In(location).Date()
			if ry != year || rm != month || rd != day {
				return nil, status.Error(codes.InvalidArgument, codeReminderOutsideDate)
			}
		}

		result = append(result, postgres.ScheduledReminder{
			OffsetMinutes: offset,
			RemindAt:      remindAt,
		})
	}

	slices.SortFunc(result, func(a, b postgres.ScheduledReminder) int {
		return a.RemindAt.Compare(b.RemindAt)
	})
	return result, nil
}
