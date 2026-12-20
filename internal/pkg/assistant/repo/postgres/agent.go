package postgres

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"

	"bnn/internal/models"

	"github.com/jackc/pgx/v5"
	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
)

//go:embed queries/set_chat_full_access.sql
var setChatFullAccessQuery string

//go:embed queries/read_connection_key.sql
var readConnectionKeyQuery string

//go:embed queries/add_message.sql
var addMessageQuery string

//go:embed queries/touch_chat.sql
var touchChatQuery string

func (r *Repo) SetChatFullAccess(ctx context.Context, userID, chatID uuid.UUID, enabled bool) (models.AIChat, error) {
	return chatOrNotFound(scanChat(r.db.QueryRow(ctx, setChatFullAccessQuery, chatID, userID, enabled)))
}

func (r *Repo) ReadConnectionKey(ctx context.Context, userID uuid.UUID, provider string) (string, []byte, error) {
	var model string
	var encryptedKey []byte
	err := r.db.QueryRow(ctx, readConnectionKeyQuery, userID, provider).Scan(&model, &encryptedKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, models.ErrAIConnectionNotFound
	}
	if err != nil {
		return "", nil, fmt.Errorf("read ai connection key: %w", err)
	}

	return model, encryptedKey, nil
}

func (r *Repo) AddMessage(ctx context.Context, msg models.AIMessage) (models.AIMessage, error) {
	err := r.db.QueryRow(ctx, addMessageQuery, msg.ID, msg.ChatID, msg.Role, msg.Content, msg.Reasoning, encodeToolCalls(msg.ToolCalls), msg.ToolCallID).
		Scan(&msg.CreatedAt)
	if err != nil {
		return models.AIMessage{}, fmt.Errorf("add ai message: %w", err)
	}

	return msg, nil
}

func (r *Repo) TouchChat(ctx context.Context, chatID uuid.UUID, title string) error {
	if _, err := r.db.Exec(ctx, touchChatQuery, chatID, title); err != nil {
		return fmt.Errorf("touch ai chat: %w", err)
	}

	return nil
}

func encodeToolCalls(calls []models.AIToolCall) []byte {
	if len(calls) == 0 {
		return nil
	}

	raw, _ := json.Marshal(lo.Map(calls, func(c models.AIToolCall, _ int) toolCallRow {
		return toolCallRow{ID: c.ID, Name: c.Name, Arguments: c.Arguments, ProviderData: c.ProviderData}
	}))

	return raw
}
