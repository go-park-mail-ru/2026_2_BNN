package aitools

import (
	"errors"
	"testing"
	"time"

	calendarGen "bnn/internal/pkg/calendar/gen"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func testEvent(noteID uuid.UUID) *calendarGen.Event {
	return &calendarGen.Event{
		NoteId:      noteID.String(),
		NoteTitle:   "Экзамен",
		ScheduledAt: timestamppb.New(time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)),
		TimeZone:    "Europe/Moscow",
		ScheduledReminders: []*calendarGen.ScheduledReminder{
			{OffsetMinutes: 60},
			{OffsetMinutes: 30},
		},
	}
}

func TestListScheduleTool(t *testing.T) {
	tools, cl, userID := newToolsWithCalendar(t)
	noteID := uuid.NewV4()
	from := time.Date(2026, time.December, 21, 0, 0, 0, 0, time.FixedZone("MSK", 3*60*60))

	cl.EXPECT().List(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ any, req *calendarGen.ListRequest, _ ...any) (*calendarGen.ListResponse, error) {
			assert.Equal(t, userID.String(), req.GetUserId())
			assert.True(t, from.Equal(req.GetFrom().AsTime()))
			assert.True(t, from.Add(defaultPeriod).Equal(req.GetTo().AsTime()))
			return &calendarGen.ListResponse{Items: []*calendarGen.Event{testEvent(noteID)}}, nil
		})
	text, isErr := callTool(t, tools, "list_schedule", map[string]any{"from": "2026-12-21T00:00:00+03:00"})
	assert.False(t, isErr)
	assert.Equal(t, "- 2026-12-24 15:00 (Europe/Moscow) — Экзамен (id: "+noteID.String()+"), напоминания за 60, 30 мин", text)

	cl.EXPECT().List(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ any, req *calendarGen.ListRequest, _ ...any) (*calendarGen.ListResponse, error) {
			assert.Equal(t, time.Date(2026, time.December, 31, 0, 0, 0, 0, time.UTC), req.GetTo().AsTime())
			return &calendarGen.ListResponse{}, nil
		})
	text, _ = callTool(t, tools, "list_schedule", map[string]any{"from": "2026-12-21T00:00:00Z", "to": "2026-12-31T00:00:00Z"})
	assert.Equal(t, noEvents, text)
}

func TestGetNoteScheduleTool(t *testing.T) {
	tools, cl, userID := newToolsWithCalendar(t)
	noteID := uuid.NewV4()
	want := &calendarGen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()}
	args := map[string]any{"note_id": noteID.String()}

	event := testEvent(noteID)
	event.TimeZone = "Not/AZone"
	event.NoteTitle = ""
	event.ScheduledReminders = nil
	cl.EXPECT().Get(gomock.Any(), protoEq(want)).Return(&calendarGen.NoteResponse{Event: event}, nil)
	text, isErr := callTool(t, tools, "get_note_schedule", args)
	assert.False(t, isErr)
	assert.Equal(t, "2026-12-24 12:00 (UTC) — "+untitled+" (id: "+noteID.String()+")", text)

	cl.EXPECT().Get(gomock.Any(), protoEq(want)).Return(&calendarGen.NoteResponse{}, nil)
	text, _ = callTool(t, tools, "get_note_schedule", args)
	assert.Equal(t, noSchedule, text)
}

func TestScheduleNoteTool(t *testing.T) {
	tools, cl, userID := newToolsWithCalendar(t)
	noteID := uuid.NewV4()
	at := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
	getReq := &calendarGen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()}
	put := func(keep bool, offsets []int32, zone string) *calendarGen.PutRequest {
		return &calendarGen.PutRequest{
			UserId:                 userID.String(),
			NoteId:                 noteID.String(),
			ScheduledAt:            timestamppb.New(at),
			KeepReminderOffset:     keep,
			ReminderOffsetsMinutes: offsets,
			TimeZone:               zone,
		}
	}

	cl.EXPECT().Put(gomock.Any(), protoEq(put(false, []int32{30, 60}, "Europe/Moscow"))).Return(testEvent(noteID), nil)
	text, isErr := callTool(t, tools, "schedule_note", map[string]any{
		"note_id": noteID.String(), "at": "2026-12-24T15:00:00+03:00", "time_zone": " Europe/Moscow ", "reminders": []int{30, 60},
	})
	assert.False(t, isErr)
	assert.Equal(t, "Готово: 2026-12-24 15:00 (Europe/Moscow) — Экзамен (id: "+noteID.String()+"), напоминания за 60, 30 мин", text)

	cl.EXPECT().Put(gomock.Any(), protoEq(put(false, nil, ""))).Return(testEvent(noteID), nil)
	_, isErr = callTool(t, tools, "schedule_note", map[string]any{"note_id": noteID.String(), "at": "2026-12-24T12:00:00Z", "reminders": []int{}})
	assert.False(t, isErr)

	cl.EXPECT().Get(gomock.Any(), protoEq(getReq)).Return(&calendarGen.NoteResponse{Event: testEvent(noteID)}, nil)
	cl.EXPECT().Put(gomock.Any(), protoEq(put(true, nil, ""))).Return(testEvent(noteID), nil)
	_, isErr = callTool(t, tools, "schedule_note", map[string]any{"note_id": noteID.String(), "at": "2026-12-24T12:00:00Z"})
	assert.False(t, isErr)

	cl.EXPECT().Get(gomock.Any(), protoEq(getReq)).Return(&calendarGen.NoteResponse{}, nil)
	cl.EXPECT().Put(gomock.Any(), protoEq(put(false, nil, ""))).Return(testEvent(noteID), nil)
	_, isErr = callTool(t, tools, "schedule_note", map[string]any{"note_id": noteID.String(), "at": "2026-12-24T12:00:00Z"})
	assert.False(t, isErr)
}

