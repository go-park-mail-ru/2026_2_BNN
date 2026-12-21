package grpc

import (
	"context"

	"bnn/internal/models"
	"bnn/internal/pkg/assistant/delivery/grpc/convert"
	"bnn/internal/pkg/assistant/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"
	"bnn/internal/pkg/utils/grpcerr"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
	"google.golang.org/protobuf/types/known/emptypb"
)

func (h *Handler) ListChats(ctx context.Context, in *gen.ListChatsRequest) (*gen.ListChatsResponse, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	list, err := h.uc.ListChats(ctx, userID)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return &gen.ListChatsResponse{
		Chats: lo.Map(list, func(c models.AIChat, _ int) *gen.Chat { return convert.ChatToProto(c) }),
	}, nil
}

func (h *Handler) CreateChat(ctx context.Context, in *gen.CreateChatRequest) (*gen.Chat, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	chat, err := h.uc.CreateChat(ctx, userID, in.GetProvider(), in.GetTitle())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return convert.ChatToProto(chat), nil
}

func (h *Handler) RenameChat(ctx context.Context, in *gen.RenameChatRequest) (*gen.Chat, error) {
	userID, chatID, err := parseChatIDs(in.GetUserId(), in.GetChatId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	chat, err := h.uc.RenameChat(ctx, userID, chatID, in.GetTitle())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return convert.ChatToProto(chat), nil
}

func (h *Handler) DeleteChat(ctx context.Context, in *gen.ChatRequest) (*emptypb.Empty, error) {
	userID, chatID, err := parseChatIDs(in.GetUserId(), in.GetChatId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	if err := h.uc.DeleteChat(ctx, userID, chatID); err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return &emptypb.Empty{}, nil
}

func (h *Handler) ListMessages(ctx context.Context, in *gen.ChatRequest) (*gen.ListMessagesResponse, error) {
	userID, chatID, err := parseChatIDs(in.GetUserId(), in.GetChatId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	list, err := h.uc.ListMessages(ctx, userID, chatID)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return &gen.ListMessagesResponse{
		Messages: lo.Map(list, func(m models.AIMessage, _ int) *gen.Message { return convert.MessageToProto(m) }),
	}, nil
}

func (h *Handler) SetChatFullAccess(ctx context.Context, in *gen.SetChatFullAccessRequest) (*gen.Chat, error) {
	userID, chatID, err := parseChatIDs(in.GetUserId(), in.GetChatId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	chat, err := h.uc.SetChatFullAccess(ctx, userID, chatID, in.GetEnabled())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return convert.ChatToProto(chat), nil
}

func parseChatIDs(rawUserID, rawChatID string) (uuid.UUID, uuid.UUID, error) {
	userID, err := grpcconv.ParseUUID(rawUserID)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}

	chatID, err := grpcconv.ParseUUID(rawChatID)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}

	return userID, chatID, nil
}
