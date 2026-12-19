package delivery

import (
	"context"
	"errors"

	"bnn/internal/models"
	"bnn/internal/pkg/assistant/delivery/http/api"
	"bnn/internal/pkg/importmd"
	"bnn/internal/pkg/utils/ctxutil"

	"github.com/samber/lo"
)

func (h *Handler) ListAIChats(ctx context.Context, _ api.ListAIChatsRequestObject) (api.ListAIChatsResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.ListAIChats401Response{}, nil
	}

	list, err := h.uc.ListChats(ctx, userID)
	if err != nil {
		return nil, err
	}

	return api.ListAIChats200JSONResponse(lo.Map(list, func(c models.AIChat, _ int) api.AIChat { return toAPIChat(c) })), nil
}

func (h *Handler) CreateAIChat(ctx context.Context, req api.CreateAIChatRequestObject) (api.CreateAIChatResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.CreateAIChat401Response{}, nil
	}

	chat, err := h.uc.CreateChat(ctx, userID, req.Body.Provider, lo.FromPtr(req.Body.Title))
	switch {
	case errors.Is(err, models.ErrValidation):
		return api.CreateAIChat400Response{}, nil
	case errors.Is(err, models.ErrAIConnectionNotFound):
		return api.CreateAIChat422Response{}, nil
	case err != nil:
		return nil, err
	}

	return api.CreateAIChat201JSONResponse(toAPIChat(chat)), nil
}

func (h *Handler) RenameAIChat(ctx context.Context, req api.RenameAIChatRequestObject) (api.RenameAIChatResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.RenameAIChat401Response{}, nil
	}

	chat, err := h.uc.RenameChat(ctx, userID, req.ChatId, req.Body.Title)
	switch {
	case errors.Is(err, models.ErrValidation):
		return api.RenameAIChat400Response{}, nil
	case errors.Is(err, models.ErrAIChatNotFound):
		return api.RenameAIChat404Response{}, nil
	case err != nil:
		return nil, err
	}

	return api.RenameAIChat200JSONResponse(toAPIChat(chat)), nil
}

func (h *Handler) DeleteAIChat(ctx context.Context, req api.DeleteAIChatRequestObject) (api.DeleteAIChatResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.DeleteAIChat401Response{}, nil
	}

	err := h.uc.DeleteChat(ctx, userID, req.ChatId)
	if errors.Is(err, models.ErrAIChatNotFound) {
		return api.DeleteAIChat404Response{}, nil
	}
	if err != nil {
		return nil, err
	}

	return api.DeleteAIChat204Response{}, nil
}

func (h *Handler) ListAIMessages(ctx context.Context, req api.ListAIMessagesRequestObject) (api.ListAIMessagesResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.ListAIMessages401Response{}, nil
	}

	list, err := h.uc.ListMessages(ctx, userID, req.ChatId)
	if errors.Is(err, models.ErrAIChatNotFound) {
		return api.ListAIMessages404Response{}, nil
	}
	if err != nil {
		return nil, err
	}

	return api.ListAIMessages200JSONResponse(lo.Map(list, func(m models.AIMessage, _ int) api.AIMessage { return toAPIMessage(m) })), nil
}

func (h *Handler) SetAIChatFullAccess(ctx context.Context, req api.SetAIChatFullAccessRequestObject) (api.SetAIChatFullAccessResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.SetAIChatFullAccess401Response{}, nil
	}

	chat, err := h.uc.SetChatFullAccess(ctx, userID, req.ChatId, req.Body.Enabled)
	if errors.Is(err, models.ErrAIChatNotFound) {
		return api.SetAIChatFullAccess404Response{}, nil
	}
	if err != nil {
		return nil, err
	}

	return api.SetAIChatFullAccess200JSONResponse(toAPIChat(chat)), nil
}

func toAPIChat(c models.AIChat) api.AIChat {
	return api.AIChat{
		Id:         c.ID,
		Title:      c.Title,
		Provider:   c.Provider,
		FullAccess: c.FullAccess,
		CreatedAt:  c.CreatedAt,
		UpdatedAt:  c.UpdatedAt,
	}
}

func toAPIMessage(m models.AIMessage) api.AIMessage {
	msg := api.AIMessage{
		Id:        m.ID,
		Role:      api.AIMessageRole(m.Role),
		Content:   m.Content,
		CreatedAt: m.CreatedAt,
	}
	if len(m.ToolCalls) > 0 {
		msg.ToolCalls = lo.ToPtr(lo.Map(m.ToolCalls, func(c models.AIToolCall, _ int) api.AIToolCall {
			return api.AIToolCall{Id: c.ID, Name: c.Name, Arguments: c.Arguments}
		}))
	}
	if m.ToolCallID != "" {
		msg.ToolCallId = lo.ToPtr(m.ToolCallID)
	}

	if msg.Role == api.Assistant && m.Content != "" {
		if blocks, _, err := importmd.ParseText(m.Content); err == nil && len(blocks) > 0 {
			msg.Blocks = &blocks
		}
	}

	return msg
}
