package delivery

import (
	"context"
	"errors"
	"strings"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/notes/delivery/http/api"
	"bnn/internal/pkg/notes/mocks"
	"bnn/internal/pkg/utils/ctxutil"

	openapi_types "github.com/oapi-codegen/runtime/types"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestApplyNoteOperations(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	blockID := uuid.NewV4()
	afterID := openapi_types.UUID(uuid.NewV4())
	requestID := uuid.NewV4()
	orderVersion := int64(2)
	content := api.BlockContent{"type": "text", "text": "Привет"}

	body := &api.ApplyNoteOperationsJSONRequestBody{
		BaseVersion:          3,
		RequestId:            openapi_types.UUID(requestID),
		ExpectedOrderVersion: &orderVersion,
		Operations: []api.NoteOperation{
			{Type: api.InsertBlock, BlockId: openapi_types.UUID(blockID), AfterBlockId: &afterID, Content: &content},
		},
	}
	req := api.ApplyNoteOperationsRequestObject{Id: openapi_types.UUID(noteID), Body: body}

	tests := []struct {
		name     string
		result   models.NoteOperationResult
		ucErr    error
		expected api.ApplyNoteOperationsResponseObject
	}{
		{
			name:     "ok",
			result:   models.NoteOperationResult{Version: 4, OrderVersion: 3, AppliedBlockIDs: []uuid.UUID{blockID}},
			expected: api.ApplyNoteOperations200JSONResponse{Version: 4, OrderVersion: 3, AppliedBlockIds: []openapi_types.UUID{openapi_types.UUID(blockID)}},
		},
		{
			name:     "conflict",
			ucErr:    &models.NoteOperationConflict{Code: "version_conflict", CurrentVersion: 5, ConflictingBlockIDs: []uuid.UUID{blockID}},
			expected: api.ApplyNoteOperations409JSONResponse{Code: "version_conflict", CurrentVersion: 5, ConflictingBlockIds: []openapi_types.UUID{openapi_types.UUID(blockID)}},
		},
		{name: "validation", ucErr: models.ErrValidation, expected: api.ApplyNoteOperations400Response{}},
		{name: "forbidden", ucErr: models.ErrForbidden, expected: api.ApplyNoteOperations403Response{}},
		{name: "not found", ucErr: models.ErrNoteNotFound, expected: api.ApplyNoteOperations404Response{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).
				DoAndReturn(func(_ context.Context, _, _ uuid.UUID, in notes.ApplyOperationsRequest) (models.NoteOperationResult, error) {
					require.Len(t, in.Operations, 1)
					assert.Equal(t, int64(3), in.BaseVersion)
					assert.Equal(t, requestID, in.RequestID)
					assert.Equal(t, "insert_block", in.Operations[0].Type)
					assert.Equal(t, blockID, in.Operations[0].BlockID)
					assert.Equal(t, uuid.UUID(afterID), *in.Operations[0].AfterBlockID)
					assert.JSONEq(t, `{"type":"text","text":"Привет"}`, string(in.Operations[0].Content))
					return tt.result, tt.ucErr
				})

			resp, err := NewHandler(uc).ApplyNoteOperations(ctxutil.WithUserID(context.Background(), userID), req)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, resp)
		})
	}
}

func TestApplyNoteOperationsBadRequest(t *testing.T) {
	ctx := ctxutil.WithUserID(context.Background(), uuid.NewV4())
	big := api.BlockContent{"text": strings.Repeat("a", notes.MaxOperationContentBytes)}
	tooMany := make([]api.NoteOperation, 101)

	tests := []struct {
		name string
		body *api.ApplyNoteOperationsJSONRequestBody
	}{
		{name: "no body"},
		{name: "no operations", body: &api.ApplyNoteOperationsJSONRequestBody{}},
		{name: "too many operations", body: &api.ApplyNoteOperationsJSONRequestBody{Operations: tooMany}},
		{name: "content too large", body: &api.ApplyNoteOperationsJSONRequestBody{Operations: []api.NoteOperation{{Type: api.UpdateBlock, Content: &big}}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHandler(mocks.NewMockUsecase(gomock.NewController(t)))

			resp, err := h.ApplyNoteOperations(ctx, api.ApplyNoteOperationsRequestObject{Body: tt.body})

			require.NoError(t, err)
			assert.Equal(t, api.ApplyNoteOperations400Response{}, resp)
		})
	}
}

func TestApplyNoteOperationsNoUserAndInternalError(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	h := NewHandler(uc)

	resp, err := h.ApplyNoteOperations(context.Background(), api.ApplyNoteOperationsRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.ApplyNoteOperations401Response{}, resp)

	dbErr := errors.New("db is down")
	uc.EXPECT().ApplyOperations(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(models.NoteOperationResult{}, dbErr)
	body := &api.ApplyNoteOperationsJSONRequestBody{Operations: []api.NoteOperation{{Type: api.DeleteBlock}}}

	_, err = h.ApplyNoteOperations(ctxutil.WithUserID(context.Background(), uuid.NewV4()), api.ApplyNoteOperationsRequestObject{Body: body})
	assert.ErrorIs(t, err, dbErr)
}
