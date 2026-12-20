package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/aitools"
	"bnn/internal/pkg/assistant"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

type agentTest struct {
	testDeps
	chat   models.AIChat
	saved  []models.AIMessage
	runs   []string
	stream *fakeStream
}

type fakeStream struct {
	messages []models.AIMessage
	deltas   []string
	confirm  []models.AIToolCall
	failOn   string
}

var errStream = errors.New("client is gone")

func (s *fakeStream) Message(msg models.AIMessage) error {
	if s.failOn == "message" {
		return errStream
	}
	s.messages = append(s.messages, msg)
	return nil
}

func (s *fakeStream) Delta(text string) error {
	if s.failOn == "delta" {
		return errStream
	}
	s.deltas = append(s.deltas, text)
	return nil
}

func (s *fakeStream) Confirm(calls []models.AIToolCall) error {
	s.confirm = calls
	return nil
}

func newAgentTest(t *testing.T, fullAccess bool) *agentTest {
	a := &agentTest{chat: models.AIChat{ID: uuid.NewV4(), UserID: uuid.NewV4(), Provider: "openai", FullAccess: fullAccess}, stream: &fakeStream{}}
	a.testDeps = newTestUsecase(t,
		aitools.Tool{Name: "get_note", ReadOnly: true, Run: a.tool("# План")},
		aitools.Tool{Name: "add_blocks", Run: a.tool("Добавлено блоков: 1")},
		aitools.Tool{Name: "broken", ReadOnly: true, Run: func(context.Context, uuid.UUID, json.RawMessage) (string, error) {
			return "", errors.New("заметка не найдена")
		}},
	)
	a.repo.EXPECT().AddMessage(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, m models.AIMessage) (models.AIMessage, error) {
			a.saved = append(a.saved, m)
			return m, nil
		}).AnyTimes()
	return a
}

func (a *agentTest) tool(result string) func(context.Context, uuid.UUID, json.RawMessage) (string, error) {
	return func(_ context.Context, userID uuid.UUID, args json.RawMessage) (string, error) {
		a.runs = append(a.runs, userID.String()+" "+string(args))
		return result, nil
	}
}

func (a *agentTest) expectChat(history ...models.AIMessage) {
	a.repo.EXPECT().ReadChat(gomock.Any(), a.chat.UserID, a.chat.ID).Return(a.chat, nil)
	a.repo.EXPECT().ReadMessages(gomock.Any(), a.chat.ID).Return(history, nil)
}

func (a *agentTest) expectKey() {
	sealed := a.box.Seal([]byte("sk-real-key"), keyContext(a.chat.UserID, "openai"))
	a.repo.EXPECT().ReadConnectionKey(gomock.Any(), a.chat.UserID, "openai").Return("gpt-6-luna", sealed, nil)
}

func (a *agentTest) expectReplies(replies ...models.AIMessage) *[]assistant.CompletionRequest {
	var requests []assistant.CompletionRequest
	for _, reply := range replies {
		a.model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, req assistant.CompletionRequest, onText func(string) error) (models.AIMessage, error) {
				requests = append(requests, req)
				if reply.Content != "" {
					if err := onText(reply.Content); err != nil {
						return models.AIMessage{}, err
					}
				}
				return reply, nil
			})
	}
	return &requests
}

func (a *agentTest) roles() []string {
	roles := make([]string, 0, len(a.saved))
	for _, m := range a.saved {
		roles = append(roles, m.Role)
	}
	return roles
}

func text(content string) models.AIMessage {
	return models.AIMessage{Role: "assistant", Content: content}
}

func calls(calls ...models.AIToolCall) models.AIMessage {
	return models.AIMessage{Role: "assistant", ToolCalls: calls}
}

func call(id, name string) models.AIToolCall {
	return models.AIToolCall{ID: id, Name: name, Arguments: `{"note_id":"n1"}`}
}

