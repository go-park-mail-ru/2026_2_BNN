package models

import (
	"time"

	uuid "github.com/satori/go.uuid"
)

type AIProvider struct {
	ID      string
	Name    string
	KeysURL string
}

type AIConnection struct {
	UserID    uuid.UUID
	Provider  string
	Model     string
	KeyHint   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type AIChat struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Title      string
	Provider   string
	FullAccess bool
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type AIToolCall struct {
	ID           string
	Name         string
	Arguments    string
	ProviderData string
}

type AIMessage struct {
	ID         uuid.UUID
	ChatID     uuid.UUID
	Role       string
	Content    string
	Reasoning  string
	ToolCalls  []AIToolCall
	ToolCallID string
	CreatedAt  time.Time
}
