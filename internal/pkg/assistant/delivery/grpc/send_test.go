package grpc

import (
	"context"
	"errors"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/assistant"
	"bnn/internal/pkg/assistant/delivery/grpc/gen"
	"bnn/internal/pkg/assistant/mocks"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeServerStream struct {
	grpc.ServerStream
	events []*gen.ChatEvent
}

func (s *fakeServerStream) Context() context.Context { return context.Background() }

func (s *fakeServerStream) Send(event *gen.ChatEvent) error {
	s.events = append(s.events, event)
	return nil
}

func TestSendMessage(t *testing.T) {
	userID := uuid.NewV4()
	chatID := uuid.NewV4()
	noteID := uuid.NewV4()
	msg := models.AIMessage{ID: uuid.NewV4(), ChatID: chatID, Role: "assistant", Content: "Готово"}
	calls := []models.AIToolCall{{ID: "call_1", Name: "add_blocks", Arguments: "{}"}}

	uc := mocks.NewMockUsecase(gomock.NewController(t))
	uc.EXPECT().SendMessage(gomock.Any(), userID, chatID, "привет", noteID, gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _ uuid.UUID, _ string, _ uuid.UUID, stream assistant.ChatStream) error {
			require.NoError(t, stream.Delta("Гот"))
			require.NoError(t, stream.Message(msg))
			return stream.Confirm(calls)
		})

	stream := &fakeServerStream{}
	err := NewHandler(uc).SendMessage(&gen.SendMessageRequest{
		UserId: userID.String(), ChatId: chatID.String(), Content: "привет", NoteId: noteID.String(),
	}, stream)
	require.NoError(t, err)

	require.Len(t, stream.events, 3)
	assert.Equal(t, "Гот", stream.events[0].GetDelta())
	assert.Equal(t, "Готово", stream.events[1].GetMessage().GetContent())
	assert.Equal(t, "add_blocks", stream.events[2].GetConfirm().GetCalls()[0].GetName())
}

func TestSendMessageWithoutNote(t *testing.T) {
	userID := uuid.NewV4()
	chatID := uuid.NewV4()

	uc := mocks.NewMockUsecase(gomock.NewController(t))
	uc.EXPECT().SendMessage(gomock.Any(), userID, chatID, "привет", uuid.Nil, gomock.Any()).Return(models.ErrAIChatBusy)

	err := NewHandler(uc).SendMessage(&gen.SendMessageRequest{UserId: userID.String(), ChatId: chatID.String(), Content: "привет"}, &fakeServerStream{})
	assert.Equal(t, codes.Aborted, status.Code(err))
}

func TestSendMessageBadIDs(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	h := NewHandler(uc)
	id := uuid.NewV4().String()

	err := h.SendMessage(&gen.SendMessageRequest{UserId: "bad", ChatId: id}, &fakeServerStream{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	err = h.SendMessage(&gen.SendMessageRequest{UserId: id, ChatId: id, NoteId: "bad"}, &fakeServerStream{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	err = h.ConfirmTools(&gen.ConfirmToolsRequest{UserId: id, ChatId: "bad"}, &fakeServerStream{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestConfirmTools(t *testing.T) {
	userID := uuid.NewV4()
	chatID := uuid.NewV4()

	uc := mocks.NewMockUsecase(gomock.NewController(t))
	uc.EXPECT().ConfirmTools(gomock.Any(), userID, chatID, true, gomock.Any()).Return(nil)
	uc.EXPECT().ConfirmTools(gomock.Any(), userID, chatID, false, gomock.Any()).Return(errors.New("сломалось"))

	h := NewHandler(uc)
	err := h.ConfirmTools(&gen.ConfirmToolsRequest{UserId: userID.String(), ChatId: chatID.String(), Approve: true}, &fakeServerStream{})
	require.NoError(t, err)

	err = h.ConfirmTools(&gen.ConfirmToolsRequest{UserId: userID.String(), ChatId: chatID.String()}, &fakeServerStream{})
	assert.Equal(t, codes.Internal, status.Code(err))
}