func TestSendMessageText(t *testing.T) {
	a := newAgentTest(t, false)
	noteID := uuid.NewV4()
	a.expectChat()
	a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, "Что у меня в заметке План?").Return(nil)
	a.expectKey()
	a.notes.EXPECT().GetNote(gomock.Any(), a.chat.UserID, noteID).Return(models.Note{ID: noteID, Title: "План"}, nil)
	requests := a.expectReplies(text("Там три задачи."))

	err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "  Что у меня в заметке План?\nи ещё вопрос  ", noteID, a.stream)
	require.NoError(t, err)

	assert.Equal(t, []string{"user", "assistant"}, a.roles())
	assert.Equal(t, a.saved, a.stream.messages)
	assert.Equal(t, "Что у меня в заметке План?\nи ещё вопрос", a.saved[0].Content)
	assert.Equal(t, a.chat.ID, a.saved[1].ChatID)
	assert.NotEqual(t, uuid.Nil, a.saved[1].ID)
	assert.Equal(t, []string{"Там три задачи."}, a.stream.deltas)
	assert.Nil(t, a.stream.confirm)
	assert.Equal(t, []string{"openai ok"}, a.metrics.requests)
	assert.Equal(t, []int{1}, a.metrics.rounds)

	req := (*requests)[0]
	assert.Equal(t, "https://api.openai.com/v1", req.BaseURL)
	assert.Equal(t, "sk-real-key", req.APIKey)
	assert.Equal(t, "gpt-6-luna", req.Model)
	assert.Len(t, req.Tools, 3)
	assert.True(t, strings.HasPrefix(req.System, aitools.Instructions))
	assert.Contains(t, req.System, "«План» (id "+noteID.String()+")")
	assert.Equal(t, []string{"user"}, []string{req.Messages[0].Role})
}

func TestSendMessageReadToolRunsWithoutAsking(t *testing.T) {
	a := newAgentTest(t, false)
	a.expectChat()
	a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
	a.expectKey()
	requests := a.expectReplies(calls(call("c1", "get_note")), text("В плане три задачи."))

	err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "что в плане?", uuid.Nil, a.stream)
	require.NoError(t, err)

	assert.Equal(t, []string{"user", "assistant", "tool", "assistant"}, a.roles())
	assert.Equal(t, "# План", a.saved[2].Content)
	assert.Equal(t, "c1", a.saved[2].ToolCallID)
	assert.Equal(t, []string{a.chat.UserID.String() + ` {"note_id":"n1"}`}, a.runs)
	assert.Len(t, (*requests)[1].Messages, 3)
	assert.Equal(t, aitools.Instructions+"\nСейчас 2026-12-19T09:30:00Z (UTC).", (*requests)[0].System)
	assert.Equal(t, []string{"get_note ok"}, a.metrics.tools)
	assert.Equal(t, []int{2}, a.metrics.rounds)
}

func TestSendMessageWriteToolWaitsForConfirmation(t *testing.T) {
	a := newAgentTest(t, false)
	a.expectChat()
	a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
	a.expectKey()
	a.expectReplies(calls(call("c1", "get_note"), call("c2", "add_blocks")))

	err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "допиши пункт", uuid.Nil, a.stream)
	require.NoError(t, err)

	assert.Equal(t, []string{"user", "assistant"}, a.roles())
	assert.Len(t, a.saved[1].ToolCalls, 2)
	assert.Equal(t, a.saved[1].ToolCalls, a.stream.confirm)
	assert.Empty(t, a.runs)
}

func TestSendMessageWriteToolWithFullAccess(t *testing.T) {
	a := newAgentTest(t, true)
	a.expectChat()
	a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
	a.expectKey()
	a.expectReplies(calls(call("c2", "add_blocks")), text("Добавил."))

	err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "допиши пункт", uuid.Nil, a.stream)
	require.NoError(t, err)

	assert.Equal(t, []string{"user", "assistant", "tool", "assistant"}, a.roles())
	assert.Equal(t, "Добавлено блоков: 1", a.saved[2].Content)
	assert.Len(t, a.runs, 1)
}

func TestSendMessageRejectsPendingActions(t *testing.T) {
	a := newAgentTest(t, false)
	pending := calls(call("c2", "add_blocks"))
	a.expectChat(models.AIMessage{Role: "user", Content: "допиши"}, pending)
	a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
	a.expectKey()
	requests := a.expectReplies(text("Хорошо, не буду."))

	err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "нет, не надо", uuid.Nil, a.stream)
	require.NoError(t, err)

	assert.Equal(t, []string{"tool", "user", "assistant"}, a.roles())
	assert.Equal(t, rejectedResult, a.saved[0].Content)
	assert.Equal(t, "c2", a.saved[0].ToolCallID)
	assert.Empty(t, a.runs)
	assert.Len(t, (*requests)[0].Messages, 4)
}

