package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/assistant"
	"bnn/internal/pkg/assistant/mocks"
	"bnn/internal/pkg/utils/ctxutil"

	"github.com/gorilla/mux"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

type streamCall struct {
	path   string
	body   string
	userID uuid.UUID
	ctx    context.Context
}

func serveStream(t *testing.T, uc *mocks.MockUsecase, c streamCall) *httptest.ResponseRecorder {
	t.Helper()
	h := NewHandler(uc)
	router := mux.NewRouter()
	router.HandleFunc("/ai/chats/{chat_id}/messages", h.SendAIMessage).Methods(http.MethodPost)
	router.HandleFunc("/ai/chats/{chat_id}/confirm", h.ConfirmAITools).Methods(http.MethodPost)

	ctx := c.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if c.userID != uuid.Nil {
		ctx = ctxutil.WithUserID(ctx, c.userID)
	}

	req := httptest.NewRequest(http.MethodPost, c.path, strings.NewReader(c.body)).WithContext(ctx)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

type sseEvent struct {
	name string
	data map[string]any
}

func parseEvents(t *testing.T, body string) []sseEvent {
	t.Helper()
	var events []sseEvent
	for _, block := range strings.Split(strings.TrimSpace(body), "\n\n") {
		lines := strings.Split(block, "\n")
		require.Len(t, lines, 2)
		var data map[string]any
		require.NoError(t, json.Unmarshal([]byte(strings.TrimPrefix(lines[1], "data: ")), &data))
		events = append(events, sseEvent{name: strings.TrimPrefix(lines[0], "event: "), data: data})
	}
	return events
}

func TestSendAIMessage(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	userID := uuid.NewV4()
	chatID := uuid.NewV4()
	noteID := uuid.NewV4()
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

	uc.EXPECT().SendMessage(gomock.Any(), userID, chatID, "допиши пункт", noteID, gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _ uuid.UUID, _ string, _ uuid.UUID, stream assistant.ChatStream) error {
			require.NoError(t, stream.Message(models.AIMessage{ID: uuid.NewV4(), ChatID: chatID, Role: "user", Content: "допиши пункт", CreatedAt: now}))
			require.NoError(t, stream.Delta("Сейчас"))
			require.NoError(t, stream.Message(models.AIMessage{ID: uuid.NewV4(), ChatID: chatID, Role: "assistant", CreatedAt: now,
				ToolCalls: []models.AIToolCall{{ID: "call_1", Name: "add_blocks", Arguments: "{}"}}}))
			return stream.Confirm([]models.AIToolCall{{ID: "call_1", Name: "add_blocks", Arguments: "{}"}})
		})

	rec := serveStream(t, uc, streamCall{
		path:   "/ai/chats/" + chatID.String() + "/messages",
		body:   `{"content":"допиши пункт","note_id":"` + noteID.String() + `"}`,
		userID: userID,
	})

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "text/event-stream", rec.Header().Get("Content-Type"))
	assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
	assert.Equal(t, "no", rec.Header().Get("X-Accel-Buffering"))
	assert.True(t, rec.Flushed)

	events := parseEvents(t, rec.Body.String())
	names := make([]string, 0, len(events))
	for _, e := range events {
		names = append(names, e.name)
	}
	assert.Equal(t, []string{"message", "delta", "message", "confirm", "done"}, names)
	assert.Equal(t, "user", events[0].data["role"])
	assert.Equal(t, "Сейчас", events[1].data["text"])
	assert.Equal(t, "add_blocks", events[3].data["calls"].([]any)[0].(map[string]any)["name"])
	assert.Empty(t, events[4].data)
}

func TestSendAIMessageWithoutNote(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	userID := uuid.NewV4()
	chatID := uuid.NewV4()

	uc.EXPECT().SendMessage(gomock.Any(), userID, chatID, "привет", uuid.Nil, gomock.Any()).Return(nil)

	rec := serveStream(t, uc, streamCall{path: "/ai/chats/" + chatID.String() + "/messages", body: `{"content":"привет"}`, userID: userID})
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "done", parseEvents(t, rec.Body.String())[0].name)
}

func TestSendAIMessageErrorsBeforeStream(t *testing.T) {
	userID := uuid.NewV4()
	chatID := uuid.NewV4()
	path := "/ai/chats/" + chatID.String() + "/messages"

	tests := []struct {
		err    error
		status int
		code   string
	}{
		{models.ErrValidation, http.StatusBadRequest, "validation"},
		{models.ErrAIChatNotFound, http.StatusNotFound, "chat_not_found"},
		{models.ErrAIChatBusy, http.StatusConflict, "chat_busy"},
		{models.ErrAITooManyMessages, http.StatusTooManyRequests, "too_many_messages"},
		{models.ErrAIConnectionNotFound, http.StatusUnprocessableEntity, "not_connected"},
		{models.ErrAIKeyInvalid, http.StatusUnprocessableEntity, "key_invalid"},
		{models.ErrAINoCredits, http.StatusPaymentRequired, "no_credits"},
		{models.ErrAIRateLimited, http.StatusTooManyRequests, "provider_rate_limited"},
		{models.ErrAIProviderDown, http.StatusBadGateway, "provider_down"},
		{models.ErrAITimeout, http.StatusGatewayTimeout, "timeout"},
		{errBroken, http.StatusInternalServerError, "internal"},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			uc.EXPECT().SendMessage(gomock.Any(), userID, chatID, "привет", uuid.Nil, gomock.Any()).Return(tt.err)

			rec := serveStream(t, uc, streamCall{path: path, body: `{"content":"привет"}`, userID: userID})
			assert.Equal(t, tt.status, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

			var body map[string]string
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, tt.code, body["error"])
			assert.NotEmpty(t, body["message"])
		})
	}
}

