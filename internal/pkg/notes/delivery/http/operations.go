package delivery

import (
	"context"
	"encoding/json"
	"errors"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/notes/delivery/http/api"
	"bnn/internal/pkg/utils/ctxutil"

	openapi_types "github.com/oapi-codegen/runtime/types"
	uuid "github.com/satori/go.uuid"
)

func (h *Handler) ApplyNoteOperations(ctx context.Context, in api.ApplyNoteOperationsRequestObject) (api.ApplyNoteOperationsResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.ApplyNoteOperations401Response{}, nil
	}
	if in.Body == nil || len(in.Body.Operations) == 0 || len(in.Body.Operations) > 100 {
		return api.ApplyNoteOperations400Response{}, nil
	}
	totalContentBytes := 0
	req := notes.ApplyOperationsRequest{BaseVersion: in.Body.BaseVersion, RequestID: uuid.UUID(in.Body.RequestId), ExpectedOrderVersion: in.Body.ExpectedOrderVersion}
	for _, op := range in.Body.Operations {
		var after *uuid.UUID
		if op.AfterBlockId != nil {
			id := uuid.UUID(*op.AfterBlockId)
			after = &id
		}
		var content []byte
		if op.Content != nil {
			var err error
			content, err = json.Marshal(op.Content)
			if err != nil {
				return api.ApplyNoteOperations400Response{}, nil
			}
			totalContentBytes += len(content)
			if len(content) > notes.MaxOperationContentBytes || totalContentBytes > notes.MaxOperationsContentBytes {
				return api.ApplyNoteOperations400Response{}, nil
			}
		}
		req.Operations = append(req.Operations, notes.NoteOperation{Type: string(op.Type), BlockID: uuid.UUID(op.BlockId), ExpectedBlockVersion: op.ExpectedBlockVersion, Content: content, AfterBlockID: after})
	}
	result, err := h.uc.ApplyOperations(ctx, userID, uuid.UUID(in.Id), req)
	var conflict *models.NoteOperationConflict
	if errors.As(err, &conflict) {
		ids := make([]openapi_types.UUID, 0, len(conflict.ConflictingBlockIDs))
		for _, id := range conflict.ConflictingBlockIDs {
			ids = append(ids, openapi_types.UUID(id))
		}
		return api.ApplyNoteOperations409JSONResponse{Code: conflict.Code, CurrentVersion: conflict.CurrentVersion, ConflictingBlockIds: ids}, nil
	}
	if errors.Is(err, models.ErrValidation) {
		return api.ApplyNoteOperations400Response{}, nil
	}
	if errors.Is(err, models.ErrForbidden) {
		return api.ApplyNoteOperations403Response{}, nil
	}
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.ApplyNoteOperations404Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	ids := make([]openapi_types.UUID, 0, len(result.AppliedBlockIDs))
	for _, id := range result.AppliedBlockIDs {
		ids = append(ids, openapi_types.UUID(id))
	}
	return api.ApplyNoteOperations200JSONResponse{Version: result.Version, OrderVersion: result.OrderVersion, AppliedBlockIds: ids}, nil
}
