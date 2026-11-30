package models

import uuid "github.com/satori/go.uuid"

type Collaborator struct {
	UserID uuid.UUID
	Login  string
	Avatar string
	Role   string
}