func TestSendMessageToolProblems(t *testing.T) {
	a := newAgentTest(t, false)
	a.expectChat()
	a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
	a.expectKey()
	a.expectReplies(calls(call("c1", "broken"), call("c2", "delete_everything")), text("Не получилось."))

	err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "что в плане?", uuid.Nil, a.stream)
	require.NoError(t, err)

	assert.Equal(t, "Ошибка: заметка не найдена", a.saved[2].Content)
	assert.Equal(t, unknownTool, a.saved[3].Content)
	assert.Equal(t, []string{"broken error", "unknown error"}, a.metrics.tools)
}

func TestSendMessageTooManyRounds(t *testing.T) {
	a := newAgentTest(t, false)
	a.expectChat()
	a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
	a.expectKey()
	a.model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return(calls(call("c1", "get_note")), nil).Times(maxRounds)

	err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "что в плане?", uuid.Nil, a.stream)
	require.NoError(t, err)

	assert.Len(t, a.runs, maxRounds)
	assert.Equal(t, tooManyRounds, a.saved[len(a.saved)-1].Content)
	assert.Equal(t, []int{maxRounds}, a.metrics.rounds)
}

func TestSendMessageOpenNoteUnavailable(t *testing.T) {
	a := newAgentTest(t, false)
	noteID := uuid.NewV4()
	a.expectChat()
	a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
	a.expectKey()
	a.notes.EXPECT().GetNote(gomock.Any(), a.chat.UserID, noteID).Return(models.Note{}, models.ErrNoteNotFound)
	requests := a.expectReplies(text("Привет!"))

	err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "привет", noteID, a.stream)
	require.NoError(t, err)
	assert.Equal(t, aitools.Instructions+"\nСейчас 2026-12-19T09:30:00Z (UTC).", (*requests)[0].System)
}

func TestSendMessageUntitledOpenNote(t *testing.T) {
	a := newAgentTest(t, false)
	noteID := uuid.NewV4()
	a.expectChat()
	a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
	a.expectKey()
	a.notes.EXPECT().GetNote(gomock.Any(), a.chat.UserID, noteID).Return(models.Note{ID: noteID}, nil)
	requests := a.expectReplies(text("Привет!"))

	err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "привет", noteID, a.stream)
	require.NoError(t, err)
	assert.Contains(t, (*requests)[0].System, "«"+untitledNote+"»")
}

func TestConfirmTools(t *testing.T) {
	pending := []models.AIMessage{{Role: "user", Content: "допиши"}, calls(call("c1", "get_note"), call("c2", "add_blocks"))}

	t.Run("approve", func(t *testing.T) {
		a := newAgentTest(t, false)
		a.expectChat(pending...)
		a.expectKey()
		requests := a.expectReplies(text("Добавил."))

		err := a.uc.ConfirmTools(context.Background(), a.chat.UserID, a.chat.ID, true, a.stream)
		require.NoError(t, err)

		assert.Equal(t, []string{"tool", "tool", "assistant"}, a.roles())
		assert.Equal(t, a.saved, a.stream.messages)
		assert.Len(t, a.runs, 2)
		assert.Equal(t, "Добавлено блоков: 1", a.saved[1].Content)
		assert.Len(t, (*requests)[0].Messages, 4)
	})

	t.Run("reject", func(t *testing.T) {
		a := newAgentTest(t, false)
		a.expectChat(pending...)
		a.expectKey()
		a.expectReplies(text("Хорошо."))

		err := a.uc.ConfirmTools(context.Background(), a.chat.UserID, a.chat.ID, false, a.stream)
		require.NoError(t, err)

		assert.Equal(t, []string{"tool", "tool", "assistant"}, a.roles())
		assert.Equal(t, rejectedResult, a.saved[0].Content)
		assert.Empty(t, a.runs)
	})

	t.Run("nothing to confirm", func(t *testing.T) {
		a := newAgentTest(t, false)
		a.expectChat(models.AIMessage{Role: "user", Content: "привет"}, text("Привет!"))

		err := a.uc.ConfirmTools(context.Background(), a.chat.UserID, a.chat.ID, true, a.stream)
		assert.ErrorIs(t, err, models.ErrAINothingToConfirm)
	})

	t.Run("empty chat", func(t *testing.T) {
		a := newAgentTest(t, false)
		a.expectChat()

		err := a.uc.ConfirmTools(context.Background(), a.chat.UserID, a.chat.ID, true, a.stream)
		assert.ErrorIs(t, err, models.ErrAINothingToConfirm)
	})
}