func TestSendAIMessageErrorAfterStart(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	userID := uuid.NewV4()
	chatID := uuid.NewV4()

	uc.EXPECT().SendMessage(gomock.Any(), userID, chatID, "привет", uuid.Nil, gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _ uuid.UUID, _ string, _ uuid.UUID, stream assistant.ChatStream) error {
			require.NoError(t, stream.Delta("При"))
			return models.ErrAINoCredits
		})

	rec := serveStream(t, uc, streamCall{path: "/ai/chats/" + chatID.String() + "/messages", body: `{"content":"привет"}`, userID: userID})
	assert.Equal(t, http.StatusOK, rec.Code)

	events := parseEvents(t, rec.Body.String())
	require.Len(t, events, 2)
	assert.Equal(t, "error", events[1].name)
	assert.Equal(t, "no_credits", events[1].data["error"])
}

func TestSendAIMessageClientGone(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	userID := uuid.NewV4()
	chatID := uuid.NewV4()
	ctx, cancel := context.WithCancel(context.Background())

	uc.EXPECT().SendMessage(gomock.Any(), userID, chatID, "привет", uuid.Nil, gomock.Any()).
		DoAndReturn(func(context.Context, uuid.UUID, uuid.UUID, string, uuid.UUID, assistant.ChatStream) error {
			cancel()
			return context.Canceled
		})

	rec := serveStream(t, uc, streamCall{path: "/ai/chats/" + chatID.String() + "/messages", body: `{"content":"привет"}`, userID: userID, ctx: ctx})
	assert.Empty(t, rec.Body.String())
}

func TestSendAIMessageBadRequest(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	userID := uuid.NewV4()
	chatID := uuid.NewV4().String()

	tests := []struct {
		name   string
		call   streamCall
		status int
	}{
		{"no user", streamCall{path: "/ai/chats/" + chatID + "/messages", body: `{"content":"привет"}`}, http.StatusUnauthorized},
		{"bad chat id", streamCall{path: "/ai/chats/bad/messages", body: `{"content":"привет"}`, userID: userID}, http.StatusBadRequest},
		{"bad json", streamCall{path: "/ai/chats/" + chatID + "/messages", body: `{`, userID: userID}, http.StatusBadRequest},
		{"bad note id", streamCall{path: "/ai/chats/" + chatID + "/messages", body: `{"content":"привет","note_id":"bad"}`, userID: userID}, http.StatusBadRequest},
		{"confirm no user", streamCall{path: "/ai/chats/" + chatID + "/confirm", body: `{"approve":true}`}, http.StatusUnauthorized},
		{"confirm bad json", streamCall{path: "/ai/chats/" + chatID + "/confirm", body: `[]`, userID: userID}, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serveStream(t, uc, tt.call)
			assert.Equal(t, tt.status, rec.Code)
			if tt.status == http.StatusBadRequest {
				assert.Contains(t, rec.Body.String(), "Неверный запрос")
			}
		})
	}
}

func TestConfirmAITools(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	userID := uuid.NewV4()
	chatID := uuid.NewV4()
	path := "/ai/chats/" + chatID.String() + "/confirm"

	uc.EXPECT().ConfirmTools(gomock.Any(), userID, chatID, true, gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _ uuid.UUID, _ bool, stream assistant.ChatStream) error {
			return stream.Message(models.AIMessage{ID: uuid.NewV4(), ChatID: chatID, Role: "tool", Content: "Добавлено", ToolCallID: "call_1"})
		})
	uc.EXPECT().ConfirmTools(gomock.Any(), userID, chatID, false, gomock.Any()).Return(models.ErrAINothingToConfirm)

	rec := serveStream(t, uc, streamCall{path: path, body: `{"approve":true}`, userID: userID})
	events := parseEvents(t, rec.Body.String())
	require.Len(t, events, 2)
	assert.Equal(t, "call_1", events[0].data["tool_call_id"])
	assert.Equal(t, "done", events[1].name)

	rec = serveStream(t, uc, streamCall{path: path, body: `{"approve":false}`, userID: userID})
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Contains(t, rec.Body.String(), "nothing_to_confirm")
}

type brokenWriter struct {
	http.ResponseWriter
}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("connection reset") }

func TestSSEWriteError(t *testing.T) {
	s := newSSE(brokenWriter{httptest.NewRecorder()})
	assert.Error(t, s.Delta("x"))
	assert.Error(t, s.event("done", &doneEvent))
}
