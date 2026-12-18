package calendar

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bnn/internal/pkg/calendar/gen"
	"bnn/internal/pkg/utils/ctxutil"

	"github.com/gorilla/mux"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type scheduleClient struct {
	gen.CalendarClient
	put func(*gen.PutRequest) (*gen.Event, error)
}

func (c scheduleClient) Put(_ context.Context, req *gen.PutRequest, _ ...grpc.CallOption) (*gen.Event, error) {
	return c.put(req)
}

func TestCalendarScheduleWrites(t *testing.T) {
	const date = "2026-12-20T15:00:00+03:00"
	userID, noteID := uuid.NewV4().String(), uuid.NewV4().String()
	wantDate := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	for _, tt := range []struct {
		name, method, body string
		keepOffset         bool
		offsets            []int32
		timeZone           string
		rpcError           error
		wantStatus         int
		wantBody           string
	}{
		{"PUT without reminders", http.MethodPut, `{"scheduled_at":"` + date + `","remind_before_minutes":[]}`,
			false, nil, "", nil, http.StatusOK, `"remind_before_minutes":[]`},
		{"PUT multiple reminders", http.MethodPut, `{"scheduled_at":"` + date + `","time_zone":"Europe/Moscow","remind_before_minutes":[36,0,-390]}`,
			false, []int32{36, 0, -390}, "Europe/Moscow", nil, http.StatusOK, `"remind_before_minutes":[36,0,-390]`},
		{"PUT requires array", http.MethodPut, `{"scheduled_at":"` + date + `"}`,
			false, nil, "", nil, http.StatusBadRequest, codeInvalidBody},
		{"PUT rejects scalar", http.MethodPut, `{"scheduled_at":"` + date + `","remind_before_minutes":0}`,
			false, nil, "", nil, http.StatusBadRequest, codeInvalidBody},
		{"PUT rejects null array", http.MethodPut, `{"scheduled_at":"` + date + `","remind_before_minutes":null}`,
			false, nil, "", nil, http.StatusBadRequest, codeInvalidBody},
		{"PUT rejects null element", http.MethodPut, `{"scheduled_at":"` + date + `","remind_before_minutes":[null]}`,
			false, nil, "", nil, http.StatusBadRequest, codeInvalidReminderOffset},
		{"PATCH changes only date", http.MethodPatch, `{"scheduled_at":"` + date + `"}`,
			true, nil, "", nil, http.StatusOK, `"scheduled_at":"2026-12-20T12:00:00Z"`},
		{"PATCH changes time zone", http.MethodPatch, `{"scheduled_at":"` + date + `","time_zone":"Europe/Moscow"}`,
			true, nil, "Europe/Moscow", nil, http.StatusOK, `"time_zone":"Europe/Moscow"`},
		{"PATCH rejects explicit offsets", http.MethodPatch, `{"scheduled_at":"` + date + `","remind_before_minutes":[]}`,
			false, nil, "", nil, http.StatusBadRequest, codeInvalidBody},
		{"PATCH requires date", http.MethodPatch, `{}`,
			false, nil, "", nil, http.StatusBadRequest, codeInvalidScheduledAt},
		{"PATCH preserves service error", http.MethodPatch, `{"scheduled_at":"` + date + `"}`,
			true, nil, "", status.Error(codes.InvalidArgument, codeReminderInPast), http.StatusBadRequest, codeReminderInPast},
	} {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			router := mux.NewRouter()
			RegisterHTTP(router, scheduleClient{put: func(req *gen.PutRequest) (*gen.Event, error) {
				called = true
				encoded, err := proto.Marshal(req)
				require.NoError(t, err)
				req = &gen.PutRequest{}
				require.NoError(t, proto.Unmarshal(encoded, req))
				require.Equal(t, userID, req.GetUserId())
				require.Equal(t, noteID, req.GetNoteId())
				require.Equal(t, tt.keepOffset, req.GetKeepReminderOffset())
				require.Equal(t, tt.offsets, req.GetReminderOffsetsMinutes())
				require.Equal(t, tt.timeZone, req.GetTimeZone())
				require.Equal(t, wantDate, req.GetScheduledAt().AsTime())
				event := &gen.Event{NoteId: noteID, ScheduledAt: req.GetScheduledAt(), TimeZone: req.GetTimeZone()}
				for _, offset := range req.GetReminderOffsetsMinutes() {
					event.ScheduledReminders = append(event.ScheduledReminders, &gen.ScheduledReminder{
						OffsetMinutes: offset,
						RemindAt:      timestamppb.New(wantDate.Add(-time.Duration(offset) * time.Minute)),
					})
				}
				return event, tt.rpcError
			}})

			req := httptest.NewRequest(tt.method, "/notes/"+noteID+"/schedule", strings.NewReader(tt.body))
			req = req.WithContext(ctxutil.WithUserID(req.Context(), uuid.FromStringOrNil(userID)))
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			require.Equal(t, tt.wantStatus, res.Code)
			require.Contains(t, res.Body.String(), tt.wantBody)
			require.Equal(t, tt.wantStatus == http.StatusOK || tt.rpcError != nil, called)
			if tt.wantStatus == http.StatusOK {
				var response CalendarEvent
				require.NoError(t, json.Unmarshal(res.Body.Bytes(), &response))
				require.NotNil(t, response.ScheduledReminders)
				require.Len(t, response.ScheduledReminders, len(tt.offsets))
				for i, offset := range tt.offsets {
					require.Equal(t, offset, response.ScheduledReminders[i].OffsetMinutes)
					require.Equal(t, wantDate.Add(-time.Duration(offset)*time.Minute), response.ScheduledReminders[i].RemindAt)
					require.Nil(t, response.ScheduledReminders[i].RemindedAt)
				}
			}
		})
	}
}
