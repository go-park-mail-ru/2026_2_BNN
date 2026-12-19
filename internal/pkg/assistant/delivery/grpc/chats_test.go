package grpc

import (
	"context"
	"errors"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/assistant/delivery/grpc/gen"
	"bnn/internal/pkg/assistant/mocks"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestChats(t *testing.T) {
	ctx := context.Background()
	userID := uuid.NewV4()
	chatID := uuid.NewV4()
	chat := models.AIChat{ID: chatID, UserID: userID, Title: "План", Provider: "openai"}
	chatReq := &gen.ChatRequest{UserId: userID.String(), ChatId: chatID.String()}

	tests := []struct {
		name    string
		prepare func(uc *mocks.MockUsecase)
		call    func(h *Handler) error
		code    codes.Code
	}{
		{
			name: "list ok",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().ListChats(gomock.Any(), userID).Return([]models.AIChat{chat}, nil)
			},
			call: func(h *Handler) error {
				resp, err := h.ListChats(ctx, &gen.ListChatsRequest{UserId: userID.String()})
				if err == nil && len(resp.GetChats()) != 1 {
					return errors.New("want one chat")
				}
				return err
			},
			code: codes.OK,
		},
		{
			name:    "list bad user",
			prepare: func(uc *mocks.MockUsecase) {},
			call: func(h *Handler) error {
				_, err := h.ListChats(ctx, &gen.ListChatsRequest{UserId: "bad"})
				return err
			},
			code: codes.InvalidArgument,
		},
		{
			name: "list error",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().ListChats(gomock.Any(), userID).Return(nil, errors.New("сломалось"))
			},
			call: func(h *Handler) error {
				_, err := h.ListChats(ctx, &gen.ListChatsRequest{UserId: userID.String()})
				return err
			},
			code: codes.Internal,
		},
		{
			name: "create ok",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().CreateChat(gomock.Any(), userID, "openai", "План").Return(chat, nil)
			},
			call: func(h *Handler) error {
				_, err := h.CreateChat(ctx, &gen.CreateChatRequest{UserId: userID.String(), Provider: "openai", Title: "План"})
				return err
			},
			code: codes.OK,
		},
		{
			name:    "create bad user",
			prepare: func(uc *mocks.MockUsecase) {},
			call: func(h *Handler) error {
				_, err := h.CreateChat(ctx, &gen.CreateChatRequest{UserId: "bad"})
				return err
			},
			code: codes.InvalidArgument,
		},
		{
			name: "create not connected",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().CreateChat(gomock.Any(), userID, "openai", "").Return(models.AIChat{}, models.ErrAIConnectionNotFound)
			},
			call: func(h *Handler) error {
				_, err := h.CreateChat(ctx, &gen.CreateChatRequest{UserId: userID.String(), Provider: "openai"})
				return err
			},
			code: codes.NotFound,
		},
		{
			name: "rename ok",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().RenameChat(gomock.Any(), userID, chatID, "Новое").Return(chat, nil)
			},
			call: func(h *Handler) error {
				_, err := h.RenameChat(ctx, &gen.RenameChatRequest{UserId: userID.String(), ChatId: chatID.String(), Title: "Новое"})
				return err
			},
			code: codes.OK,
		},
		{
			name:    "rename bad chat",
			prepare: func(uc *mocks.MockUsecase) {},
			call: func(h *Handler) error {
				_, err := h.RenameChat(ctx, &gen.RenameChatRequest{UserId: userID.String(), ChatId: "bad"})
				return err
			},
			code: codes.InvalidArgument,
		},
		{
			name: "rename not found",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().RenameChat(gomock.Any(), userID, chatID, "Новое").Return(models.AIChat{}, models.ErrAIChatNotFound)
			},
			call: func(h *Handler) error {
				_, err := h.RenameChat(ctx, &gen.RenameChatRequest{UserId: userID.String(), ChatId: chatID.String(), Title: "Новое"})
				return err
			},
			code: codes.NotFound,
		},
		{
			name: "delete ok",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().DeleteChat(gomock.Any(), userID, chatID).Return(nil)
			},
			call: func(h *Handler) error {
				_, err := h.DeleteChat(ctx, chatReq)
				return err
			},
			code: codes.OK,
		},
		{
			name:    "delete bad user",
			prepare: func(uc *mocks.MockUsecase) {},
			call: func(h *Handler) error {
				_, err := h.DeleteChat(ctx, &gen.ChatRequest{UserId: "bad", ChatId: chatID.String()})
				return err
			},
			code: codes.InvalidArgument,
		},
		{
			name: "delete not found",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().DeleteChat(gomock.Any(), userID, chatID).Return(models.ErrAIChatNotFound)
			},
			call: func(h *Handler) error {
				_, err := h.DeleteChat(ctx, chatReq)
				return err
			},
			code: codes.NotFound,
		},
		{
			name: "messages ok",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().ListMessages(gomock.Any(), userID, chatID).
					Return([]models.AIMessage{{ID: uuid.NewV4(), ChatID: chatID, Role: "user", Content: "привет"}}, nil)
			},
			call: func(h *Handler) error {
				resp, err := h.ListMessages(ctx, chatReq)
				if err == nil && len(resp.GetMessages()) != 1 {
					return errors.New("want one message")
				}
				return err
			},
			code: codes.OK,
		},
		{
			name:    "messages bad chat",
			prepare: func(uc *mocks.MockUsecase) {},
			call: func(h *Handler) error {
				_, err := h.ListMessages(ctx, &gen.ChatRequest{UserId: userID.String(), ChatId: "bad"})
				return err
			},
			code: codes.InvalidArgument,
		},
		{
			name: "messages foreign chat",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().ListMessages(gomock.Any(), userID, chatID).Return(nil, models.ErrAIChatNotFound)
			},
			call: func(h *Handler) error {
				_, err := h.ListMessages(ctx, chatReq)
				return err
			},
			code: codes.NotFound,
		},
		{
			name: "full access ok",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().SetChatFullAccess(gomock.Any(), userID, chatID, true).Return(chat, nil)
			},
			call: func(h *Handler) error {
				_, err := h.SetChatFullAccess(ctx, &gen.SetChatFullAccessRequest{UserId: userID.String(), ChatId: chatID.String(), Enabled: true})
				return err
			},
			code: codes.OK,
		},
		{
			name:    "full access bad chat",
			prepare: func(uc *mocks.MockUsecase) {},
			call: func(h *Handler) error {
				_, err := h.SetChatFullAccess(ctx, &gen.SetChatFullAccessRequest{UserId: userID.String(), ChatId: "bad"})
				return err
			},
			code: codes.InvalidArgument,
		},
		{
			name: "full access not found",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().SetChatFullAccess(gomock.Any(), userID, chatID, false).Return(models.AIChat{}, models.ErrAIChatNotFound)
			},
			call: func(h *Handler) error {
				_, err := h.SetChatFullAccess(ctx, &gen.SetChatFullAccessRequest{UserId: userID.String(), ChatId: chatID.String()})
				return err
			},
			code: codes.NotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			tt.prepare(uc)

			assert.Equal(t, tt.code, status.Code(tt.call(NewHandler(uc))))
		})
	}
}
