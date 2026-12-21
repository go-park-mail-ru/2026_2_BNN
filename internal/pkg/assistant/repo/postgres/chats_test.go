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

var (
	chatColumns    = []string{"id", "user_id", "title", "provider", "full_access", "created_at", "updated_at"}
	messageColumns = []string{"id", "chat_id", "role", "content", "reasoning", "tool_calls", "tool_call_id", "created_at"}
)

func newChat() models.AIChat {
	now := time.Now().UTC()
	return models.AIChat{ID: uuid.NewV4(), UserID: uuid.NewV4(), Title: "План", Provider: "openai", CreatedAt: now, UpdatedAt: now}
}

func chatRow(chat models.AIChat) []any {
	return []any{chat.ID.String(), chat.UserID.String(), chat.Title, chat.Provider, chat.FullAccess, chat.CreatedAt, chat.UpdatedAt}
}

func TestReadChats(t *testing.T) {
	chat := newChat()

	t.Run("ok", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readChatsQuery).WithArgs(chat.UserID).
			WillReturnRows(pgxmock.NewRows(chatColumns).AddRow(chatRow(chat)...))

		got, err := repo.ReadChats(context.Background(), chat.UserID)
		require.NoError(t, err)
		assert.Equal(t, []models.AIChat{chat}, got)
	})

	t.Run("empty", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readChatsQuery).WithArgs(chat.UserID).WillReturnRows(pgxmock.NewRows(chatColumns))

		got, err := repo.ReadChats(context.Background(), chat.UserID)
		require.NoError(t, err)
		assert.NotNil(t, got)
		assert.Empty(t, got)
	})

	t.Run("query error", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readChatsQuery).WithArgs(chat.UserID).WillReturnError(errDB)

		_, err := repo.ReadChats(context.Background(), chat.UserID)
		assert.ErrorIs(t, err, errDB)
	})

	t.Run("scan error", func(t *testing.T) {
		mock, repo := newMock(t)
		row := chatRow(chat)
		row[0] = "not uuid"
		mock.ExpectQuery(readChatsQuery).WithArgs(chat.UserID).WillReturnRows(pgxmock.NewRows(chatColumns).AddRow(row...))

		_, err := repo.ReadChats(context.Background(), chat.UserID)
		assert.Error(t, err)
	})
}

func TestReadChat(t *testing.T) {
	chat := newChat()

	t.Run("ok", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readChatQuery).WithArgs(chat.ID, chat.UserID).
			WillReturnRows(pgxmock.NewRows(chatColumns).AddRow(chatRow(chat)...))

		got, err := repo.ReadChat(context.Background(), chat.UserID, chat.ID)
		require.NoError(t, err)
		assert.Equal(t, chat, got)
	})

	t.Run("not found", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readChatQuery).WithArgs(chat.ID, chat.UserID).WillReturnError(pgx.ErrNoRows)

		_, err := repo.ReadChat(context.Background(), chat.UserID, chat.ID)
		assert.ErrorIs(t, err, models.ErrAIChatNotFound)
	})

	t.Run("error", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readChatQuery).WithArgs(chat.ID, chat.UserID).WillReturnError(errDB)

		_, err := repo.ReadChat(context.Background(), chat.UserID, chat.ID)
		assert.ErrorIs(t, err, errDB)
	})
}

func TestCreateChat(t *testing.T) {
	chat := newChat()

	t.Run("ok", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(createChatQuery).WithArgs(chat.ID, chat.UserID, chat.Title, chat.Provider).
			WillReturnRows(pgxmock.NewRows([]string{"created_at", "updated_at"}).AddRow(chat.CreatedAt, chat.UpdatedAt))

		input := chat
		input.CreatedAt, input.UpdatedAt = time.Time{}, time.Time{}
		got, err := repo.CreateChat(context.Background(), input)
		require.NoError(t, err)
		assert.Equal(t, chat, got)
	})

	t.Run("error", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(createChatQuery).WithArgs(chat.ID, chat.UserID, chat.Title, chat.Provider).WillReturnError(errDB)

		_, err := repo.CreateChat(context.Background(), chat)
		assert.ErrorIs(t, err, errDB)
	})
}

