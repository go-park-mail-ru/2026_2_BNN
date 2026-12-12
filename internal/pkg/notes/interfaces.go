package notes

import (
	"context"
	"encoding/json"
	"time"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
)

//go:generate go run go.uber.org/mock/mockgen -source=interfaces.go -destination=mocks/mocks.go -package=mocks

type Usecase interface {
	ApplyOperations(ctx context.Context, userID, noteID uuid.UUID, req ApplyOperationsRequest) (models.NoteOperationResult, error)
	GetNotifications(ctx context.Context, userID uuid.UUID, limit int64, cursor string) (models.NotificationPage, error)
	ReadNotification(ctx context.Context, userID, notificationID uuid.UUID) error
	GetInviteLink(ctx context.Context, userID, noteID uuid.UUID) (*models.NoteInviteLink, error)
	RotateInviteLink(ctx context.Context, userID, noteID uuid.UUID) (*models.NoteInviteLink, error)
	RevokeInviteLink(ctx context.Context, userID, noteID uuid.UUID) error
	AcceptNoteInvite(ctx context.Context, userID uuid.UUID, token string) (models.NoteInviteAcceptance, error)
	GetNote(ctx context.Context, userID, noteID uuid.UUID) (models.Note, error)
	GetNotes(ctx context.Context, userID uuid.UUID, limit, offset int64) ([]models.Note, error)
	CreateNote(ctx context.Context, userID uuid.UUID, req CreateNoteRequest) (models.Note, error)
	UpdateNote(ctx context.Context, userID, noteID uuid.UUID, req UpdateNoteRequest) (models.Note, error)
	UpdateHeader(ctx context.Context, userID, noteID uuid.UUID, data []byte, contentType string) (models.Note, error)
	SetHeaderPreset(ctx context.Context, userID, noteID uuid.UUID, presetID, color string) (models.Note, error)
	DeleteHeader(ctx context.Context, userID, noteID uuid.UUID) (models.Note, error)
	UpdateIcon(ctx context.Context, userID, noteID uuid.UUID, data []byte, contentType string) (models.Note, error)
	SetIconPreset(ctx context.Context, userID, noteID uuid.UUID, presetID, color string) (models.Note, error)
	DeleteIcon(ctx context.Context, userID, noteID uuid.UUID) (models.Note, error)
	DeleteNote(ctx context.Context, userID, noteID uuid.UUID) error
	AddFavorite(ctx context.Context, userID, noteID uuid.UUID) error
	RemoveFavorite(ctx context.Context, userID, noteID uuid.UUID) error
	GetFavorites(ctx context.Context, userID uuid.UUID) ([]models.Note, error)

	AddCollaborator(ctx context.Context, userID, noteID uuid.UUID, login string, role string) error
	RemoveCollaborator(ctx context.Context, userID, noteID, targetUserID uuid.UUID) error
	GetCollaborators(ctx context.Context, userID, noteID uuid.UUID) ([]models.Collaborator, error)
	GetNoteUpdatedAt(ctx context.Context, noteID uuid.UUID) (time.Time, error)
	CheckAccess(ctx context.Context, userID, noteID uuid.UUID) (string, error)
	SetChecklistItem(ctx context.Context, userID, noteID, blockID uuid.UUID, checked bool) error
	GetNoteUpdates(ctx context.Context, noteID uuid.UUID, since *time.Time) (time.Time, []models.Block, error)

	GetNotesByTag(ctx context.Context, userID uuid.UUID, tag string, limit, offset int64) ([]models.Note, error)
	GetChildNotes(ctx context.Context, userID, noteID uuid.UUID) ([]models.Note, error)
	// Blocks у найденных заметок — только совпавшие блоки.
	SearchNotes(ctx context.Context, userID uuid.UUID, query string, limit int64) ([]models.Note, error)
	// Blocks у заметок — только невыполненные пункты чек-листа.
	GetOpenTasks(ctx context.Context, userID uuid.UUID, noteID *uuid.UUID, limit int64) ([]models.Note, error)
	AddNoteTag(ctx context.Context, userID, noteID uuid.UUID, tag string) error
	RemoveNoteTag(ctx context.Context, userID, noteID uuid.UUID, tag string) error
}

