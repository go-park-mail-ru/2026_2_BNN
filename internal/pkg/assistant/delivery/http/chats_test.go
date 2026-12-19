package delivery

import (
	"context"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/assistant/delivery/http/api"
	"bnn/internal/pkg/assistant/mocks"
	"bnn/internal/pkg/utils/ctxutil"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestListAIChats(t *testing.T) {
	userID := uuid.NewV4()
	ctx := ctxutil.WithUserID(context.Background(), userID)
	chat := models.AIChat{ID: uuid.NewV4(), UserID: userID, Title: "План", Provider: "openai", CreatedAt: time.Now().UTC()}

	t.Run("ok", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().ListChats(gomock.Any(), userID).Return([]models.AIChat{chat}, nil)

		resp, err := NewHandler(uc).ListAIChats(ctx, api.ListAIChatsRequestObject{})
		require.NoError(t, err)
		assert.Equal(t, api.ListAIChats200JSONResponse{toAPIChat(chat)}, resp)
	})

	t.Run("unauthorized", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))

		resp, err := NewHandler(uc).ListAIChats(context.Background(), api.ListAIChatsRequestObject{})
		require.NoError(t, err)
		assert.Equal(t, api.ListAIChats401Response{}, resp)
	})

	t.Run("error", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().ListChats(gomock.Any(), userID).Return(nil, errBroken)

		_, err := NewHandler(uc).ListAIChats(ctx, api.ListAIChatsRequestObject{})
		assert.ErrorIs(t, err, errBroken)
	})
}

func TestCreateAIChat(t *testing.T) {
	userID := uuid.NewV4()
	chat := models.AIChat{ID: uuid.NewV4(), UserID: userID, Title: "План", Provider: "openai"}
	req := api.CreateAIChatRequestObject{Body: &api.CreateAIChatJSONRequestBody{Provider: "openai", Title: lo.ToPtr("План")}}

	tests := []struct {
		name   string
		ctx    context.Context
		noCall bool
		err    error
		want   api.CreateAIChatResponseObject
	}{
		{name: "ok", ctx: ctxutil.WithUserID(context.Background(), userID), want: api.CreateAIChat201JSONResponse(toAPIChat(chat))},
		{name: "unauthorized", ctx: context.Background(), noCall: true, want: api.CreateAIChat401Response{}},
		{name: "validation", ctx: ctxutil.WithUserID(context.Background(), userID), err: models.ErrValidation, want: api.CreateAIChat400Response{}},
		{name: "not connected", ctx: ctxutil.WithUserID(context.Background(), userID), err: models.ErrAIConnectionNotFound, want: api.CreateAIChat422Response{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			if !tt.noCall {
				uc.EXPECT().CreateChat(gomock.Any(), userID, "openai", "План").Return(chat, tt.err)
			}

			resp, err := NewHandler(uc).CreateAIChat(tt.ctx, req)
			require.NoError(t, err)
			assert.Equal(t, tt.want, resp)
		})
	}

	t.Run("internal error", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().CreateChat(gomock.Any(), userID, "openai", "").Return(models.AIChat{}, errBroken)

		noTitle := api.CreateAIChatRequestObject{Body: &api.CreateAIChatJSONRequestBody{Provider: "openai"}}
		_, err := NewHandler(uc).CreateAIChat(ctxutil.WithUserID(context.Background(), userID), noTitle)
		assert.ErrorIs(t, err, errBroken)
	})
}

