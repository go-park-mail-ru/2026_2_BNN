package usecase

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	uuid "github.com/satori/go.uuid"
)

func (u *Usecase) ApplyOperations(ctx context.Context, userID, noteID uuid.UUID, req notes.ApplyOperationsRequest) (models.NoteOperationResult, error) {
	if req.BaseVersion <= 0 || req.RequestID == uuid.Nil || len(req.Operations) == 0 || len(req.Operations) > 100 {
		return models.NoteOperationResult{}, models.ErrValidation
	}
	if req.ExpectedOrderVersion != nil && *req.ExpectedOrderVersion <= 0 {
		return models.NoteOperationResult{}, models.ErrValidation
	}
	req.Operations = append([]notes.NoteOperation(nil), req.Operations...)
	inserted := map[uuid.UUID]bool{}
	totalContentBytes := 0
	for i := range req.Operations {
		op := &req.Operations[i]
		if op.BlockID == uuid.Nil {
			return models.NoteOperationResult{}, models.ErrValidation
		}
		if op.AfterBlockID != nil && (*op.AfterBlockID == uuid.Nil || *op.AfterBlockID == op.BlockID) {
			return models.NoteOperationResult{}, models.ErrValidation
		}
		switch op.Type {
		case "insert_block":
			if inserted[op.BlockID] || op.ExpectedBlockVersion != nil {
				return models.NoteOperationResult{}, models.ErrValidation
			}
			inserted[op.BlockID] = true
		case "update_block", "delete_block", "move_block":
			if !inserted[op.BlockID] && (op.ExpectedBlockVersion == nil || *op.ExpectedBlockVersion <= 0) {
				return models.NoteOperationResult{}, models.ErrValidation
			}
			if op.ExpectedBlockVersion != nil && *op.ExpectedBlockVersion <= 0 {
				return models.NoteOperationResult{}, models.ErrValidation
			}
		default:
			return models.NoteOperationResult{}, models.ErrValidation
		}
		if op.Type != "update_block" && req.ExpectedOrderVersion == nil {
			return models.NoteOperationResult{}, models.ErrValidation
		}
		if op.Type == "insert_block" || op.Type == "update_block" {
			if len(op.Content) == 0 || len(op.Content) > notes.MaxOperationContentBytes || !json.Valid(op.Content) {
				return models.NoteOperationResult{}, models.ErrValidation
			}
			var content map[string]any
			decoder := json.NewDecoder(bytes.NewReader(op.Content))
			decoder.UseNumber()
			if err := decoder.Decode(&content); err != nil || content == nil {
				return models.NoteOperationResult{}, models.ErrValidation
			}
			op.Content, _ = json.Marshal(content)
			if err := notes.ValidateTypedBlock(op.Content); err != nil {
				return models.NoteOperationResult{}, err
			}
			totalContentBytes += len(op.Content)
			if len(op.Content) > notes.MaxOperationContentBytes || totalContentBytes > notes.MaxOperationsContentBytes {
				return models.NoteOperationResult{}, models.ErrValidation
			}
		} else if len(op.Content) > 0 {
			return models.NoteOperationResult{}, models.ErrValidation
		}
		if (op.Type == "update_block" || op.Type == "delete_block") && op.AfterBlockID != nil {
			return models.NoteOperationResult{}, models.ErrValidation
		}
	}
	body, err := json.Marshal(req)
	if err != nil {
		return models.NoteOperationResult{}, models.ErrValidation
	}
	hash := sha256.Sum256(body)
	return u.repo.ApplyOperations(ctx, userID, noteID, req, hash[:])
}
