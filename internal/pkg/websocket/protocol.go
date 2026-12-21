package ws

//go:generate go tool easyjson -all protocol.go

import (
	"encoding/json"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	"github.com/mailru/easyjson"
	uuid "github.com/satori/go.uuid"
)

const (
	EventCursorMove     = "cursor_move"
	EventNoteUpdated    = "note_updated"
	EventUserJoined     = "user_joined"
	EventUserLeft       = "user_left"
	EventUserUpdated    = "user_updated"
	EventSessionExpired = "session_expired"
	EventPresence       = "presence"
	EventAccessChanged  = "access_changed"
	EventAccessRevoked  = "access_revoked"
	EventNoteDeleted    = "note_deleted"
	EventNoteSnapshot   = "note_snapshot"
)

type Message struct {
	Type         string          `json:"type"`
	NoteID       uuid.UUID       `json:"note_id"`
	UserID       *uuid.UUID      `json:"user_id,omitempty"`
	ConnectionID *uuid.UUID      `json:"connection_id,omitempty"`
	Payload      json.RawMessage `json:"payload,omitempty"`
}

type emptyPayload struct{}

type AccessChangedPayload struct {
	Role string `json:"role"`
}
type Participant struct {
	Cursor       *CursorPayload `json:"cursor,omitempty"`
	ConnectionID uuid.UUID      `json:"connection_id"`
	UserID       uuid.UUID      `json:"user_id"`
	Login        string         `json:"login"`
	AvatarURL    *string        `json:"avatar_url"`
	Role         string         `json:"role"`
	Color        string         `json:"color"`
}
type PresencePayload struct {
	SelfConnectionID uuid.UUID     `json:"self_connection_id"`
	Participants     []Participant `json:"participants"`
}
type CursorPosition struct {
	BlockID uuid.UUID `json:"block_id"`
	Offset  int       `json:"offset"`
}
type CursorPayload struct {
	Version   int64           `json:"version"`
	BlockID   *uuid.UUID      `json:"block_id,omitempty"`
	Offset    int             `json:"offset"`
	Selection *Selection      `json:"selection,omitempty"`
	Anchor    *CursorPosition `json:"anchor,omitempty"`
	Focus     *CursorPosition `json:"focus,omitempty"`
	Color     string          `json:"color,omitempty"`
	UserName  string          `json:"user_name,omitempty"`
}
type Selection struct {
	Start int `json:"start"`
	End   int `json:"end"`
}
type BlockUpdatePayload struct {
	BlockID uuid.UUID       `json:"block_id"`
	Content json.RawMessage `json:"content"`
}
type noteBlockPayload struct {
	Version   int64           `json:"version"`
	ID        uuid.UUID       `json:"id"`
	Content   json.RawMessage `json:"content"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}
type noteTagPayload struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Color     string    `json:"color"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
type noteAttachmentPayload struct {
	ID      uuid.UUID `json:"id"`
	BlockID uuid.UUID `json:"block_id"`
	URL     string    `json:"url"`
}
type noteSnapshotPayload struct {
	OrderVersion int64                   `json:"order_version"`
	ID           uuid.UUID               `json:"id"`
	Version      int64                   `json:"version"`
	Role         string                  `json:"role"`
	ParentNoteID *uuid.UUID              `json:"parent_note_id"`
	CreatedBy    uuid.UUID               `json:"created_by"`
	Title        string                  `json:"title"`
	Header       string                  `json:"header"`
	Cover        *notes.Cover            `json:"cover"`
	Icon         string                  `json:"icon"`
	NoteIcon     *notes.Icon             `json:"note_icon"`
	Blocks       []noteBlockPayload      `json:"blocks"`
	Tags         []noteTagPayload        `json:"tags"`
	Attachments  []noteAttachmentPayload `json:"attachments"`
	CreatedAt    time.Time               `json:"created_at"`
	UpdatedAt    time.Time               `json:"updated_at"`
}

func marshalEvent(kind string, noteID uuid.UUID, userID, connectionID *uuid.UUID, payload easyjson.Marshaler) ([]byte, error) {
	data, err := easyjson.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return easyjson.Marshal(Message{Type: kind, NoteID: noteID, UserID: userID, ConnectionID: connectionID, Payload: data})
}

func marshalNoteMessage(kind string, note models.Note) ([]byte, error) {
	blocks := make([]noteBlockPayload, 0, len(note.Blocks))
	for _, b := range note.Blocks {
		var content json.RawMessage
		if len(b.Content) > 0 {
			content = json.RawMessage(b.Content)
		}
		blocks = append(blocks, noteBlockPayload{ID: b.ID, Version: b.Version, Content: content, CreatedAt: b.CreatedAt, UpdatedAt: b.UpdatedAt})
	}
	tags := make([]noteTagPayload, 0, len(note.Tags))
	for _, t := range note.Tags {
		tags = append(tags, noteTagPayload{ID: t.ID, Name: t.Name, Color: t.Color, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt})
	}
	attachments := make([]noteAttachmentPayload, 0, len(note.Attachments))
	for _, a := range note.Attachments {
		attachments = append(attachments, noteAttachmentPayload{ID: a.ID, BlockID: a.BlockID, URL: "/api/attachments/" + a.ID.String()})
	}
	return marshalEvent(kind, note.ID, nil, nil, noteSnapshotPayload{
		ID: note.ID, Version: note.Version, OrderVersion: note.OrderVersion, Role: note.Role, ParentNoteID: note.ParentNoteID, CreatedBy: note.CreatedBy,
		Title: note.Title, Header: note.Header, Cover: notes.NoteCover(note), Icon: note.Icon, NoteIcon: notes.NoteIcon(note), Blocks: blocks, Tags: tags, Attachments: attachments,
		CreatedAt: note.CreatedAt, UpdatedAt: note.UpdatedAt,
	})
}