func TestRenameAIChat(t *testing.T) {
	userID := uuid.NewV4()
	chatID := uuid.NewV4()
	chat := models.AIChat{ID: chatID, UserID: userID, Title: "Покупки", Provider: "openai"}
	req := api.RenameAIChatRequestObject{ChatId: chatID, Body: &api.RenameAIChatJSONRequestBody{Title: "Покупки"}}

	tests := []struct {
		name   string
		ctx    context.Context
		noCall bool
		err    error
		want   api.RenameAIChatResponseObject
	}{
		{name: "ok", ctx: ctxutil.WithUserID(context.Background(), userID), want: api.RenameAIChat200JSONResponse(toAPIChat(chat))},
		{name: "unauthorized", ctx: context.Background(), noCall: true, want: api.RenameAIChat401Response{}},
		{name: "validation", ctx: ctxutil.WithUserID(context.Background(), userID), err: models.ErrValidation, want: api.RenameAIChat400Response{}},
		{name: "not found", ctx: ctxutil.WithUserID(context.Background(), userID), err: models.ErrAIChatNotFound, want: api.RenameAIChat404Response{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			if !tt.noCall {
				uc.EXPECT().RenameChat(gomock.Any(), userID, chatID, "Покупки").Return(chat, tt.err)
			}

			resp, err := NewHandler(uc).RenameAIChat(tt.ctx, req)
			require.NoError(t, err)
			assert.Equal(t, tt.want, resp)
		})
	}

	t.Run("internal error", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().RenameChat(gomock.Any(), userID, chatID, "Покупки").Return(models.AIChat{}, errBroken)

		_, err := NewHandler(uc).RenameAIChat(ctxutil.WithUserID(context.Background(), userID), req)
		assert.ErrorIs(t, err, errBroken)
	})
}

func TestDeleteAIChat(t *testing.T) {
	userID := uuid.NewV4()
	chatID := uuid.NewV4()
	ctx := ctxutil.WithUserID(context.Background(), userID)
	req := api.DeleteAIChatRequestObject{ChatId: chatID}

	tests := []struct {
		name string
		err  error
		want api.DeleteAIChatResponseObject
	}{
		{name: "ok", want: api.DeleteAIChat204Response{}},
		{name: "not found", err: models.ErrAIChatNotFound, want: api.DeleteAIChat404Response{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			uc.EXPECT().DeleteChat(gomock.Any(), userID, chatID).Return(tt.err)

			resp, err := NewHandler(uc).DeleteAIChat(ctx, req)
			require.NoError(t, err)
			assert.Equal(t, tt.want, resp)
		})
	}

	t.Run("unauthorized", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))

		resp, err := NewHandler(uc).DeleteAIChat(context.Background(), req)
		require.NoError(t, err)
		assert.Equal(t, api.DeleteAIChat401Response{}, resp)
	})

	t.Run("internal error", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().DeleteChat(gomock.Any(), userID, chatID).Return(errBroken)

		_, err := NewHandler(uc).DeleteAIChat(ctx, req)
		assert.ErrorIs(t, err, errBroken)
	})
}

func TestListAIMessages(t *testing.T) {
	userID := uuid.NewV4()
	chatID := uuid.NewV4()
	ctx := ctxutil.WithUserID(context.Background(), userID)
	req := api.ListAIMessagesRequestObject{ChatId: chatID}
	now := time.Now().UTC()
	messages := []models.AIMessage{
		{ID: uuid.NewV4(), ChatID: chatID, Role: "user", Content: "что в заметке План?", CreatedAt: now},
		{ID: uuid.NewV4(), ChatID: chatID, Role: "assistant", CreatedAt: now,
			ToolCalls: []models.AIToolCall{{ID: "call_1", Name: "search_notes", Arguments: `{"query":"План"}`}}},
		{ID: uuid.NewV4(), ChatID: chatID, Role: "tool", Content: "Найдено: План", ToolCallID: "call_1", CreatedAt: now},
	}

	t.Run("ok", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().ListMessages(gomock.Any(), userID, chatID).Return(messages, nil)

		resp, err := NewHandler(uc).ListAIMessages(ctx, req)
		require.NoError(t, err)

		got, ok := resp.(api.ListAIMessages200JSONResponse)
		require.True(t, ok)
		require.Len(t, got, 3)
		assert.Equal(t, api.User, got[0].Role)
		assert.Nil(t, got[0].ToolCalls)
		assert.Nil(t, got[0].ToolCallId)
		assert.Equal(t, []api.AIToolCall{{Id: "call_1", Name: "search_notes", Arguments: `{"query":"План"}`}}, *got[1].ToolCalls)
		assert.Equal(t, "call_1", *got[2].ToolCallId)
	})

	t.Run("not found", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().ListMessages(gomock.Any(), userID, chatID).Return(nil, models.ErrAIChatNotFound)

		resp, err := NewHandler(uc).ListAIMessages(ctx, req)
		require.NoError(t, err)
		assert.Equal(t, api.ListAIMessages404Response{}, resp)
	})

	t.Run("unauthorized", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))

		resp, err := NewHandler(uc).ListAIMessages(context.Background(), req)
		require.NoError(t, err)
		assert.Equal(t, api.ListAIMessages401Response{}, resp)
	})

	t.Run("internal error", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().ListMessages(gomock.Any(), userID, chatID).Return(nil, errBroken)

		_, err := NewHandler(uc).ListAIMessages(ctx, req)
		assert.ErrorIs(t, err, errBroken)
	})
}

