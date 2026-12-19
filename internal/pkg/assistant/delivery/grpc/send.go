package grpc

import (
	"bnn/internal/models"
	"bnn/internal/pkg/assistant/delivery/grpc/convert"
	"bnn/internal/pkg/assistant/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"
	"bnn/internal/pkg/utils/grpcerr"

	uuid "github.com/satori/go.uuid"
	"google.golang.org/grpc"
)

type eventStream struct {
	stream grpc.ServerStreamingServer[gen.ChatEvent]
}

func (s eventStream) Message(msg models.AIMessage) error {
	return s.stream.Send(convert.MessageEvent(msg))
}

func (s eventStream) Delta(text string) error {
	return s.stream.Send(convert.DeltaEvent(text))
}

func (s eventStream) Confirm(calls []models.AIToolCall) error {
	return s.stream.Send(convert.ConfirmEvent(calls))
}

func (h *Handler) SendMessage(in *gen.SendMessageRequest, stream grpc.ServerStreamingServer[gen.ChatEvent]) error {
	userID, chatID, err := parseChatIDs(in.GetUserId(), in.GetChatId())
	if err != nil {
		return grpcerr.ToStatus(err)
	}

	noteID := uuid.Nil
	if in.GetNoteId() != "" {
		noteID, err = grpcconv.ParseUUID(in.GetNoteId())
		if err != nil {
			return grpcerr.ToStatus(err)
		}
	}

	err = h.uc.SendMessage(stream.Context(), userID, chatID, in.GetContent(), noteID, eventStream{stream: stream})
	return grpcerr.ToStatus(err)
}

func (h *Handler) ConfirmTools(in *gen.ConfirmToolsRequest, stream grpc.ServerStreamingServer[gen.ChatEvent]) error {
	userID, chatID, err := parseChatIDs(in.GetUserId(), in.GetChatId())
	if err != nil {
		return grpcerr.ToStatus(err)
	}

	err = h.uc.ConfirmTools(stream.Context(), userID, chatID, in.GetApprove(), eventStream{stream: stream})
	return grpcerr.ToStatus(err)
}