func TestSendMessageErrors(t *testing.T) {
	errDB := errors.New("db is down")

	t.Run("empty text", func(t *testing.T) {
		a := newAgentTest(t, false)
		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "   ", uuid.Nil, a.stream)
		assert.ErrorIs(t, err, models.ErrValidation)
	})

	t.Run("long text", func(t *testing.T) {
		a := newAgentTest(t, false)
		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, strings.Repeat("я", maxMessageLength+1), uuid.Nil, a.stream)
		assert.ErrorIs(t, err, models.ErrValidation)
	})

	t.Run("foreign chat", func(t *testing.T) {
		a := newAgentTest(t, false)
		a.repo.EXPECT().ReadChat(gomock.Any(), a.chat.UserID, a.chat.ID).Return(models.AIChat{}, models.ErrAIChatNotFound)

		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "привет", uuid.Nil, a.stream)
		assert.ErrorIs(t, err, models.ErrAIChatNotFound)
	})

	t.Run("history error", func(t *testing.T) {
		a := newAgentTest(t, false)
		a.repo.EXPECT().ReadChat(gomock.Any(), a.chat.UserID, a.chat.ID).Return(a.chat, nil)
		a.repo.EXPECT().ReadMessages(gomock.Any(), a.chat.ID).Return(nil, errDB)

		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "привет", uuid.Nil, a.stream)
		assert.ErrorIs(t, err, errDB)
	})

	t.Run("touch error", func(t *testing.T) {
		a := newAgentTest(t, false)
		a.expectChat()
		a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(errDB)

		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "привет", uuid.Nil, a.stream)
		assert.ErrorIs(t, err, errDB)
	})

	t.Run("provider disconnected", func(t *testing.T) {
		a := newAgentTest(t, false)
		a.expectChat()
		a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
		a.repo.EXPECT().ReadConnectionKey(gomock.Any(), a.chat.UserID, "openai").Return("", nil, models.ErrAIConnectionNotFound)

		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "привет", uuid.Nil, a.stream)
		assert.ErrorIs(t, err, models.ErrAIConnectionNotFound)
	})

	t.Run("key does not decrypt", func(t *testing.T) {
		a := newAgentTest(t, false)
		a.expectChat()
		a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
		a.repo.EXPECT().ReadConnectionKey(gomock.Any(), a.chat.UserID, "openai").Return("gpt-6-luna", []byte("garbage"), nil)

		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "привет", uuid.Nil, a.stream)
		assert.Error(t, err)
	})

	t.Run("unknown provider in chat", func(t *testing.T) {
		a := newAgentTest(t, false)
		a.chat.Provider = "yandex"
		a.expectChat()
		a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)

		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "привет", uuid.Nil, a.stream)
		assert.ErrorIs(t, err, models.ErrAIProviderNotFound)
	})

	t.Run("provider error", func(t *testing.T) {
		a := newAgentTest(t, false)
		a.expectChat()
		a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
		a.expectKey()
		a.model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return(models.AIMessage{}, models.ErrAINoCredits)

		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "привет", uuid.Nil, a.stream)
		assert.ErrorIs(t, err, models.ErrAINoCredits)
		assert.Equal(t, []string{"user"}, a.roles())
		assert.Equal(t, []string{"openai no_credits"}, a.metrics.requests)
	})

	t.Run("answer too long", func(t *testing.T) {
		a := newAgentTest(t, false)
		a.expectChat()
		a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
		a.expectKey()
		a.model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return(models.AIMessage{}, context.DeadlineExceeded)

		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "привет", uuid.Nil, a.stream)
		assert.ErrorIs(t, err, models.ErrAITimeout)
		assert.Equal(t, []string{"openai timeout"}, a.metrics.requests)
	})

	t.Run("client gone while streaming", func(t *testing.T) {
		a := newAgentTest(t, false)
		a.expectChat()
		a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
		a.expectKey()
		a.expectReplies(text("Привет!"))
		a.stream.failOn = "delta"

		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "привет", uuid.Nil, a.stream)
		assert.ErrorIs(t, err, errStream)
		assert.Equal(t, []string{"openai error"}, a.metrics.requests)
	})

	t.Run("client gone before answer", func(t *testing.T) {
		a := newAgentTest(t, false)
		a.expectChat()
		a.stream.failOn = "message"

		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "привет", uuid.Nil, a.stream)
		assert.ErrorIs(t, err, errStream)
		assert.Equal(t, []string{"user"}, a.roles())
	})
}

