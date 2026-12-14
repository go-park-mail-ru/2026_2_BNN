package client

import (
	"context"
	"errors"
	"io"

	"bnn/internal/pkg/assistant"
	"bnn/internal/pkg/assistant/delivery/grpc/convert"
	"bnn/internal/pkg/assistant/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcerr"

	uuid "github.com/satori/go.uuid"
	"google.golang.org/grpc"
)

func (c *Client) SendMessage(ctx context.Context, userID, chatID uuid.UUID, text string, openNoteID uuid.UUID, stream assistant.ChatStream) error {
	req := &gen.SendMessageRequest{UserId: userID.String(), ChatId: chatID.String(), Content: text}
	if openNoteID != uuid.Nil {
		req.NoteId = openNoteID.String()
	}

	events, err := c.client.SendMessage(ctx, req)
	if err != nil {
		return grpcerr.FromStatus(err)
	}

	return forward(events, stream)
}

func (c *Client) ConfirmTools(ctx context.Context, userID, chatID uuid.UUID, approve bool, stream assistant.ChatStream) error {
	events, err := c.client.ConfirmTools(ctx, &gen.ConfirmToolsRequest{UserId: userID.String(), ChatId: chatID.String(), Approve: approve})
	if err != nil {
		return grpcerr.FromStatus(err)
	}

	return forward(events, stream)
}

func forward(events grpc.ServerStreamingClient[gen.ChatEvent], stream assistant.ChatStream) error {
	for {
		event, err := events.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return grpcerr.FromStatus(err)
		}

		if err := send(event, stream); err != nil {
			return err
		}
	}
}

func send(event *gen.ChatEvent, stream assistant.ChatStream) error {
	switch e := event.GetEvent().(type) {
	case *gen.ChatEvent_Message:
		msg, err := convert.MessageFromProto(e.Message)
		if err != nil {
			return err
		}
		return stream.Message(msg)
	case *gen.ChatEvent_Delta:
		return stream.Delta(e.Delta)
	case *gen.ChatEvent_Confirm:
		return stream.Confirm(convert.ToolCallsFromProto(e.Confirm.GetCalls()))
	default:
		return nil
	}
}
