package grpc

import (
	"context"
	"errors"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/notes/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"
	"bnn/internal/pkg/utils/grpcerr"
)

func (h *Handler) ApplyOperations(ctx context.Context, in *gen.ApplyOperationsRequest) (*gen.ApplyOperationsResponse, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	noteID, err := grpcconv.ParseUUID(in.GetNoteId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	requestID, err := grpcconv.ParseUUID(in.GetRequestId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	req := notes.ApplyOperationsRequest{BaseVersion: in.GetBaseVersion(), RequestID: requestID, ExpectedOrderVersion: in.ExpectedOrderVersion}
	for _, op := range in.GetOperations() {
		blockID, err := grpcconv.ParseUUID(op.GetBlockId())
		if err != nil {
			return nil, grpcerr.ToStatus(err)
		}
		after, err := grpcconv.ParseOptionalUUID(op.AfterBlockId)
		if err != nil {
			return nil, grpcerr.ToStatus(err)
		}
		req.Operations = append(req.Operations, notes.NoteOperation{Type: op.GetType(), BlockID: blockID, ExpectedBlockVersion: op.ExpectedBlockVersion, Content: op.GetContent(), AfterBlockID: after})
	}
	result, err := h.uc.ApplyOperations(ctx, userID, noteID, req)
	var conflict *models.NoteOperationConflict
	if errors.As(err, &conflict) {
		response := &gen.NoteOperationConflict{Code: conflict.Code, CurrentVersion: conflict.CurrentVersion}
		for _, id := range conflict.ConflictingBlockIDs {
			response.ConflictingBlockIds = append(response.ConflictingBlockIds, id.String())
		}
		return &gen.ApplyOperationsResponse{Conflict: response}, nil
	}
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	response := &gen.NoteOperationResult{Version: result.Version, OrderVersion: result.OrderVersion}
	for _, id := range result.AppliedBlockIDs {
		response.AppliedBlockIds = append(response.AppliedBlockIds, id.String())
	}
	h.publishNoteChange(noteID)
	return &gen.ApplyOperationsResponse{Result: response}, nil
}
