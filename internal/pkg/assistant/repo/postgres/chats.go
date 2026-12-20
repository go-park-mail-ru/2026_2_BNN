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

//go:embed queries/read_chats.sql
var readChatsQuery string

//go:embed queries/read_chat.sql
var readChatQuery string

//go:embed queries/create_chat.sql
var createChatQuery string

//go:embed queries/rename_chat.sql
var renameChatQuery string

//go:embed queries/delete_chat.sql
var deleteChatQuery string

//go:embed queries/read_messages.sql
var readMessagesQuery string

type toolCallRow struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Arguments    string `json:"arguments"`
	ProviderData string `json:"provider_data,omitempty"`
}

func (r *Repo) ReadChats(ctx context.Context, userID uuid.UUID) ([]models.AIChat, error) {
	rows, err := r.db.Query(ctx, readChatsQuery, userID)
	if err != nil {
		return nil, fmt.Errorf("read ai chats: %w", err)
	}
	defer rows.Close()

	chats := make([]models.AIChat, 0)
	for rows.Next() {
		chat, err := scanChat(rows)
		if err != nil {
			return nil, fmt.Errorf("scan ai chat: %w", err)
		}
		chats = append(chats, chat)
	}

	return chats, rows.Err()
}

func (r *Repo) ReadChat(ctx context.Context, userID, chatID uuid.UUID) (models.AIChat, error) {
	return chatOrNotFound(scanChat(r.db.QueryRow(ctx, readChatQuery, chatID, userID)))
}

func (r *Repo) CreateChat(ctx context.Context, chat models.AIChat) (models.AIChat, error) {
	err := r.db.QueryRow(ctx, createChatQuery, chat.ID, chat.UserID, chat.Title, chat.Provider).
		Scan(&chat.CreatedAt, &chat.UpdatedAt)
	if err != nil {
		return models.AIChat{}, fmt.Errorf("create ai chat: %w", err)
	}

	return chat, nil
}

func (r *Repo) RenameChat(ctx context.Context, userID, chatID uuid.UUID, title string) (models.AIChat, error) {
	return chatOrNotFound(scanChat(r.db.QueryRow(ctx, renameChatQuery, chatID, userID, title)))
}

func (r *Repo) DeleteChat(ctx context.Context, userID, chatID uuid.UUID) error {
	tag, err := r.db.Exec(ctx, deleteChatQuery, chatID, userID)
	if err != nil {
		return fmt.Errorf("delete ai chat: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return models.ErrAIChatNotFound
	}

	return nil
}

func (r *Repo) ReadMessages(ctx context.Context, chatID uuid.UUID) ([]models.AIMessage, error) {
	rows, err := r.db.Query(ctx, readMessagesQuery, chatID)
	if err != nil {
		return nil, fmt.Errorf("read ai messages: %w", err)
	}
	defer rows.Close()

	messages := make([]models.AIMessage, 0)
	for rows.Next() {
		var msg models.AIMessage
		var toolCalls []byte
		err := rows.Scan(&msg.ID, &msg.ChatID, &msg.Role, &msg.Content, &msg.Reasoning, &toolCalls, &msg.ToolCallID, &msg.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("scan ai message: %w", err)
		}
		if msg.ToolCalls, err = decodeToolCalls(toolCalls); err != nil {
			return nil, err
		}
		messages = append(messages, msg)
	}

	return messages, rows.Err()
}

func scanChat(row pgx.Row) (models.AIChat, error) {
	var chat models.AIChat
	err := row.Scan(&chat.ID, &chat.UserID, &chat.Title, &chat.Provider, &chat.FullAccess, &chat.CreatedAt, &chat.UpdatedAt)
	return chat, err
}

func chatOrNotFound(chat models.AIChat, err error) (models.AIChat, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return models.AIChat{}, models.ErrAIChatNotFound
	}
	if err != nil {
		return models.AIChat{}, fmt.Errorf("read ai chat: %w", err)
	}

	return chat, nil
}

func decodeToolCalls(raw []byte) ([]models.AIToolCall, error) {
	if len(raw) == 0 {
		return nil, nil
	}

	var rows []toolCallRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("decode tool calls: %w", err)
	}

	return lo.Map(rows, func(c toolCallRow, _ int) models.AIToolCall {
		return models.AIToolCall{ID: c.ID, Name: c.Name, Arguments: c.Arguments, ProviderData: c.ProviderData}
	}), nil
}
