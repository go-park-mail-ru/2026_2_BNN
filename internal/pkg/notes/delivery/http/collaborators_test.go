package delivery

import (
	"context"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/delivery/http/api"
	"bnn/internal/pkg/notes/mocks"
	"bnn/internal/pkg/utils/ctxutil"

	openapi_types "github.com/oapi-codegen/runtime/types"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestListCollaborators(t *testing.T) {
	userID, noteID := uuid.NewV4(), uuid.NewV4()
	anna := models.Collaborator{UserID: uuid.NewV4(), Login: "anna", Role: "editor"}
	avatar := "/avatars/bob.png"
	bob := models.Collaborator{UserID: uuid.NewV4(), Login: "bob", Avatar: avatar, Role: "viewer"}

	tests := []struct {
		name  string
		list  []models.Collaborator
		err   error
		check func(t *testing.T, resp api.ListCollaboratorsResponseObject)
	}{
		{"ok", []models.Collaborator{anna, bob}, nil, func(t *testing.T, resp api.ListCollaboratorsResponseObject) {
			got, ok := resp.(api.ListCollaborators200JSONResponse)
			require.True(t, ok)
			require.Len(t, got.Items, 2)
			assert.Equal(t, openapi_types.UUID(anna.UserID), got.Items[0].UserId)
			assert.Nil(t, got.Items[0].AvatarUrl)
			assert.Equal(t, avatar, *got.Items[1].AvatarUrl)
			assert.Equal(t, api.CollaboratorRole("viewer"), got.Items[1].Role)
		}},
		{"empty", []models.Collaborator{}, nil, func(t *testing.T, resp api.ListCollaboratorsResponseObject) {
			got, ok := resp.(api.ListCollaborators200JSONResponse)
			require.True(t, ok)
			assert.NotNil(t, got.Items)
			assert.Empty(t, got.Items)
		}},
		{"not owner", nil, models.ErrForbidden, func(t *testing.T, resp api.ListCollaboratorsResponseObject) {
			assert.IsType(t, api.ListCollaborators403Response{}, resp)
		}},
		{"no access", nil, models.ErrNoteNotFound, func(t *testing.T, resp api.ListCollaboratorsResponseObject) {
			assert.IsType(t, api.ListCollaborators404Response{}, resp)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			uc.EXPECT().GetCollaborators(gomock.Any(), userID, noteID).Return(tt.list, tt.err)
			ctx := ctxutil.WithUserID(context.Background(), userID)
			resp, err := NewHandler(uc).ListCollaborators(ctx, api.ListCollaboratorsRequestObject{Id: openapi_types.UUID(noteID)})
			require.NoError(t, err)
			tt.check(t, resp)
		})
	}

	t.Run("unauthorized", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		resp, err := NewHandler(uc).ListCollaborators(context.Background(), api.ListCollaboratorsRequestObject{Id: openapi_types.UUID(noteID)})
		require.NoError(t, err)
		assert.IsType(t, api.ListCollaborators401Response{}, resp)
	})
}
