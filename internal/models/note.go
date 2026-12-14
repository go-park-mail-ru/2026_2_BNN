package models

import (
	"time"

	uuid "github.com/satori/go.uuid"
)

type Note struct {
	OrderVersion int64
	Version      int64
	Role         string
	Attachments  []Attachment
	ID           uuid.UUID
	ParentNoteID *uuid.UUID
	Blocks       []Block
	Tags         []Tag
	CreatedBy    uuid.UUID
	Title        string
	Header       string
	CoverPreset  string
	CoverColor   string
	Icon         string
	IconPreset   string
	IconColor    string
	IconImage    string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type NoteInvite struct {
	ID        uuid.UUID
	NoteID    uuid.UUID
	Role      string
	ExpiresAt time.Time
}

type NoteInviteLink struct {
	URL       string
	Role      string
	ExpiresAt time.Time
}

type NoteInviteAcceptance struct {
	NoteID uuid.UUID
	Role   string
}
