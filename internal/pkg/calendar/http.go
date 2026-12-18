package calendar

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"bnn/internal/pkg/calendar/gen"
	"bnn/internal/pkg/utils/ctxutil"
	"bnn/internal/pkg/utils/httpjson"

	"github.com/gorilla/mux"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const maxCalendarBodySize = 8 << 10

type HTTPHandler struct {
	client gen.CalendarClient
}

type CalendarEvent struct {
	NoteID              string                  `json:"note_id"`
	NoteTitle           string                  `json:"note_title"`
	NoteIcon            string                  `json:"note_icon"`
	ScheduledAt         time.Time               `json:"scheduled_at"`
	TimeZone            string                  `json:"time_zone"`
	RemindBeforeMinutes []int32                 `json:"remind_before_minutes"`
	ScheduledReminders  []CalendarScheduledItem `json:"scheduled_reminders"`
}

type CalendarScheduledItem struct {
	OffsetMinutes int32      `json:"offset_minutes"`
	RemindAt      time.Time  `json:"remind_at"`
	RemindedAt    *time.Time `json:"reminded_at"`
}

type PutScheduleRequest struct {
	ScheduledAt         *time.Time `json:"scheduled_at"`
	TimeZone            string     `json:"time_zone"`
	RemindBeforeMinutes []*int32   `json:"remind_before_minutes"`
}

type MoveScheduleRequest struct {
	ScheduledAt *time.Time `json:"scheduled_at"`
	TimeZone    string     `json:"time_zone"`
}

type CalendarReminder struct {
	ID        string     `json:"id"`
	CreatedAt time.Time  `json:"created_at"`
	ReadAt    *time.Time `json:"read_at"`
}

type CalendarListResponse struct {
	Items []CalendarEvent `json:"items"`
}

type NoteScheduleResponse struct {
	Event     *CalendarEvent     `json:"event"`
	Reminders []CalendarReminder `json:"reminders"`
}

type ErrorResponse struct {
	Code string `json:"code"`
}

func RegisterHTTP(
	router *mux.Router,
	client gen.CalendarClient,
) {
	handler := &HTTPHandler{
		client: client,
	}

	router.HandleFunc(
		"/calendar",
		handler.List,
	).Methods(http.MethodGet)

	router.HandleFunc(
		"/notes/{id}/schedule",
		handler.Get,
	).Methods(http.MethodGet)

	router.HandleFunc(
		"/notes/{id}/schedule",
		handler.SaveSchedule,
	).Methods(http.MethodPut, http.MethodPatch)

	router.HandleFunc(
		"/notes/{id}/schedule",
		handler.Delete,
	).Methods(http.MethodDelete)

	router.HandleFunc(
		"/calendar/push/config",
		handler.PushConfig,
	).Methods(http.MethodGet)

	router.HandleFunc(
		"/calendar/push/subscriptions",
		handler.Subscribe,
	).Methods(http.MethodPost)

	router.HandleFunc(
		"/calendar/push/unsubscribe",
		handler.Unsubscribe,
	).Methods(http.MethodPost)
}

