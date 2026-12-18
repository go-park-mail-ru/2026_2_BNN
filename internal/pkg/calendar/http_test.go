package calendar

import (
	"context"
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
		hasOffset          bool
		rpcError           error
		wantStatus         int
		wantBody           string
	}{
		{"PUT without reminder", http.MethodPut, `{"scheduled_at":"` + date + `"}`,
			false, false, nil, http.StatusOK, `"remind_before_minutes":null`},
		{"PUT on time", http.MethodPut, `{"scheduled_at":"` + date + `","remind_before_minutes":0}`,
			false, true, nil, http.StatusOK, `"remind_before_minutes":0`},
		{"PATCH changes only date", http.MethodPatch, `{"scheduled_at":"` + date + `"}`,
			true, false, nil, http.StatusOK, `"scheduled_at":"2026-12-20T12:00:00Z"`},
		{"PATCH rejects explicit offset", http.MethodPatch, `{"scheduled_at":"` + date + `","remind_before_minutes":null}`,
			false, false, nil, http.StatusBadRequest, codeInvalidBody},
		{"PATCH requires date", http.MethodPatch, `{}`,
			false, false, nil, http.StatusBadRequest, codeInvalidScheduledAt},
		{"PATCH preserves service error", http.MethodPatch, `{"scheduled_at":"` + date + `"}`,
			true, false, status.Error(codes.InvalidArgument, codeReminderInPast), http.StatusBadRequest, codeReminderInPast},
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
				require.Equal(t, tt.hasOffset, req.RemindBeforeMinutes != nil)
				require.Zero(t, req.GetRemindBeforeMinutes())
				require.Equal(t, wantDate, req.GetScheduledAt().AsTime())
				return &gen.Event{
					NoteId:              noteID,
					ScheduledAt:         req.GetScheduledAt(),
					RemindBeforeMinutes: req.RemindBeforeMinutes,
				}, tt.rpcError
			}})

			req := httptest.NewRequest(tt.method, "/notes/"+noteID+"/schedule", strings.NewReader(tt.body))
			req = req.WithContext(ctxutil.WithUserID(req.Context(), uuid.FromStringOrNil(userID)))
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			require.Equal(t, tt.wantStatus, res.Code)
			require.Contains(t, res.Body.String(), tt.wantBody)
			require.Equal(t, tt.wantStatus == http.StatusOK || tt.rpcError != nil, called)
		})
	}
}
