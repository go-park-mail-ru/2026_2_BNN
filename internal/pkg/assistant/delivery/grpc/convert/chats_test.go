package convert

import (
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/assistant/delivery/grpc/gen"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChat(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	chat := models.AIChat{ID: uuid.NewV4(), UserID: uuid.NewV4(), Title: "План", Provider: "openai", FullAccess: true, CreatedAt: now, UpdatedAt: now}

	got, err := ChatsFromProto([]*gen.Chat{ChatToProto(chat)})
	require.NoError(t, err)
	assert.Equal(t, []models.AIChat{chat}, got)

	_, err = ChatsFromProto([]*gen.Chat{{Id: "bad"}})
	assert.ErrorIs(t, err, models.ErrValidation)

	_, err = ChatsFromProto([]*gen.Chat{{Id: chat.ID.String(), UserId: "bad"}})
	assert.ErrorIs(t, err, models.ErrValidation)
}

func TestMessages(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	chatID := uuid.NewV4()
	messages := []models.AIMessage{
		{ID: uuid.NewV4(), ChatID: chatID, Role: "user", Content: "привет", CreatedAt: now},
		{ID: uuid.NewV4(), ChatID: chatID, Role: "assistant", CreatedAt: now,
			ToolCalls: []models.AIToolCall{{ID: "call_1", Name: "list_notes", Arguments: "{}"}}},
		{ID: uuid.NewV4(), ChatID: chatID, Role: "tool", Content: "заметки", ToolCallID: "call_1", CreatedAt: now},
	}

	list := make([]*gen.Message, 0, len(messages))
	for _, m := range messages {
		list = append(list, MessageToProto(m))
	}

	got, err := MessagesFromProto(list)
	require.NoError(t, err)
	assert.Equal(t, messages, got)

	_, err = MessagesFromProto([]*gen.Message{{Id: "bad"}})
	assert.ErrorIs(t, err, models.ErrValidation)

	_, err = MessagesFromProto([]*gen.Message{{Id: chatID.String(), ChatId: "bad"}})
	assert.ErrorIs(t, err, models.ErrValidation)
}

func TestEvents(t *testing.T) {
	msg := models.AIMessage{ID: uuid.NewV4(), ChatID: uuid.NewV4(), Role: "assistant", Content: "Готово", CreatedAt: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)}
	calls := []models.AIToolCall{{ID: "call_1", Name: "add_blocks", Arguments: "{}"}}

	got, err := MessageFromProto(MessageEvent(msg).GetMessage())
	require.NoError(t, err)
	assert.Equal(t, msg, got)

	assert.Equal(t, "Гот", DeltaEvent("Гот").GetDelta())
	assert.Equal(t, calls, ToolCallsFromProto(ConfirmEvent(calls).GetConfirm().GetCalls()))
	assert.Nil(t, ToolCallsFromProto(nil))
}