func TestUnscheduleNoteTool(t *testing.T) {
	tools, cl, userID := newToolsWithCalendar(t)
	noteID := uuid.NewV4()

	req := &calendarGen.NoteRequest{UserId: userID.String(), NoteId: noteID.String()}
	args := map[string]any{"note_id": noteID.String()}

	cl.EXPECT().Get(gomock.Any(), protoEq(req)).Return(&calendarGen.NoteResponse{Event: testEvent(noteID)}, nil)
	cl.EXPECT().Delete(gomock.Any(), protoEq(req)).Return(&emptypb.Empty{}, nil)
	text, isErr := callTool(t, tools, "unschedule_note", args)
	assert.False(t, isErr)
	assert.Equal(t, "Готово: заметка убрана из календаря", text)

	cl.EXPECT().Get(gomock.Any(), protoEq(req)).Return(&calendarGen.NoteResponse{}, nil)
	text, isErr = callTool(t, tools, "unschedule_note", args)
	assert.False(t, isErr)
	assert.Equal(t, noSchedule, text)
}

func TestCalendarToolErrors(t *testing.T) {
	tools, cl, _ := newToolsWithCalendar(t)
	noteID := uuid.NewV4().String()

	tests := []struct {
		name string
		tool string
		args map[string]any
		want string
	}{
		{"bad note id", "get_note_schedule", map[string]any{"note_id": "x"}, errInvalidNoteID.Error()},
		{"bad note id on delete", "unschedule_note", map[string]any{"note_id": "x"}, errInvalidNoteID.Error()},
		{"bad note id on put", "schedule_note", map[string]any{"note_id": "x", "at": "2026-12-24T12:00:00Z"}, errInvalidNoteID.Error()},
		{"no offset", "schedule_note", map[string]any{"note_id": noteID, "at": "2026-12-24 12:00"}, errInvalidTime.Error()},
		{"bad from", "list_schedule", map[string]any{"from": "завтра"}, errInvalidTime.Error()},
		{"bad to", "list_schedule", map[string]any{"from": "2026-12-24T12:00:00Z", "to": "потом"}, errInvalidTime.Error()},
		{"too many reminders", "schedule_note", map[string]any{
			"note_id": noteID, "at": "2026-12-24T12:00:00Z", "reminders": []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11},
		}, errTooManyReminders.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text, isErr := callTool(t, tools, tt.tool, tt.args)
			assert.True(t, isErr)
			assert.Equal(t, tt.want, text)
		})
	}

	for err, want := range map[error]string{
		status.Error(codes.InvalidArgument, "reminder_in_past"): errInvalidSchedule.Error() + " (код: reminder_in_past)",
		status.Error(codes.NotFound, "note_not_found"):          errScheduleNotFound.Error(),
		status.Error(codes.Internal, "calendar_internal_error"): errInternal.Error(),
		errors.New("connection refused"):                        errInternal.Error(),
	} {
		cl.EXPECT().Get(gomock.Any(), gomock.Any()).Return(&calendarGen.NoteResponse{Event: testEvent(uuid.NewV4())}, nil)
		cl.EXPECT().Delete(gomock.Any(), gomock.Any()).Return(nil, err)
		text, isErr := callTool(t, tools, "unschedule_note", map[string]any{"note_id": noteID})
		assert.True(t, isErr)
		assert.Equal(t, want, text)
	}

	cl.EXPECT().Get(gomock.Any(), gomock.Any()).Return(nil, status.Error(codes.NotFound, "note_not_found"))
	text, _ := callTool(t, tools, "schedule_note", map[string]any{"note_id": noteID, "at": "2026-12-24T12:00:00Z"})
	assert.Equal(t, errScheduleNotFound.Error(), text)

	cl.EXPECT().Get(gomock.Any(), gomock.Any()).Return(nil, status.Error(codes.NotFound, "note_not_found"))
	text, _ = callTool(t, tools, "unschedule_note", map[string]any{"note_id": noteID})
	assert.Equal(t, errScheduleNotFound.Error(), text)
}

func protoEq(want proto.Message) gomock.Matcher {
	return gomock.Cond(func(got proto.Message) bool { return proto.Equal(want, got) })
}
