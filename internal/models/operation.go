package models

import uuid "github.com/satori/go.uuid"

type NoteOperationResult struct {
	Version         int64       `json:"version"`
	OrderVersion    int64       `json:"order_version"`
	AppliedBlockIDs []uuid.UUID `json:"applied_block_ids"`
}

type NoteOperationConflict struct {
	Code                string
	CurrentVersion      int64
	ConflictingBlockIDs []uuid.UUID
}

func (e *NoteOperationConflict) Error() string { return e.Code }
func (e *NoteOperationConflict) Unwrap() error { return ErrNoteConflict }
