package models

import (
	"time"

	uuid "github.com/satori/go.uuid"
)

const NotificationTypeReminder = "note_reminder"

type Notification struct {
	ID            uuid.UUID
	Type          string
	ActorLogin    string
	NoteID        uuid.UUID
	NoteTitle     string
	NoteAvailable bool
	CreatedAt     time.Time
	ReadAt        *time.Time
}

type NotificationPage struct {
	Items       []Notification
	UnreadCount int64
	NextCursor  string
}