func TestChatBusy(t *testing.T) {
	a := newAgentTest(t, false)
	a.expectChat()
	a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
	a.expectKey()

	var inner error
	a.model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(context.Context, assistant.CompletionRequest, func(string) error) (models.AIMessage, error) {
			inner = a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "ещё", uuid.Nil, &fakeStream{})
			return text("Готово"), nil
		})

	err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "привет", uuid.Nil, a.stream)
	require.NoError(t, err)
	assert.ErrorIs(t, inner, models.ErrAIChatBusy)
	assert.Equal(t, []string{reasonChatBusy}, a.metrics.rejected)
	assert.Empty(t, a.uc.busy)

	confirmErr := func() error {
		release, err := a.uc.begin(a.chat.UserID, a.chat.ID)
		require.NoError(t, err)
		defer release()
		return a.uc.ConfirmTools(context.Background(), a.chat.UserID, a.chat.ID, true, a.stream)
	}()
	assert.ErrorIs(t, confirmErr, models.ErrAIChatBusy)
}

func TestTooManyMessages(t *testing.T) {
	a := newAgentTest(t, false)
	for range messageBurst {
		release, err := a.uc.begin(a.chat.UserID, uuid.NewV4())
		require.NoError(t, err)
		release()
	}

	err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "привет", uuid.Nil, a.stream)
	assert.ErrorIs(t, err, models.ErrAITooManyMessages)
	assert.Equal(t, []string{reasonRateLimit}, a.metrics.rejected)

	release, err := a.uc.begin(uuid.NewV4(), a.chat.ID)
	require.NoError(t, err)
	release()
}

func TestRequestResult(t *testing.T) {
	assert.Equal(t, "ok", requestResult(nil))
	assert.Equal(t, "key_invalid", requestResult(models.ErrAIKeyInvalid))
	assert.Equal(t, "rate_limited", requestResult(models.ErrAIRateLimited))
	assert.Equal(t, "canceled", requestResult(context.Canceled))
	assert.Equal(t, "error", requestResult(errors.New("boom")))
}

func TestSaveErrors(t *testing.T) {
	errDB := errors.New("db is down")

	newFailing := func(t *testing.T, failAt int, fullAccess bool) *agentTest {
		a := &agentTest{chat: models.AIChat{ID: uuid.NewV4(), UserID: uuid.NewV4(), Provider: "openai", FullAccess: fullAccess}, stream: &fakeStream{}}
		a.testDeps = newTestUsecase(t,
			aitools.Tool{Name: "add_blocks", Run: a.tool("ok")},
			aitools.Tool{Name: "get_note", ReadOnly: true, Run: a.tool("ok")},
		)
		count := 0
		a.repo.EXPECT().AddMessage(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, m models.AIMessage) (models.AIMessage, error) {
				count++
				if count == failAt {
					return models.AIMessage{}, errDB
				}
				return m, nil
			}).AnyTimes()
		return a
	}

	t.Run("user message", func(t *testing.T) {
		a := newFailing(t, 1, false)
		a.expectChat()

		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "привет", uuid.Nil, a.stream)
		assert.ErrorIs(t, err, errDB)
	})

	t.Run("rejecting pending", func(t *testing.T) {
		a := newFailing(t, 1, false)
		a.expectChat(calls(call("c1", "add_blocks")))

		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "нет", uuid.Nil, a.stream)
		assert.ErrorIs(t, err, errDB)
	})

	t.Run("reply", func(t *testing.T) {
		a := newFailing(t, 2, false)
		a.expectChat()
		a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
		a.expectKey()
		a.expectReplies(text("привет"))

		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "привет", uuid.Nil, a.stream)
		assert.ErrorIs(t, err, errDB)
	})

	t.Run("tool result", func(t *testing.T) {
		a := newFailing(t, 3, true)
		a.expectChat()
		a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
		a.expectKey()
		a.expectReplies(calls(call("c1", "add_blocks")))

		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "допиши", uuid.Nil, a.stream)
		assert.ErrorIs(t, err, errDB)
	})

	t.Run("confirm", func(t *testing.T) {
		a := newFailing(t, 1, false)
		a.expectChat(calls(call("c1", "add_blocks")))

		err := a.uc.ConfirmTools(context.Background(), a.chat.UserID, a.chat.ID, true, a.stream)
		assert.ErrorIs(t, err, errDB)
	})

	t.Run("confirm loads chat", func(t *testing.T) {
		a := newFailing(t, 1, false)
		a.repo.EXPECT().ReadChat(gomock.Any(), a.chat.UserID, a.chat.ID).Return(models.AIChat{}, models.ErrAIChatNotFound)

		err := a.uc.ConfirmTools(context.Background(), a.chat.UserID, a.chat.ID, true, a.stream)
		assert.ErrorIs(t, err, models.ErrAIChatNotFound)
	})

	t.Run("stop message", func(t *testing.T) {
		a := newFailing(t, 2+2*maxRounds, false)
		a.expectChat()
		a.repo.EXPECT().TouchChat(gomock.Any(), a.chat.ID, gomock.Any()).Return(nil)
		a.expectKey()
		a.model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).Return(calls(call("c1", "get_note")), nil).Times(maxRounds)

		err := a.uc.SendMessage(context.Background(), a.chat.UserID, a.chat.ID, "что в плане?", uuid.Nil, a.stream)
		assert.ErrorIs(t, err, errDB)
	})
}

