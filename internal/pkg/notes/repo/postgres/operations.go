package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sort"

	"bnn/internal/models"
	"bnn/internal/pkg/database"
	"bnn/internal/pkg/notes"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	uuid "github.com/satori/go.uuid"
)

func operationConflict(code string, version int64, ids ...uuid.UUID) *models.NoteOperationConflict {
	unique := map[uuid.UUID]bool{}
	for _, id := range ids {
		unique[id] = true
	}
	result := &models.NoteOperationConflict{Code: code, CurrentVersion: version, ConflictingBlockIDs: []uuid.UUID{}}
	for id := range unique {
		result.ConflictingBlockIDs = append(result.ConflictingBlockIDs, id)
	}
	sort.Slice(result.ConflictingBlockIDs, func(i, j int) bool {
		return bytes.Compare(result.ConflictingBlockIDs[i][:], result.ConflictingBlockIDs[j][:]) < 0
	})
	return result
}

func blockPosition(order []uuid.UUID, id uuid.UUID) int {
	for i, current := range order {
		if current == id {
			return i
		}
	}
	return -1
}
func insertPosition(order []uuid.UUID, id uuid.UUID, after *uuid.UUID) ([]uuid.UUID, bool) {
	position := 0
	if after != nil {
		index := blockPosition(order, *after)
		if index < 0 {
			return order, false
		}
		position = index + 1
	}
	order = append(order, uuid.Nil)
	copy(order[position+1:], order[position:])
	order[position] = id
	return order, true
}

func (r *Repo) ApplyOperations(ctx context.Context, userID, noteID uuid.UUID, req notes.ApplyOperationsRequest, hash []byte) (models.NoteOperationResult, error) {
	result := models.NoteOperationResult{AppliedBlockIDs: []uuid.UUID{}}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer rollbackNoteTx(ctx, tx)
	if err := database.LockNoteForEdit(ctx, tx, noteID, userID); err != nil {
		return result, err
	}
	var current, orderVersion int64
	if err := tx.QueryRow(ctx, "SELECT version,order_version FROM notes WHERE id=$1", noteID).Scan(&current, &orderVersion); err != nil {
		return result, err
	}
	var storedHash, storedResult []byte
	err = tx.QueryRow(ctx, "SELECT request_hash,response FROM note_operation_requests WHERE note_id=$1 AND user_id=$2 AND request_id=$3", noteID, userID, req.RequestID).Scan(&storedHash, &storedResult)
	if err == nil {
		if !bytes.Equal(hash, storedHash) {
			return result, operationConflict("note_operation_request_reused", current)
		}
		if err := json.Unmarshal(storedResult, &result); err != nil {
			return result, err
		}
		if err := tx.Commit(ctx); err != nil {
			return result, err
		}
		return result, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return result, err
	}
	var structural []uuid.UUID
	var touched []uuid.UUID
	for _, op := range req.Operations {
		touched = append(touched, op.BlockID)
		if op.Type != "update_block" {
			structural = append(structural, op.BlockID)
		}
	}
	if req.BaseVersion > current {
		return result, operationConflict("note_operation_conflict", current, touched...)
	}
	if len(structural) > 0 && (req.ExpectedOrderVersion == nil || *req.ExpectedOrderVersion != orderVersion) {
		return result, operationConflict("note_operation_conflict", current, structural...)
	}
	initial, err := NewRepo(tx).ReadBlocks(ctx, noteID)
	if err != nil {
		return result, err
	}
	original := map[uuid.UUID]models.Block{}
	blocks := map[uuid.UUID]models.Block{}
	order := make([]uuid.UUID, 0, len(initial))
	for _, block := range initial {
		original[block.ID] = block
		blocks[block.ID] = block
		order = append(order, block.ID)
	}
	inserted := map[uuid.UUID]bool{}
	seen := map[uuid.UUID]bool{}
	for _, op := range req.Operations {
		if op.Type != "insert_block" {
			block, existed := original[op.BlockID]
			if !inserted[op.BlockID] && (!existed || op.ExpectedBlockVersion == nil || *op.ExpectedBlockVersion != block.Version) {
				return result, operationConflict("note_operation_conflict", current, op.BlockID)
			}
		}
		switch op.Type {
		case "insert_block":
			if _, exists := blocks[op.BlockID]; exists {
				return result, operationConflict("note_operation_conflict", current, op.BlockID)
			}
			if _, existed := original[op.BlockID]; existed {
				return result, operationConflict("note_operation_conflict", current, op.BlockID)
			}
			var ok bool
			order, ok = insertPosition(order, op.BlockID, op.AfterBlockID)
			if !ok {
				return result, operationConflict("note_operation_conflict", current, op.BlockID, *op.AfterBlockID)
			}
			blocks[op.BlockID] = models.Block{ID: op.BlockID, Content: op.Content}
			inserted[op.BlockID] = true
		case "update_block":
			block, exists := blocks[op.BlockID]
			if !exists {
				return result, operationConflict("note_operation_conflict", current, op.BlockID)
			}
			block.Content = op.Content
			blocks[op.BlockID] = block
		case "delete_block":
			position := blockPosition(order, op.BlockID)
			if position < 0 {
				return result, operationConflict("note_operation_conflict", current, op.BlockID)
			}
			order = append(order[:position], order[position+1:]...)
			delete(blocks, op.BlockID)
		case "move_block":
			position := blockPosition(order, op.BlockID)
			if position < 0 {
				return result, operationConflict("note_operation_conflict", current, op.BlockID)
			}
			order = append(order[:position], order[position+1:]...)
			var ok bool
			order, ok = insertPosition(order, op.BlockID, op.AfterBlockID)
			if !ok {
				return result, operationConflict("note_operation_conflict", current, op.BlockID, *op.AfterBlockID)
			}
		}
		if !seen[op.BlockID] {
			result.AppliedBlockIDs = append(result.AppliedBlockIDs, op.BlockID)
			seen[op.BlockID] = true
		}
	}
	for _, block := range initial {
		if _, exists := blocks[block.ID]; !exists {
			if _, err := tx.Exec(ctx, "DELETE FROM blocks WHERE id=$1 AND note_id=$2", block.ID, noteID); err != nil {
				return result, err
			}
		}
	}
	for _, id := range order {
		block := blocks[id]
		var err error
		if _, existed := original[id]; !existed {
			_, err = tx.Exec(ctx, "INSERT INTO blocks(id,note_id,content) VALUES($1,$2,$3)", id, noteID, []byte(block.Content))
		} else if !bytes.Equal(original[id].Content, block.Content) {
			_, err = tx.Exec(ctx, "UPDATE blocks SET content=$3,updated_at=clock_timestamp() WHERE id=$1 AND note_id=$2", id, noteID, []byte(block.Content))
		}
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return result, operationConflict("note_operation_conflict", current, id)
			}
			return result, err
		}
	}
	err = tx.QueryRow(ctx, "UPDATE notes SET block_ids=$2,updated_at=clock_timestamp() WHERE id=$1 RETURNING version,order_version", noteID, order).Scan(&result.Version, &result.OrderVersion)
	if err != nil {
		return result, err
	}
	if err := database.RecordNoteEdit(ctx, tx, noteID, userID); err != nil {
		return result, err
	}
	payload, err := json.Marshal(result)
	if err != nil {
		return result, err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO note_operation_requests(note_id,user_id,request_id,request_hash,response) VALUES($1,$2,$3,$4,$5)", noteID, userID, req.RequestID, hash, payload); err != nil {
		return result, err
	}
	if err := tx.Commit(ctx); err != nil {
		return result, err
	}
	return result, nil
}
