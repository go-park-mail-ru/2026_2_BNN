package delivery

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"bnn/internal/models"
	"bnn/internal/pkg/assistant/delivery/http/api"
	"bnn/internal/pkg/utils/ctxutil"
	"bnn/internal/pkg/utils/httpjson"

	"github.com/gorilla/mux"
	"github.com/mailru/easyjson"
	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
)

type streamError struct {
	err     error
	status  int
	code    api.AIStreamErrorError
	message string
}

var errBadRequest = errors.New("bad ai chat request")

var streamErrors = []streamError{
	{errBadRequest, http.StatusBadRequest, api.Validation, "Неверный запрос"},
	{models.ErrValidation, http.StatusBadRequest, api.Validation, "Сообщение пустое или слишком длинное"},
	{models.ErrAIChatNotFound, http.StatusNotFound, api.ChatNotFound, "Чат не найден"},
	{models.ErrAIChatBusy, http.StatusConflict, api.ChatBusy, "ИИ ещё отвечает на прошлое сообщение"},
	{models.ErrAINothingToConfirm, http.StatusConflict, api.NothingToConfirm, "Подтверждать нечего"},
	{models.ErrAITooManyMessages, http.StatusTooManyRequests, api.TooManyMessages, "Слишком много сообщений подряд. Подождите минуту"},
	{models.ErrAIConnectionNotFound, http.StatusUnprocessableEntity, api.NotConnected, "Провайдер этого чата не подключён"},
	{models.ErrAIProviderNotFound, http.StatusUnprocessableEntity, api.NotConnected, "Провайдер этого чата не подключён"},
	{models.ErrAIKeyInvalid, http.StatusUnprocessableEntity, api.KeyInvalid, "Ключ не подходит. Подключите провайдера заново"},
	{models.ErrAIRequestRejected, http.StatusUnprocessableEntity, api.RequestRejected, "Провайдер отклонил запрос. Проверьте модель в настройках"},
	{models.ErrAINoCredits, http.StatusPaymentRequired, api.NoCredits, "На ключе закончились деньги"},
	{models.ErrAIRateLimited, http.StatusTooManyRequests, api.ProviderRateLimited, "Провайдер просит подождать. Попробуйте чуть позже"},
	{models.ErrAIProviderDown, http.StatusBadGateway, api.ProviderDown, "Провайдер сейчас не отвечает"},
	{models.ErrAITimeout, http.StatusGatewayTimeout, api.Timeout, "Ответ занял слишком много времени"},
}

var doneEvent = easyjson.RawMessage("{}")

var internalStreamError = streamError{status: http.StatusInternalServerError, code: api.Internal, message: "Что-то пошло не так"}

type sse struct {
	w       http.ResponseWriter
	rc      *http.ResponseController
	started bool
}

func newSSE(w http.ResponseWriter) *sse {
	return &sse{w: w, rc: http.NewResponseController(w)}
}

func (s *sse) Message(msg models.AIMessage) error {
	return s.event("message", toAPIMessage(msg))
}

func (s *sse) Delta(text string) error {
	return s.event("delta", api.AIDeltaEvent{Text: text})
}

func (s *sse) Confirm(calls []models.AIToolCall) error {
	return s.event("confirm", api.AIConfirmEvent{Calls: lo.Map(calls, func(c models.AIToolCall, _ int) api.AIToolCall {
		return api.AIToolCall{Id: c.ID, Name: c.Name, Arguments: c.Arguments}
	})})
}

func (s *sse) event(name string, data easyjson.Marshaler) error {
	payload, err := easyjson.Marshal(data)
	if err != nil {
		return err
	}

	if !s.started {
		s.started = true
		header := s.w.Header()
		header.Set("Content-Type", "text/event-stream")
		header.Set("Cache-Control", "no-cache")
		header.Set("X-Accel-Buffering", "no")
		s.w.WriteHeader(http.StatusOK)
	}

	if _, err := fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", name, payload); err != nil {
		return err
	}

	return s.rc.Flush()
}

func (s *sse) finish(r *http.Request, err error) {
	if err == nil {
		_ = s.event("done", &doneEvent)
		return
	}
	if r.Context().Err() != nil {
		slog.InfoContext(r.Context(), "AI chat client went away", "error", err)
		return
	}

	known, ok := lo.Find(streamErrors, func(e streamError) bool { return errors.Is(err, e.err) })
	if !ok {
		slog.ErrorContext(r.Context(), "AI chat failed", "error", err)
		known = internalStreamError
	}
	body := api.AIStreamError{Error: known.code, Message: known.message}

	if s.started {
		_ = s.event("error", body)
		return
	}

	httpjson.Write(s.w, r, known.status, body)
}

func (h *Handler) SendAIMessage(w http.ResponseWriter, r *http.Request) {
	userID, chatID, ok := streamIDs(w, r)
	if !ok {
		return
	}

	var body api.AISendMessageRequest
	if err := easyjson.UnmarshalFromReader(r.Body, &body); err != nil {
		newSSE(w).finish(r, fmt.Errorf("%w: %w", errBadRequest, err))
		return
	}

	noteID := uuid.Nil
	if body.NoteId != nil {
		noteID = *body.NoteId
	}

	stream := newSSE(w)
	stream.finish(r, h.uc.SendMessage(r.Context(), userID, chatID, body.Content, noteID, stream))
}

func (h *Handler) ConfirmAITools(w http.ResponseWriter, r *http.Request) {
	userID, chatID, ok := streamIDs(w, r)
	if !ok {
		return
	}

	var body api.AIConfirmRequest
	if err := easyjson.UnmarshalFromReader(r.Body, &body); err != nil {
		newSSE(w).finish(r, fmt.Errorf("%w: %w", errBadRequest, err))
		return
	}

	stream := newSSE(w)
	stream.finish(r, h.uc.ConfirmTools(r.Context(), userID, chatID, body.Approve, stream))
}

func streamIDs(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	userID, ok := ctxutil.GetUserID(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return uuid.Nil, uuid.Nil, false
	}

	chatID, err := uuid.FromString(mux.Vars(r)["chat_id"])
	if err != nil {
		newSSE(w).finish(r, fmt.Errorf("%w: invalid chat id", errBadRequest))
		return uuid.Nil, uuid.Nil, false
	}

	return userID, chatID, true
}
