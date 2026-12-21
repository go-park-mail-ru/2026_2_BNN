package delivery

import (
	"context"
	"encoding/json"
	"errors"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/notes/delivery/http/api"
	"bnn/internal/pkg/utils/ctxutil"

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
	req := notes.ApplyOperationsRequest{BaseVersion: in.Body.BaseVersion, RequestID: in.Body.RequestId, ExpectedOrderVersion: in.Body.ExpectedOrderVersion}
	for _, op := range in.Body.Operations {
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
		req.Operations = append(req.Operations, notes.NoteOperation{Type: string(op.Type), BlockID: op.BlockId, ExpectedBlockVersion: op.ExpectedBlockVersion, Content: content, AfterBlockID: op.AfterBlockId})
	}
	result, err := h.uc.ApplyOperations(ctx, userID, in.Id, req)
	var conflict *models.NoteOperationConflict
	if errors.As(err, &conflict) {
		ids := append([]uuid.UUID{}, conflict.ConflictingBlockIDs...)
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
	ids := append([]uuid.UUID{}, result.AppliedBlockIDs...)
	return api.ApplyNoteOperations200JSONResponse{Version: result.Version, OrderVersion: result.OrderVersion, AppliedBlockIds: ids}, nil
}