func TestSetChatFullAccess(t *testing.T) {
	d := newTestUsecase(t)
	userID := uuid.NewV4()
	chatID := uuid.NewV4()
	chat := models.AIChat{ID: chatID, UserID: userID, FullAccess: true}
	d.repo.EXPECT().SetChatFullAccess(gomock.Any(), userID, chatID, true).Return(chat, nil)

	got, err := d.uc.SetChatFullAccess(context.Background(), userID, chatID, true)
	require.NoError(t, err)
	assert.Equal(t, chat, got)
}

func TestLastMessages(t *testing.T) {
	user := models.AIMessage{Role: "user"}
	tool := models.AIMessage{Role: "tool"}

	short := []models.AIMessage{user, text("a")}
	assert.Equal(t, short, lastMessages(short))

	long := append([]models.AIMessage{user}, make([]models.AIMessage, maxHistory+5)...)
	for i := 1; i < len(long); i++ {
		long[i] = tool
	}
	got := lastMessages(long)
	assert.Len(t, got, len(long))
	assert.Equal(t, "user", got[0].Role)

	mixed := make([]models.AIMessage, 0, maxHistory+10)
	for range maxHistory + 10 {
		mixed = append(mixed, user, text("ответ"))
	}
	got = lastMessages(mixed)
	assert.Equal(t, "user", got[0].Role)
	assert.LessOrEqual(t, len(got), maxHistory+1)
}

func TestAutoTitle(t *testing.T) {
	assert.Equal(t, "Купить молоко", autoTitle("Купить молоко\nи хлеб"))
	assert.Equal(t, strings.Repeat("я", autoTitleLength)+"…", autoTitle(strings.Repeat("я", autoTitleLength+10)))
}

func TestPendingCalls(t *testing.T) {
	request := calls(call("c1", "get_note"), call("c2", "add_blocks"))
	answer := func(id string) models.AIMessage { return models.AIMessage{Role: "tool", ToolCallID: id} }

	tests := []struct {
		name    string
		history []models.AIMessage
		want    []models.AIToolCall
	}{
		{"empty", nil, nil},
		{"no calls", []models.AIMessage{{Role: "user"}, text("Привет")}, nil},
		{"all waiting", []models.AIMessage{{Role: "user"}, request}, request.ToolCalls},
		{"one answered", []models.AIMessage{{Role: "user"}, request, answer("c1")}, []models.AIToolCall{call("c2", "add_blocks")}},
		{"all answered", []models.AIMessage{{Role: "user"}, request, answer("c2"), answer("c1"), text("Готово")}, []models.AIToolCall{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, pendingCalls(tt.history))
		})
	}
}

func TestCompletionRequestReasoning(t *testing.T) {
	for provider, want := range map[string]bool{"deepseek": true, "openai": false} {
		t.Run(provider, func(t *testing.T) {
			a := newAgentTest(t, false)
			a.chat.Provider = provider
			sealed := a.box.Seal([]byte("sk-real-key"), keyContext(a.chat.UserID, provider))
			a.repo.EXPECT().ReadConnectionKey(gomock.Any(), a.chat.UserID, provider).Return("model", sealed, nil)

			req, err := a.uc.completionRequest(context.Background(), a.chat, uuid.Nil)
			require.NoError(t, err)
			assert.Equal(t, want, req.KeepReasoning)
		})
	}
}
