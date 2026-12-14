package client

import (
	"context"
	"testing"
	"time"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestChats(t *testing.T) {
	ctx := context.Background()
	client, uc := newClient(t)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	userID := uuid.NewV4()
	chatID := uuid.NewV4()
	chat := models.AIChat{ID: chatID, UserID: userID, Title: "План", Provider: "openai", CreatedAt: now, UpdatedAt: now}
	messages := []models.AIMessage{
		{ID: uuid.NewV4(), ChatID: chatID, Role: "user", Content: "привет", CreatedAt: now},
		{ID: uuid.NewV4(), ChatID: chatID, Role: "assistant", CreatedAt: now,
			ToolCalls: []models.AIToolCall{{ID: "call_1", Name: "list_notes", Arguments: "{}"}}},
	}

	uc.EXPECT().ListChats(gomock.Any(), userID).Return([]models.AIChat{chat}, nil)
	list, err := client.ListChats(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, []models.AIChat{chat}, list)

	uc.EXPECT().CreateChat(gomock.Any(), userID, "openai", "План").Return(chat, nil)
	created, err := client.CreateChat(ctx, userID, "openai", "План")
	require.NoError(t, err)
	assert.Equal(t, chat, created)

	uc.EXPECT().RenameChat(gomock.Any(), userID, chatID, "План").Return(chat, nil)
	renamed, err := client.RenameChat(ctx, userID, chatID, "План")
	require.NoError(t, err)
	assert.Equal(t, chat, renamed)

	uc.EXPECT().ListMessages(gomock.Any(), userID, chatID).Return(messages, nil)
	gotMessages, err := client.ListMessages(ctx, userID, chatID)
	require.NoError(t, err)
	assert.Equal(t, messages, gotMessages)

	full := chat
	full.FullAccess = true
	uc.EXPECT().SetChatFullAccess(gomock.Any(), userID, chatID, true).Return(full, nil)
	gotFull, err := client.SetChatFullAccess(ctx, userID, chatID, true)
	require.NoError(t, err)
	assert.Equal(t, full, gotFull)

	uc.EXPECT().DeleteChat(gomock.Any(), userID, chatID).Return(nil)
	assert.NoError(t, client.DeleteChat(ctx, userID, chatID))
}

func TestChatsErrors(t *testing.T) {
	ctx := context.Background()
	client, uc := newClient(t)
	userID := uuid.NewV4()
	chatID := uuid.NewV4()

	uc.EXPECT().ListChats(gomock.Any(), userID).Return(nil, models.ErrValidation)
	_, err := client.ListChats(ctx, userID)
	assert.ErrorIs(t, err, models.ErrValidation)

	uc.EXPECT().CreateChat(gomock.Any(), userID, "openai", "").Return(models.AIChat{}, models.ErrAIConnectionNotFound)
	_, err = client.CreateChat(ctx, userID, "openai", "")
	assert.ErrorIs(t, err, models.ErrAIConnectionNotFound)

	uc.EXPECT().RenameChat(gomock.Any(), userID, chatID, "x").Return(models.AIChat{}, models.ErrAIChatNotFound)
	_, err = client.RenameChat(ctx, userID, chatID, "x")
	assert.ErrorIs(t, err, models.ErrAIChatNotFound)

	uc.EXPECT().ListMessages(gomock.Any(), userID, chatID).Return(nil, models.ErrAIChatNotFound)
	_, err = client.ListMessages(ctx, userID, chatID)
	assert.ErrorIs(t, err, models.ErrAIChatNotFound)

	uc.EXPECT().SetChatFullAccess(gomock.Any(), userID, chatID, true).Return(models.AIChat{}, models.ErrAIChatNotFound)
	_, err = client.SetChatFullAccess(ctx, userID, chatID, true)
	assert.ErrorIs(t, err, models.ErrAIChatNotFound)

	uc.EXPECT().DeleteChat(gomock.Any(), userID, chatID).Return(models.ErrAIChatNotFound)
	assert.ErrorIs(t, client.DeleteChat(ctx, userID, chatID), models.ErrAIChatNotFound)
}
