package assistant

import (
	"context"

	"bnn/internal/models"
	"bnn/internal/pkg/aitools"

	uuid "github.com/satori/go.uuid"
)

//go:generate go run go.uber.org/mock/mockgen -source=interfaces.go -destination=mocks/mocks.go -package=mocks
type Usecase interface {
	ListProviders(ctx context.Context) ([]models.AIProvider, error)
	ListConnections(ctx context.Context, userID uuid.UUID) ([]models.AIConnection, error)
	SaveConnection(ctx context.Context, userID uuid.UUID, provider, apiKey, model string) (models.AIConnection, error)
	DeleteConnection(ctx context.Context, userID uuid.UUID, provider string) error
	ListChats(ctx context.Context, userID uuid.UUID) ([]models.AIChat, error)
	CreateChat(ctx context.Context, userID uuid.UUID, provider, title string) (models.AIChat, error)
	RenameChat(ctx context.Context, userID, chatID uuid.UUID, title string) (models.AIChat, error)
	DeleteChat(ctx context.Context, userID, chatID uuid.UUID) error
	ListMessages(ctx context.Context, userID, chatID uuid.UUID) ([]models.AIMessage, error)
	SetChatFullAccess(ctx context.Context, userID, chatID uuid.UUID, enabled bool) (models.AIChat, error)
	SendMessage(ctx context.Context, userID, chatID uuid.UUID, text string, openNoteID uuid.UUID, stream ChatStream) error
	ConfirmTools(ctx context.Context, userID, chatID uuid.UUID, approve bool, stream ChatStream) error
}

type ChatStream interface {
	Message(msg models.AIMessage) error
	Delta(text string) error
	Confirm(calls []models.AIToolCall) error
}

type Repo interface {
	ReadConnections(ctx context.Context, userID uuid.UUID) ([]models.AIConnection, error)
	SaveConnection(ctx context.Context, conn models.AIConnection, encryptedKey []byte) (models.AIConnection, error)
	DeleteConnection(ctx context.Context, userID uuid.UUID, provider string) error
	ReadChats(ctx context.Context, userID uuid.UUID) ([]models.AIChat, error)
	ReadChat(ctx context.Context, userID, chatID uuid.UUID) (models.AIChat, error)
	CreateChat(ctx context.Context, chat models.AIChat) (models.AIChat, error)
	RenameChat(ctx context.Context, userID, chatID uuid.UUID, title string) (models.AIChat, error)
	DeleteChat(ctx context.Context, userID, chatID uuid.UUID) error
	ReadMessages(ctx context.Context, chatID uuid.UUID) ([]models.AIMessage, error)
	SetChatFullAccess(ctx context.Context, userID, chatID uuid.UUID, enabled bool) (models.AIChat, error)
	ReadConnectionKey(ctx context.Context, userID uuid.UUID, provider string) (string, []byte, error)
	AddMessage(ctx context.Context, msg models.AIMessage) (models.AIMessage, error)
	TouchChat(ctx context.Context, chatID uuid.UUID, title string) error
}

type KeyChecker interface {
	CheckKey(ctx context.Context, baseURL, path, apiKey string) error
}

type ChatModel interface {
	Complete(ctx context.Context, req CompletionRequest, onText func(string) error) (models.AIMessage, error)
}

type NoteReader interface {
	GetNote(ctx context.Context, userID, noteID uuid.UUID) (models.Note, error)
}

type CompletionRequest struct {
	BaseURL       string
	APIKey        string
	Model         string
	System        string
	Messages      []models.AIMessage
	Tools         []aitools.Tool
	KeepReasoning bool
}
