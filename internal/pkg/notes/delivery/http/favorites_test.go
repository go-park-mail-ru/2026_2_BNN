package delivery

import (
	"context"
	"errors"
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

func TestAddFavorite(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	req := api.AddFavoriteRequestObject{Id: openapi_types.UUID(noteID)}

	tests := []struct {
		name     string
		ucErr    error
		expected api.AddFavoriteResponseObject
	}{
		{name: "ok", expected: api.AddFavorite204Response{}},
		{name: "not found", ucErr: models.ErrNoteNotFound, expected: api.AddFavorite404Response{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			uc.EXPECT().AddFavorite(gomock.Any(), userID, noteID).Return(tt.ucErr)

			resp, err := NewHandler(uc).AddFavorite(ctxutil.WithUserID(context.Background(), userID), req)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, resp)
		})
	}
}

func TestRemoveFavorite(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	req := api.RemoveFavoriteRequestObject{Id: openapi_types.UUID(noteID)}

	tests := []struct {
		name     string
		ucErr    error
		expected api.RemoveFavoriteResponseObject
	}{
		{name: "ok", expected: api.RemoveFavorite204Response{}},
		{name: "not found", ucErr: models.ErrNoteNotFound, expected: api.RemoveFavorite404Response{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			uc.EXPECT().RemoveFavorite(gomock.Any(), userID, noteID).Return(tt.ucErr)

			resp, err := NewHandler(uc).RemoveFavorite(ctxutil.WithUserID(context.Background(), userID), req)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, resp)
		})
	}
}

func TestListFavorites(t *testing.T) {
	userID := uuid.NewV4()
	note := models.Note{ID: uuid.NewV4(), CreatedBy: userID, Title: "Заметка"}

	uc := mocks.NewMockUsecase(gomock.NewController(t))
	uc.EXPECT().GetFavorites(gomock.Any(), userID).Return([]models.Note{note}, nil)

	resp, err := NewHandler(uc).ListFavorites(ctxutil.WithUserID(context.Background(), userID), api.ListFavoritesRequestObject{})

	require.NoError(t, err)
	list, ok := resp.(api.ListFavorites200JSONResponse)
	require.True(t, ok)
	require.Len(t, list, 1)
	assert.Equal(t, openapi_types.UUID(note.ID), list[0].Id)
	assert.Equal(t, note.Title, list[0].Title)
}

func TestFavoritesNoUser(t *testing.T) {
	h := NewHandler(mocks.NewMockUsecase(gomock.NewController(t)))
	ctx := context.Background()

	addResp, err := h.AddFavorite(ctx, api.AddFavoriteRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.AddFavorite401Response{}, addResp)

	removeResp, err := h.RemoveFavorite(ctx, api.RemoveFavoriteRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.RemoveFavorite401Response{}, removeResp)

	listResp, err := h.ListFavorites(ctx, api.ListFavoritesRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.ListFavorites401Response{}, listResp)
}

func TestFavoritesInternalError(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	ctx := ctxutil.WithUserID(context.Background(), uuid.NewV4())
	dbErr := errors.New("db is down")

	uc.EXPECT().AddFavorite(gomock.Any(), gomock.Any(), gomock.Any()).Return(dbErr)
	uc.EXPECT().RemoveFavorite(gomock.Any(), gomock.Any(), gomock.Any()).Return(dbErr)
	uc.EXPECT().GetFavorites(gomock.Any(), gomock.Any()).Return(nil, dbErr)

	h := NewHandler(uc)

	_, err := h.AddFavorite(ctx, api.AddFavoriteRequestObject{})
	assert.ErrorIs(t, err, dbErr)

	_, err = h.RemoveFavorite(ctx, api.RemoveFavoriteRequestObject{})
	assert.ErrorIs(t, err, dbErr)

	_, err = h.ListFavorites(ctx, api.ListFavoritesRequestObject{})
	assert.ErrorIs(t, err, dbErr)
}
