package calendar

import (
	"context"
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

	remindOnTime      int32 = 0
	remindFiveMinutes int32 = 5
	remindTenMinutes  int32 = 10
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
	if req.GetKeepReminderOffset() && req.RemindBeforeMinutes != nil {
		return nil, status.Error(codes.InvalidArgument, codeInvalidReminderOffset)
	}

	scheduledAt := req.GetScheduledAt().AsTime().UTC().Truncate(time.Microsecond)
	tx, err := s.repo.Begin(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, calendarError(ctx, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := postgres.LockNote(ctx, tx, userID, noteID); err != nil {
		return nil, calendarError(ctx, err)
	}
	existing, err := postgres.ReadEvent(ctx, tx, userID, noteID)
	if err != nil {
		return nil, calendarError(ctx, err)
	}

	offset := req.RemindBeforeMinutes
	if req.GetKeepReminderOffset() {
		if existing == nil {
			return nil, status.Error(codes.NotFound, codeScheduleNotFound)
		}
		offset = existing.Offset
	}
	remindAt, err := calculateReminder(scheduledAt, offset)
	if err != nil {
		return nil, err
	}
	if existing != nil && existing.ScheduledAt.Equal(scheduledAt) && equalOffsets(existing.Offset, offset) {
		if err := tx.Commit(ctx); err != nil {
			return nil, calendarError(ctx, err)
		}
		return eventToProto(existing), nil
	}

	if remindAt != nil {
		future, err := postgres.IsFuture(ctx, tx, *remindAt)
		if err != nil {
			return nil, calendarError(ctx, err)
		}
		if !future {
			return nil, status.Error(codes.InvalidArgument, codeReminderInPast)
		}
	}

	if err := postgres.SaveEvent(ctx, tx, userID, noteID, scheduledAt, offset, remindAt); err != nil {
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
	return &gen.Event{
		NoteId:              event.NoteID,
		NoteTitle:           event.NoteTitle,
		NoteIcon:            event.NoteIcon,
		ScheduledAt:         grpcconv.TimeToProto(event.ScheduledAt),
		RemindBeforeMinutes: event.Offset,
		RemindAt:            grpcconv.OptionalTimeToProto(event.RemindAt),
		RemindedAt:          grpcconv.OptionalTimeToProto(event.RemindedAt),
	}
}

func calculateReminder(scheduledAt time.Time, offset *int32) (*time.Time, error) {
	if offset == nil {
		return nil, nil
	}
	switch *offset {
	case remindOnTime, remindFiveMinutes, remindTenMinutes:
		remindAt := scheduledAt.Add(-time.Duration(*offset) * time.Minute)
		return &remindAt, nil
	default:
		return nil, status.Error(codes.InvalidArgument, codeInvalidReminderOffset)
	}
}

func equalOffsets(first, second *int32) bool {
	if first == nil || second == nil {
		return first == second
	}
	return *first == *second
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