func TestRenameChat(t *testing.T) {
	chat := newChat()

	t.Run("ok", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(renameChatQuery).WithArgs(chat.ID, chat.UserID, chat.Title).
			WillReturnRows(pgxmock.NewRows(chatColumns).AddRow(chatRow(chat)...))

		got, err := repo.RenameChat(context.Background(), chat.UserID, chat.ID, chat.Title)
		require.NoError(t, err)
		assert.Equal(t, chat, got)
	})

	t.Run("not found", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(renameChatQuery).WithArgs(chat.ID, chat.UserID, chat.Title).WillReturnError(pgx.ErrNoRows)

		_, err := repo.RenameChat(context.Background(), chat.UserID, chat.ID, chat.Title)
		assert.ErrorIs(t, err, models.ErrAIChatNotFound)
	})
}

func TestDeleteChat(t *testing.T) {
	chat := newChat()

	t.Run("ok", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectExec(deleteChatQuery).WithArgs(chat.ID, chat.UserID).WillReturnResult(pgxmock.NewResult("DELETE", 1))

		assert.NoError(t, repo.DeleteChat(context.Background(), chat.UserID, chat.ID))
	})

	t.Run("not found", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectExec(deleteChatQuery).WithArgs(chat.ID, chat.UserID).WillReturnResult(pgxmock.NewResult("DELETE", 0))

		assert.ErrorIs(t, repo.DeleteChat(context.Background(), chat.UserID, chat.ID), models.ErrAIChatNotFound)
	})

	t.Run("error", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectExec(deleteChatQuery).WithArgs(chat.ID, chat.UserID).WillReturnError(errDB)

		assert.ErrorIs(t, repo.DeleteChat(context.Background(), chat.UserID, chat.ID), errDB)
	})
}

func TestReadMessages(t *testing.T) {
	chatID := uuid.NewV4()
	now := time.Now().UTC()
	user := models.AIMessage{ID: uuid.NewV4(), ChatID: chatID, Role: "user", Content: "что в заметке План?", CreatedAt: now}
	call := models.AIMessage{
		ID: uuid.NewV4(), ChatID: chatID, Role: "assistant", Reasoning: "ищу план", CreatedAt: now,
		ToolCalls: []models.AIToolCall{{ID: "call_1", Name: "search_notes", Arguments: `{"query":"План"}`, ProviderData: `{"google":{}}`}},
	}
	result := models.AIMessage{ID: uuid.NewV4(), ChatID: chatID, Role: "tool", Content: "Найдено: План", ToolCallID: "call_1", CreatedAt: now}

	t.Run("ok", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readMessagesQuery).WithArgs(chatID).WillReturnRows(pgxmock.NewRows(messageColumns).
			AddRow(user.ID.String(), chatID.String(), user.Role, user.Content, "", nil, "", now).
			AddRow(call.ID.String(), chatID.String(), call.Role, "", "ищу план",
				[]byte(`[{"id":"call_1","name":"search_notes","arguments":"{\"query\":\"План\"}","provider_data":"{\"google\":{}}"}]`), "", now).
			AddRow(result.ID.String(), chatID.String(), result.Role, result.Content, "", nil, "call_1", now))

		got, err := repo.ReadMessages(context.Background(), chatID)
		require.NoError(t, err)
		assert.Equal(t, []models.AIMessage{user, call, result}, got)
	})

	t.Run("broken tool calls", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readMessagesQuery).WithArgs(chatID).WillReturnRows(pgxmock.NewRows(messageColumns).
			AddRow(call.ID.String(), chatID.String(), call.Role, "", "", []byte(`не json`), "", now))

		_, err := repo.ReadMessages(context.Background(), chatID)
		assert.Error(t, err)
	})

	t.Run("scan error", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readMessagesQuery).WithArgs(chatID).WillReturnRows(pgxmock.NewRows(messageColumns).
			AddRow("not uuid", chatID.String(), user.Role, user.Content, "", nil, "", now))

		_, err := repo.ReadMessages(context.Background(), chatID)
		assert.Error(t, err)
	})

	t.Run("query error", func(t *testing.T) {
		mock, repo := newMock(t)
		mock.ExpectQuery(readMessagesQuery).WithArgs(chatID).WillReturnError(errDB)

		_, err := repo.ReadMessages(context.Background(), chatID)
		assert.ErrorIs(t, err, errDB)
	})
}
