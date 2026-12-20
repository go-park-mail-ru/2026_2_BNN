package postgres

import (
	"context"
	"testing"
	"time"

	"bnn/internal/models"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetChatFullAccess(t *testing.T) {
	chat := newChat()
	chat.FullAccess = true

	t.Run("ok", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(setChatFullAccessQuery).WithArgs(chat.ID, chat.UserID, true).
			WillReturnRows(pgxmock.NewRows(chatColumns).AddRow(chatRow(chat)...))

		got, err := repo.SetChatFullAccess(context.Background(), chat.UserID, chat.ID, true)
		require.NoError(t, err)
		assert.Equal(t, chat, got)
	})

	t.Run("not found", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(setChatFullAccessQuery).WithArgs(chat.ID, chat.UserID, false).WillReturnError(pgx.ErrNoRows)

		_, err := repo.SetChatFullAccess(context.Background(), chat.UserID, chat.ID, false)
		assert.ErrorIs(t, err, models.ErrAIChatNotFound)
	})
}

func TestReadConnectionKey(t *testing.T) {
	userID := uuid.NewV4()

	t.Run("ok", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readConnectionKeyQuery).WithArgs(userID, "openai").
			WillReturnRows(pgxmock.NewRows([]string{"model", "api_key"}).AddRow("gpt-6-luna", []byte{1, 2}))

		model, key, err := repo.ReadConnectionKey(context.Background(), userID, "openai")
		require.NoError(t, err)
		assert.Equal(t, "gpt-6-luna", model)
		assert.Equal(t, []byte{1, 2}, key)
	})

	t.Run("not connected", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readConnectionKeyQuery).WithArgs(userID, "openai").WillReturnError(pgx.ErrNoRows)

		_, _, err := repo.ReadConnectionKey(context.Background(), userID, "openai")
		assert.ErrorIs(t, err, models.ErrAIConnectionNotFound)
	})

	t.Run("error", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readConnectionKeyQuery).WithArgs(userID, "openai").WillReturnError(errDB)

		_, _, err := repo.ReadConnectionKey(context.Background(), userID, "openai")
		assert.ErrorIs(t, err, errDB)
	})
}

func TestAddMessage(t *testing.T) {
	now := time.Now().UTC()
	text := models.AIMessage{ID: uuid.NewV4(), ChatID: uuid.NewV4(), Role: "user", Content: "привет"}
	call := models.AIMessage{
		ID: uuid.NewV4(), ChatID: text.ChatID, Role: "assistant", Reasoning: "читаю заметку",
		ToolCalls: []models.AIToolCall{{ID: "call_1", Name: "get_note", Arguments: `{"note_id":"x"}`, ProviderData: `{"google":{}}`}},
	}

	t.Run("text", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(addMessageQuery).WithArgs(text.ID, text.ChatID, "user", "привет", "", []byte(nil), "").
			WillReturnRows(pgxmock.NewRows([]string{"created_at"}).AddRow(now))

		got, err := repo.AddMessage(context.Background(), text)
		require.NoError(t, err)
		assert.Equal(t, now, got.CreatedAt)
	})

	t.Run("tool calls", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(addMessageQuery).
			WithArgs(call.ID, call.ChatID, "assistant", "", "читаю заметку",
				[]byte(`[{"id":"call_1","name":"get_note","arguments":"{\"note_id\":\"x\"}","provider_data":"{\"google\":{}}"}]`), "").
			WillReturnRows(pgxmock.NewRows([]string{"created_at"}).AddRow(now))

		_, err := repo.AddMessage(context.Background(), call)
		require.NoError(t, err)
	})

	t.Run("error", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(addMessageQuery).WithArgs(text.ID, text.ChatID, "user", "привет", "", []byte(nil), "").WillReturnError(errDB)

		_, err := repo.AddMessage(context.Background(), text)
		assert.ErrorIs(t, err, errDB)
	})
}

func TestTouchChat(t *testing.T) {
	chatID := uuid.NewV4()

	t.Run("ok", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectExec(touchChatQuery).WithArgs(chatID, "План").WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		assert.NoError(t, repo.TouchChat(context.Background(), chatID, "План"))
	})

	t.Run("error", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectExec(touchChatQuery).WithArgs(chatID, "План").WillReturnError(errDB)

		assert.ErrorIs(t, repo.TouchChat(context.Background(), chatID, "План"), errDB)
	})
}