func TestSetAIChatFullAccess(t *testing.T) {
	userID := uuid.NewV4()
	chatID := uuid.NewV4()
	ctx := ctxutil.WithUserID(context.Background(), userID)
	chat := models.AIChat{ID: chatID, UserID: userID, Provider: "openai", FullAccess: true}
	req := api.SetAIChatFullAccessRequestObject{ChatId: chatID, Body: &api.SetAIChatFullAccessJSONRequestBody{Enabled: true}}

	t.Run("ok", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().SetChatFullAccess(gomock.Any(), userID, chatID, true).Return(chat, nil)

		resp, err := NewHandler(uc).SetAIChatFullAccess(ctx, req)
		require.NoError(t, err)
		assert.Equal(t, api.SetAIChatFullAccess200JSONResponse(toAPIChat(chat)), resp)
		assert.True(t, resp.(api.SetAIChatFullAccess200JSONResponse).FullAccess)
	})

	t.Run("not found", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().SetChatFullAccess(gomock.Any(), userID, chatID, true).Return(models.AIChat{}, models.ErrAIChatNotFound)

		resp, err := NewHandler(uc).SetAIChatFullAccess(ctx, req)
		require.NoError(t, err)
		assert.Equal(t, api.SetAIChatFullAccess404Response{}, resp)
	})

	t.Run("unauthorized", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))

		resp, err := NewHandler(uc).SetAIChatFullAccess(context.Background(), req)
		require.NoError(t, err)
		assert.Equal(t, api.SetAIChatFullAccess401Response{}, resp)
	})

	t.Run("internal error", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().SetChatFullAccess(gomock.Any(), userID, chatID, true).Return(models.AIChat{}, errBroken)

		_, err := NewHandler(uc).SetAIChatFullAccess(ctx, req)
		assert.ErrorIs(t, err, errBroken)
	})
}

func TestToAPIMessageBlocks(t *testing.T) {
	tests := []struct {
		name string
		msg  models.AIMessage
		want *[]api.AIMessageBlock
	}{
		{
			name: "assistant text",
			msg:  models.AIMessage{Role: "assistant", Content: "# Итог\n\n- молоко"},
			want: &[]api.AIMessageBlock{{Type: "heading", Text: "Итог"}, {Type: "bulleted", Text: "молоко"}},
		},
		{
			name: "assistant tool calls",
			msg:  models.AIMessage{Role: "assistant", ToolCalls: []models.AIToolCall{{ID: "call_1", Name: "search_notes", Arguments: "{}"}}},
		},
		{name: "assistant spaces", msg: models.AIMessage{Role: "assistant", Content: "  \n"}},
		{name: "assistant invalid utf8", msg: models.AIMessage{Role: "assistant", Content: "\xff"}},
		{name: "user", msg: models.AIMessage{Role: "user", Content: "# Итог"}},
		{name: "tool", msg: models.AIMessage{Role: "tool", Content: "# Итог", ToolCallID: "call_1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, toAPIMessage(tt.msg).Blocks)
		})
	}
}
