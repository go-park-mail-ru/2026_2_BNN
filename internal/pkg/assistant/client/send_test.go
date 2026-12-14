package client

import (
	"context"
	"errors"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/assistant"
	"bnn/internal/pkg/assistant/delivery/grpc/gen"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

type recorder struct {
	events []string
	msgs   []models.AIMessage
	calls  []models.AIToolCall
	fail   error
}

func (r *recorder) Message(msg models.AIMessage) error {
	r.events = append(r.events, "message")
	r.msgs = append(r.msgs, msg)
	return r.fail
}

func (r *recorder) Delta(text string) error {
	r.events = append(r.events, "delta "+text)
	return r.fail
}

func (r *recorder) Confirm(calls []models.AIToolCall) error {
	r.events = append(r.events, "confirm")
	r.calls = calls
	return r.fail
}

func TestSendMessage(t *testing.T) {
	client, uc := newClient(t)
	userID := uuid.NewV4()
	chatID := uuid.NewV4()
	noteID := uuid.NewV4()
	msg := models.AIMessage{ID: uuid.NewV4(), ChatID: chatID, Role: "assistant", Content: "Готово", CreatedAt: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)}
	calls := []models.AIToolCall{{ID: "call_1", Name: "add_blocks", Arguments: "{}"}}

	uc.EXPECT().SendMessage(gomock.Any(), userID, chatID, "привет", noteID, gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _ uuid.UUID, _ string, _ uuid.UUID, stream assistant.ChatStream) error {
			require.NoError(t, stream.Delta("Гот"))
			require.NoError(t, stream.Message(msg))
			return stream.Confirm(calls)
		})

	rec := &recorder{}
	err := client.SendMessage(context.Background(), userID, chatID, "привет", noteID, rec)
	require.NoError(t, err)
	assert.Equal(t, []string{"delta Гот", "message", "confirm"}, rec.events)
	assert.Equal(t, []models.AIMessage{msg}, rec.msgs)
	assert.Equal(t, calls, rec.calls)
}

func TestSendMessageErrors(t *testing.T) {
	userID := uuid.NewV4()
	chatID := uuid.NewV4()

	t.Run("usecase error", func(t *testing.T) {
		client, uc := newClient(t)
		uc.EXPECT().SendMessage(gomock.Any(), userID, chatID, "привет", uuid.Nil, gomock.Any()).
			DoAndReturn(func(_ context.Context, _, _ uuid.UUID, _ string, _ uuid.UUID, stream assistant.ChatStream) error {
				require.NoError(t, stream.Delta("Гот"))
				return models.ErrAINoCredits
			})

		rec := &recorder{}
		err := client.SendMessage(context.Background(), userID, chatID, "привет", uuid.Nil, rec)
		assert.ErrorIs(t, err, models.ErrAINoCredits)
		assert.Equal(t, []string{"delta Гот"}, rec.events)
	})

	t.Run("receiver fails", func(t *testing.T) {
		client, uc := newClient(t)
		uc.EXPECT().SendMessage(gomock.Any(), userID, chatID, "привет", uuid.Nil, gomock.Any()).
			DoAndReturn(func(_ context.Context, _, _ uuid.UUID, _ string, _ uuid.UUID, stream assistant.ChatStream) error {
				return stream.Delta("Гот")
			})

		errGone := errors.New("client is gone")
		err := client.SendMessage(context.Background(), userID, chatID, "привет", uuid.Nil, &recorder{fail: errGone})
		assert.ErrorIs(t, err, errGone)
	})

	t.Run("canceled", func(t *testing.T) {
		client, _ := newClient(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := client.SendMessage(ctx, userID, chatID, "привет", uuid.Nil, &recorder{})
		assert.ErrorIs(t, err, context.Canceled)
	})
}

func TestConfirmTools(t *testing.T) {
	client, uc := newClient(t)
	userID := uuid.NewV4()
	chatID := uuid.NewV4()

	uc.EXPECT().ConfirmTools(gomock.Any(), userID, chatID, true, gomock.Any()).Return(models.ErrAINothingToConfirm)

	err := client.ConfirmTools(context.Background(), userID, chatID, true, &recorder{})
	assert.ErrorIs(t, err, models.ErrAINothingToConfirm)
}

func TestConfirmToolsCanceled(t *testing.T) {
	client, _ := newClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := client.ConfirmTools(ctx, uuid.NewV4(), uuid.NewV4(), true, &recorder{})
	assert.ErrorIs(t, err, context.Canceled)
}

func TestSendEvent(t *testing.T) {
	rec := &recorder{}

	err := send(&gen.ChatEvent{Event: &gen.ChatEvent_Message{Message: &gen.Message{Id: "bad"}}}, rec)
	assert.ErrorIs(t, err, models.ErrValidation)

	assert.NoError(t, send(&gen.ChatEvent{}, rec))
	assert.Empty(t, rec.events)
}
