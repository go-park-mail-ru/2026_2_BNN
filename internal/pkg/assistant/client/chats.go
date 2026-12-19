package client

import (
	"context"

	"bnn/internal/models"
	"bnn/internal/pkg/assistant/delivery/grpc/convert"
	"bnn/internal/pkg/assistant/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcerr"

	uuid "github.com/satori/go.uuid"
)

func (c *Client) ListChats(ctx context.Context, userID uuid.UUID) ([]models.AIChat, error) {
	resp, err := c.client.ListChats(ctx, &gen.ListChatsRequest{UserId: userID.String()})
	if err != nil {
		return nil, grpcerr.FromStatus(err)
	}

	return convert.ChatsFromProto(resp.GetChats())
}

func (c *Client) CreateChat(ctx context.Context, userID uuid.UUID, provider, title string) (models.AIChat, error) {
	resp, err := c.client.CreateChat(ctx, &gen.CreateChatRequest{UserId: userID.String(), Provider: provider, Title: title})
	if err != nil {
		return models.AIChat{}, grpcerr.FromStatus(err)
	}

	return convert.ChatFromProto(resp)
}

func (c *Client) RenameChat(ctx context.Context, userID, chatID uuid.UUID, title string) (models.AIChat, error) {
	resp, err := c.client.RenameChat(ctx, &gen.RenameChatRequest{UserId: userID.String(), ChatId: chatID.String(), Title: title})
	if err != nil {
		return models.AIChat{}, grpcerr.FromStatus(err)
	}

	return convert.ChatFromProto(resp)
}

func (c *Client) DeleteChat(ctx context.Context, userID, chatID uuid.UUID) error {
	_, err := c.client.DeleteChat(ctx, &gen.ChatRequest{UserId: userID.String(), ChatId: chatID.String()})
	return grpcerr.FromStatus(err)
}

func (c *Client) ListMessages(ctx context.Context, userID, chatID uuid.UUID) ([]models.AIMessage, error) {
	resp, err := c.client.ListMessages(ctx, &gen.ChatRequest{UserId: userID.String(), ChatId: chatID.String()})
	if err != nil {
		return nil, grpcerr.FromStatus(err)
	}

	return convert.MessagesFromProto(resp.GetMessages())
}

func (c *Client) SetChatFullAccess(ctx context.Context, userID, chatID uuid.UUID, enabled bool) (models.AIChat, error) {
	resp, err := c.client.SetChatFullAccess(ctx, &gen.SetChatFullAccessRequest{
		UserId:  userID.String(),
		ChatId:  chatID.String(),
		Enabled: enabled,
	})
	if err != nil {
		return models.AIChat{}, grpcerr.FromStatus(err)
	}

	return convert.ChatFromProto(resp)
}
