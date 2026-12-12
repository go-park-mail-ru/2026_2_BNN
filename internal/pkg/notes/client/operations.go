package client

import (
	"context"
	"errors"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/notes/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"
	"bnn/internal/pkg/utils/grpcerr"

	uuid "github.com/satori/go.uuid"
)

func (c *Client) ApplyOperations(ctx context.Context, userID, noteID uuid.UUID, req notes.ApplyOperationsRequest) (models.NoteOperationResult, error) {
	result := models.NoteOperationResult{AppliedBlockIDs: []uuid.UUID{}}
	in := &gen.ApplyOperationsRequest{UserId: userID.String(), NoteId: noteID.String(), BaseVersion: req.BaseVersion, RequestId: req.RequestID.String(), ExpectedOrderVersion: req.ExpectedOrderVersion}
	for _, op := range req.Operations {
		in.Operations = append(in.Operations, &gen.BlockOperation{Type: op.Type, BlockId: op.BlockID.String(), ExpectedBlockVersion: op.ExpectedBlockVersion, Content: op.Content, AfterBlockId: grpcconv.OptionalUUIDToString(op.AfterBlockID)})
	}
	response, err := c.client.ApplyOperations(ctx, in)
	if err != nil {
		return result, grpcerr.FromStatus(err)
	}
	if conflict := response.GetConflict(); conflict != nil {
		err := &models.NoteOperationConflict{Code: conflict.GetCode(), CurrentVersion: conflict.GetCurrentVersion(), ConflictingBlockIDs: []uuid.UUID{}}
		for _, raw := range conflict.GetConflictingBlockIds() {
			id, parseErr := grpcconv.ParseUUID(raw)
			if parseErr != nil {
				return result, parseErr
			}
			err.ConflictingBlockIDs = append(err.ConflictingBlockIDs, id)
		}
		return result, err
	}
	out := response.GetResult()
	if out == nil {
		return result, errors.New("operation response has no result")
	}
	result.Version = out.GetVersion()
	result.OrderVersion = out.GetOrderVersion()
	for _, raw := range out.GetAppliedBlockIds() {
		id, err := grpcconv.ParseUUID(raw)
		if err != nil {
			return result, err
		}
		result.AppliedBlockIDs = append(result.AppliedBlockIDs, id)
	}
	return result, nil
}