type Repo interface {
	ApplyOperations(ctx context.Context, userID, noteID uuid.UUID, req ApplyOperationsRequest, hash []byte) (models.NoteOperationResult, error)
	ReadNotifications(ctx context.Context, userID uuid.UUID, limit, before int64) (models.NotificationPage, error)
	MarkNotificationRead(ctx context.Context, userID, notificationID uuid.UUID) error
	ReadInvite(ctx context.Context, userID, noteID uuid.UUID) (*models.NoteInvite, error)
	RotateInvite(ctx context.Context, userID, noteID, inviteID uuid.UUID) (models.NoteInvite, error)
	RevokeInvite(ctx context.Context, userID, noteID uuid.UUID) error
	AcceptInvite(ctx context.Context, userID, inviteID uuid.UUID) (models.NoteInviteAcceptance, error)
	ReadAccessibleSnapshot(ctx context.Context, userID, noteID uuid.UUID) (models.Note, error)
	ReadSnapshot(ctx context.Context, noteID uuid.UUID) (models.Note, error)
	ReadNote(ctx context.Context, id uuid.UUID) (models.Note, error)
	ReadNotes(ctx context.Context, userID uuid.UUID, limit, offset int64) ([]models.Note, error)
	ReadBlocks(ctx context.Context, noteID uuid.UUID) ([]models.Block, error)
	ReadNoteTags(ctx context.Context, noteID uuid.UUID) ([]models.Tag, error)
	ReadUserTags(ctx context.Context, userID uuid.UUID, tagIDs []uuid.UUID) ([]models.Tag, error)

	CreateNote(ctx context.Context, note models.Note, blocks []models.Block) error
	UpdateNote(ctx context.Context, note models.Note, blocks []models.Block, deletedBlockIDs []uuid.UUID, expectedUpdatedAt *time.Time, expectedVersion int64, userID uuid.UUID) error
	DeleteNote(ctx context.Context, noteID, userID uuid.UUID) error

	AddFavorite(ctx context.Context, userID, noteID uuid.UUID) error
	RemoveFavorite(ctx context.Context, userID, noteID uuid.UUID) error
	ReadFavorites(ctx context.Context, userID uuid.UUID) ([]models.Note, error)

	GetNoteUpdatedAt(ctx context.Context, noteID uuid.UUID) (time.Time, error)
	UpdateHeader(ctx context.Context, userID, noteID uuid.UUID, header, preset, color string) (string, error)
	UpdateIcon(ctx context.Context, userID, noteID uuid.UUID, preset, color, image string) (string, error)

	AddCollaborator(ctx context.Context, noteID, userID uuid.UUID, role string) error
	RemoveCollaborator(ctx context.Context, noteID, userID uuid.UUID) error
	ReadCollaboratorRole(ctx context.Context, noteID, userID uuid.UUID) (string, error)
	ReadCollaborators(ctx context.Context, noteID uuid.UUID) ([]models.Collaborator, error)

	UpdateBlock(ctx context.Context, noteID uuid.UUID, block models.Block, userID uuid.UUID) error

	ReadNotesByTag(ctx context.Context, userID uuid.UUID, tag string, limit, offset int64) ([]models.Note, error)
	ReadChildNotes(ctx context.Context, userID, noteID uuid.UUID) ([]models.Note, error)
	SearchNotes(ctx context.Context, userID uuid.UUID, query string, limit int64) ([]models.Note, error)
	ReadOpenTasks(ctx context.Context, userID uuid.UUID, noteID *uuid.UUID, limit int64) ([]models.Note, error)
	AddNoteTag(ctx context.Context, userID, noteID uuid.UUID, tag string) error
	RemoveNoteTag(ctx context.Context, userID, noteID uuid.UUID, tag string) error
}

type FileStorage interface {
	PutFile(ctx context.Context, key string, data []byte, contentType string) error
	DeleteFile(ctx context.Context, key string) error
	PublicPath(key string) (string, error)
}

type CreateNoteRequest struct {
	Title         string
	ParentNoteID  *uuid.UUID
	Icon          *string
	InitialBlocks [][]byte
}

type UpdateNoteRequest struct {
	ExpectedVersion int64
	Title           string
	Icon            *string
	Blocks          []BlockInput
	TagIDs          []uuid.UUID
	// Если задано, заметка сохранится, только если её updated_at не менялся с этого момента.
	ExpectedUpdatedAt *time.Time
}

type BlockInput struct {
	ID      *uuid.UUID
	Content []byte
}

const (
	MaxOperationContentBytes  = 1 << 20
	MaxOperationsContentBytes = 2 << 20
)

type ApplyOperationsRequest struct {
	BaseVersion          int64           `json:"base_version"`
	RequestID            uuid.UUID       `json:"request_id"`
	ExpectedOrderVersion *int64          `json:"expected_order_version,omitempty"`
	Operations           []NoteOperation `json:"operations"`
}

type NoteOperation struct {
	Type                 string          `json:"type"`
	BlockID              uuid.UUID       `json:"block_id"`
	ExpectedBlockVersion *int64          `json:"expected_block_version,omitempty"`
	Content              json.RawMessage `json:"content,omitempty"`
	AfterBlockID         *uuid.UUID      `json:"after_block_id,omitempty"`
}
