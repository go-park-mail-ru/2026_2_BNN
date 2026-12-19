package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestListChats(t *testing.T) {
	d := newTestUsecase(t)
	userID := uuid.NewV4()
	chats := []models.AIChat{{ID: uuid.NewV4(), UserID: userID, Title: "План", Provider: "openai"}}

	d.repo.EXPECT().ReadChats(gomock.Any(), userID).Return(chats, nil)

	got, err := d.uc.ListChats(context.Background(), userID)
	require.NoError(t, err)
	assert.Equal(t, chats, got)
}

func TestCreateChat(t *testing.T) {
	d := newTestUsecase(t)
	userID := uuid.NewV4()

	d.repo.EXPECT().ReadConnections(gomock.Any(), userID).
		Return([]models.AIConnection{{UserID: userID, Provider: "gemini"}, {UserID: userID, Provider: "openai"}}, nil)
	d.repo.EXPECT().CreateChat(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, chat models.AIChat) (models.AIChat, error) {
			assert.NotEqual(t, uuid.Nil, chat.ID)
			return chat, nil
		})

	got, err := d.uc.CreateChat(context.Background(), userID, "openai", "  План на неделю  ")
	require.NoError(t, err)
	assert.Equal(t, userID, got.UserID)
	assert.Equal(t, "openai", got.Provider)
	assert.Equal(t, "План на неделю", got.Title)
}

func TestCreateChatErrors(t *testing.T) {
	userID := uuid.NewV4()
	errDB := errors.New("db is down")

	tests := []struct {
		name     string
		provider string
		title    string
		prepare  func(d testDeps)
		want     error
	}{
		{name: "unknown provider", provider: "yandex", want: models.ErrValidation},
		{name: "long title", provider: "openai", title: strings.Repeat("я", maxChatTitleLength+1), want: models.ErrValidation},
		{
			name: "not connected", provider: "openai",
			prepare: func(d testDeps) {
				d.repo.EXPECT().ReadConnections(gomock.Any(), userID).Return([]models.AIConnection{{Provider: "gemini"}}, nil)
			},
			want: models.ErrAIConnectionNotFound,
		},
		{
			name: "db error", provider: "openai",
			prepare: func(d testDeps) {
				d.repo.EXPECT().ReadConnections(gomock.Any(), userID).Return(nil, errDB)
			},
			want: errDB,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newTestUsecase(t)
			if tt.prepare != nil {
				tt.prepare(d)
			}

			_, err := d.uc.CreateChat(context.Background(), userID, tt.provider, tt.title)
			assert.ErrorIs(t, err, tt.want)
		})
	}
}

func TestRenameChat(t *testing.T) {
	userID := uuid.NewV4()
	chatID := uuid.NewV4()

	t.Run("ok", func(t *testing.T) {
		d := newTestUsecase(t)
		chat := models.AIChat{ID: chatID, UserID: userID, Title: "Покупки"}
		d.repo.EXPECT().RenameChat(gomock.Any(), userID, chatID, "Покупки").Return(chat, nil)

		got, err := d.uc.RenameChat(context.Background(), userID, chatID, " Покупки ")
		require.NoError(t, err)
		assert.Equal(t, chat, got)
	})

	t.Run("empty title", func(t *testing.T) {
		d := newTestUsecase(t)

		_, err := d.uc.RenameChat(context.Background(), userID, chatID, "   ")
		assert.ErrorIs(t, err, models.ErrValidation)
	})

	t.Run("long title", func(t *testing.T) {
		d := newTestUsecase(t)

		_, err := d.uc.RenameChat(context.Background(), userID, chatID, strings.Repeat("я", maxChatTitleLength+1))
		assert.ErrorIs(t, err, models.ErrValidation)
	})
}

func TestDeleteChat(t *testing.T) {
	d := newTestUsecase(t)
	userID := uuid.NewV4()
	chatID := uuid.NewV4()

	d.repo.EXPECT().DeleteChat(gomock.Any(), userID, chatID).Return(models.ErrAIChatNotFound)

	assert.ErrorIs(t, d.uc.DeleteChat(context.Background(), userID, chatID), models.ErrAIChatNotFound)
}

func TestListMessages(t *testing.T) {
	userID := uuid.NewV4()
	chatID := uuid.NewV4()

	t.Run("ok", func(t *testing.T) {
		d := newTestUsecase(t)
		messages := []models.AIMessage{{ID: uuid.NewV4(), ChatID: chatID, Role: "user", Content: "привет"}}
		d.repo.EXPECT().ReadChat(gomock.Any(), userID, chatID).Return(models.AIChat{ID: chatID, UserID: userID}, nil)
		d.repo.EXPECT().ReadMessages(gomock.Any(), chatID).Return(messages, nil)

		got, err := d.uc.ListMessages(context.Background(), userID, chatID)
		require.NoError(t, err)
		assert.Equal(t, messages, got)
	})

	t.Run("foreign chat", func(t *testing.T) {
		d := newTestUsecase(t)
		d.repo.EXPECT().ReadChat(gomock.Any(), userID, chatID).Return(models.AIChat{}, models.ErrAIChatNotFound)

		_, err := d.uc.ListMessages(context.Background(), userID, chatID)
		assert.ErrorIs(t, err, models.ErrAIChatNotFound)
	})
}