func (h *HTTPHandler) List(
	w http.ResponseWriter,
	r *http.Request,
) {
	userID, ok := ctxutil.GetUserID(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	from, err := time.Parse(
		time.RFC3339,
		r.URL.Query().Get("from"),
	)
	if err != nil {
		writeCalendarJSON(
			w,
			http.StatusBadRequest,
			ErrorResponse{Code: codeInvalidDateRange},
		)
		return
	}

	to, err := time.Parse(
		time.RFC3339,
		r.URL.Query().Get("to"),
	)
	if err != nil {
		writeCalendarJSON(
			w,
			http.StatusBadRequest,
			ErrorResponse{Code: codeInvalidDateRange},
		)
		return
	}

	result, err := h.client.List(
		r.Context(),
		&gen.ListRequest{
			UserId: userID.String(),
			From:   timestamppb.New(from),
			To:     timestamppb.New(to),
		},
	)
	if err != nil {
		writeCalendarError(w, r, err)
		return
	}

	response := CalendarListResponse{
		Items: make([]CalendarEvent, 0, len(result.GetItems())),
	}

	for _, event := range result.GetItems() {
		response.Items = append(
			response.Items,
			toCalendarEvent(event),
		)
	}

	writeCalendarJSON(w, http.StatusOK, response)
}

func (h *HTTPHandler) Get(
	w http.ResponseWriter,
	r *http.Request,
) {
	userID, ok := ctxutil.GetUserID(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	noteID := mux.Vars(r)["id"]

	result, err := h.client.Get(
		r.Context(),
		&gen.NoteRequest{
			UserId: userID.String(),
			NoteId: noteID,
		},
	)
	if err != nil {
		writeCalendarError(w, r, err)
		return
	}

	response := NoteScheduleResponse{
		Reminders: make(
			[]CalendarReminder,
			0,
			len(result.GetReminders()),
		),
	}

	if result.GetEvent() != nil {
		event := toCalendarEvent(result.GetEvent())
		response.Event = &event
	}

	for _, reminder := range result.GetReminders() {
		response.Reminders = append(
			response.Reminders,
			CalendarReminder{
				ID:        reminder.GetId(),
				CreatedAt: reminder.GetCreatedAt().AsTime(),
				ReadAt:    calendarTimePointer(reminder.GetReadAt()),
			},
		)
	}

	writeCalendarJSON(w, http.StatusOK, response)
}

func (h *HTTPHandler) SaveSchedule(w http.ResponseWriter, r *http.Request) {
	userID, ok := ctxutil.GetUserID(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	request := &gen.PutRequest{
		UserId:             userID.String(),
		NoteId:             mux.Vars(r)["id"],
		KeepReminderOffset: r.Method == http.MethodPatch,
	}

	var scheduledAt *time.Time
	if request.GetKeepReminderOffset() {
		var body MoveScheduleRequest
		if !decodeCalendarBody(w, r, &body) {
			return
		}
		scheduledAt, request.TimeZone = body.ScheduledAt, body.TimeZone
	} else {
		var body PutScheduleRequest
		if !decodeCalendarBody(w, r, &body) {
			return
		}
		if body.RemindBeforeMinutes == nil {
			writeCalendarJSON(w, http.StatusBadRequest, ErrorResponse{Code: codeInvalidBody})
			return
		}
		for _, offset := range body.RemindBeforeMinutes {
			if offset == nil {
				writeCalendarJSON(w, http.StatusBadRequest, ErrorResponse{Code: codeInvalidReminderOffset})
				return
			}
			request.ReminderOffsetsMinutes = append(request.ReminderOffsetsMinutes, *offset)
		}
		scheduledAt, request.TimeZone = body.ScheduledAt, body.TimeZone
	}

	if scheduledAt == nil {
		writeCalendarJSON(w, http.StatusBadRequest, ErrorResponse{Code: codeInvalidScheduledAt})
		return
	}

	request.ScheduledAt = timestamppb.New(*scheduledAt)
	result, err := h.client.Put(r.Context(), request)
	if err != nil {
		writeCalendarError(w, r, err)
		return
	}

	writeCalendarJSON(w, http.StatusOK, toCalendarEvent(result))
}

func toCalendarEvent(event *gen.Event) CalendarEvent {
	result := CalendarEvent{
		NoteID:              event.GetNoteId(),
		NoteTitle:           event.GetNoteTitle(),
		NoteIcon:            event.GetNoteIcon(),
		ScheduledAt:         event.GetScheduledAt().AsTime(),
		TimeZone:            event.GetTimeZone(),
		RemindBeforeMinutes: make([]int32, 0, len(event.GetScheduledReminders())),
		ScheduledReminders:  make([]CalendarScheduledItem, 0, len(event.GetScheduledReminders())),
	}
	for _, reminder := range event.GetScheduledReminders() {
		result.RemindBeforeMinutes = append(result.RemindBeforeMinutes, reminder.GetOffsetMinutes())
		result.ScheduledReminders = append(result.ScheduledReminders, CalendarScheduledItem{
			OffsetMinutes: reminder.GetOffsetMinutes(),
			RemindAt:      reminder.GetRemindAt().AsTime(),
			RemindedAt:    calendarTimePointer(reminder.GetRemindedAt()),
		})
	}
	return result
}

func (h *HTTPHandler) Delete(
	w http.ResponseWriter,
	r *http.Request,
) {
	userID, ok := ctxutil.GetUserID(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	noteID := mux.Vars(r)["id"]

	_, err := h.client.Delete(
		r.Context(),
		&gen.NoteRequest{
			UserId: userID.String(),
			NoteId: noteID,
		},
	)
	if err != nil {
		writeCalendarError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func calendarTimePointer(
	value *timestamppb.Timestamp,
) *time.Time {
	if value == nil {
		return nil
	}

	result := value.AsTime()

	return &result
}

func decodeCalendarBody(
	w http.ResponseWriter,
	r *http.Request,
	value any,
) bool {
	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		maxCalendarBodySize,
	)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	err := decoder.Decode(value)
	if err == nil {
		err = decoder.Decode(new(json.RawMessage))

		if errors.Is(err, io.EOF) {
			return true
		}
	}

	var sizeErr *http.MaxBytesError

	if errors.As(err, &sizeErr) {
		writeCalendarJSON(
			w,
			http.StatusRequestEntityTooLarge,
			ErrorResponse{Code: codeBodyTooLarge},
		)
		return false
	}

	writeCalendarJSON(
		w,
		http.StatusBadRequest,
		ErrorResponse{Code: codeInvalidBody},
	)

	return false
}

func writeCalendarError(
	w http.ResponseWriter,
	r *http.Request,
	err error,
) {
	grpcStatus := status.Convert(err)

	var httpCode int

	switch grpcStatus.Code() {
	case codes.InvalidArgument:
		httpCode = http.StatusBadRequest

	case codes.NotFound:
		httpCode = http.StatusNotFound

	case codes.PermissionDenied:
		httpCode = http.StatusForbidden

	case codes.Unauthenticated:
		httpCode = http.StatusUnauthorized

	case codes.AlreadyExists, codes.FailedPrecondition:
		httpCode = http.StatusConflict

	case codes.Internal:
		writeCalendarJSON(
			w,
			http.StatusInternalServerError,
			ErrorResponse{Code: codeCalendarInternal},
		)
		return

	case codes.Unavailable:
		writeCalendarJSON(
			w,
			http.StatusServiceUnavailable,
			ErrorResponse{Code: codeCalendarUnavailable},
		)
		return

	case codes.DeadlineExceeded:
		writeCalendarJSON(
			w,
			http.StatusGatewayTimeout,
			ErrorResponse{Code: codeCalendarTimeout},
		)
		return

	default:
		httpjson.ResponseError(w, r, err)
		return
	}

	writeCalendarJSON(
		w,
		httpCode,
		ErrorResponse{
			Code: grpcStatus.Message(),
		},
	)
}

func writeCalendarJSON(
	w http.ResponseWriter,
	code int,
	value any,
) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")

	w.WriteHeader(code)

	_ = json.NewEncoder(w).Encode(value)
}
