package convert

import (
	"bnn/internal/models"
	"bnn/internal/pkg/assistant/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"

	"github.com/samber/lo"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func ChatToProto(c models.AIChat) *gen.Chat {
	return &gen.Chat{
		Id:         c.ID.String(),
		UserId:     c.UserID.String(),
		Title:      c.Title,
		Provider:   c.Provider,
		FullAccess: c.FullAccess,
		CreatedAt:  timestamppb.New(c.CreatedAt),
		UpdatedAt:  timestamppb.New(c.UpdatedAt),
	}
}

func ChatFromProto(c *gen.Chat) (models.AIChat, error) {
	id, err := grpcconv.ParseUUID(c.GetId())
	if err != nil {
		return models.AIChat{}, err
	}

	userID, err := grpcconv.ParseUUID(c.GetUserId())
	if err != nil {
		return models.AIChat{}, err
	}

	return models.AIChat{
		ID:         id,
		UserID:     userID,
		Title:      c.GetTitle(),
		Provider:   c.GetProvider(),
		FullAccess: c.GetFullAccess(),
		CreatedAt:  c.GetCreatedAt().AsTime(),
		UpdatedAt:  c.GetUpdatedAt().AsTime(),
	}, nil
}

func ChatsFromProto(list []*gen.Chat) ([]models.AIChat, error) {
	result := make([]models.AIChat, 0, len(list))
	for _, c := range list {
		chat, err := ChatFromProto(c)
		if err != nil {
			return nil, err
		}
		result = append(result, chat)
	}

	return result, nil
}

func MessageToProto(m models.AIMessage) *gen.Message {
	return &gen.Message{
		Id:         m.ID.String(),
		ChatId:     m.ChatID.String(),
		Role:       m.Role,
		Content:    m.Content,
		ToolCalls:  ToolCallsToProto(m.ToolCalls),
		ToolCallId: m.ToolCallID,
		CreatedAt:  timestamppb.New(m.CreatedAt),
	}
}

func MessagesFromProto(list []*gen.Message) ([]models.AIMessage, error) {
	result := make([]models.AIMessage, 0, len(list))
	for _, m := range list {
		msg, err := MessageFromProto(m)
		if err != nil {
			return nil, err
		}
		result = append(result, msg)
	}

	return result, nil
}

func MessageFromProto(m *gen.Message) (models.AIMessage, error) {
	id, err := grpcconv.ParseUUID(m.GetId())
	if err != nil {
		return models.AIMessage{}, err
	}

	chatID, err := grpcconv.ParseUUID(m.GetChatId())
	if err != nil {
		return models.AIMessage{}, err
	}

	return models.AIMessage{
		ID:         id,
		ChatID:     chatID,
		Role:       m.GetRole(),
		Content:    m.GetContent(),
		ToolCalls:  ToolCallsFromProto(m.GetToolCalls()),
		ToolCallID: m.GetToolCallId(),
		CreatedAt:  m.GetCreatedAt().AsTime(),
	}, nil
}

func ToolCallsToProto(calls []models.AIToolCall) []*gen.ToolCall {
	return lo.Map(calls, func(c models.AIToolCall, _ int) *gen.ToolCall {
		return &gen.ToolCall{Id: c.ID, Name: c.Name, Arguments: c.Arguments}
	})
}

func ToolCallsFromProto(calls []*gen.ToolCall) []models.AIToolCall {
	if len(calls) == 0 {
		return nil
	}

	return lo.Map(calls, func(c *gen.ToolCall, _ int) models.AIToolCall {
		return models.AIToolCall{ID: c.GetId(), Name: c.GetName(), Arguments: c.GetArguments()}
	})
}

func MessageEvent(m models.AIMessage) *gen.ChatEvent {
	return &gen.ChatEvent{Event: &gen.ChatEvent_Message{Message: MessageToProto(m)}}
}

func DeltaEvent(text string) *gen.ChatEvent {
	return &gen.ChatEvent{Event: &gen.ChatEvent_Delta{Delta: text}}
}

func ConfirmEvent(calls []models.AIToolCall) *gen.ChatEvent {
	return &gen.ChatEvent{Event: &gen.ChatEvent_Confirm{Confirm: &gen.ToolCalls{Calls: ToolCallsToProto(calls)}}}
}
