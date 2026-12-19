package usecase

import (
	"context"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/mocks"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestAddFavorite(t *testing.T) {
	userID := uuid.NewV4()
	otherID := uuid.NewV4()
	noteID := uuid.NewV4()

	tests := []struct {
		name        string
		prepare     func(repo *mocks.MockRepo)
		expectedErr error
	}{
		{
			name: "owner",
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				repo.EXPECT().AddFavorite(gomock.Any(), userID, noteID).Return(nil)
			},
		},
		{
			name: "collaborator",
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: otherID}, nil)
				repo.EXPECT().ReadCollaboratorRole(gomock.Any(), noteID, userID).Return(RoleViewer, nil)
				repo.EXPECT().AddFavorite(gomock.Any(), userID, noteID).Return(nil)
			},
		},
		{
			name: "no access",
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: otherID}, nil)
				repo.EXPECT().ReadCollaboratorRole(gomock.Any(), noteID, userID).Return("", models.ErrNoteNotFound)
			},
			expectedErr: models.ErrNoteNotFound,
		},
		{
			name: "note not found",
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{}, models.ErrNoteNotFound)
			},
			expectedErr: models.ErrNoteNotFound,
		},
		{
			name: "repo error",
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				repo.EXPECT().AddFavorite(gomock.Any(), userID, noteID).Return(errDB)
			},
			expectedErr: errDB,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockRepo(gomock.NewController(t))
			tt.prepare(repo)

			err := NewUsecase(repo, &mockAuthClient{}).AddFavorite(context.Background(), userID, noteID)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestRemoveFavorite(t *testing.T) {
	userID := uuid.NewV4()
	otherID := uuid.NewV4()
	noteID := uuid.NewV4()

	tests := []struct {
		name        string
		prepare     func(repo *mocks.MockRepo)
		expectedErr error
	}{
		{
			name: "owner",
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				repo.EXPECT().RemoveFavorite(gomock.Any(), userID, noteID).Return(nil)
			},
		},
		{
			name: "no access",
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: otherID}, nil)
				repo.EXPECT().ReadCollaboratorRole(gomock.Any(), noteID, userID).Return("", models.ErrNoteNotFound)
			},
			expectedErr: models.ErrNoteNotFound,
		},
		{
			name: "repo error",
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				repo.EXPECT().RemoveFavorite(gomock.Any(), userID, noteID).Return(errDB)
			},
			expectedErr: errDB,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockRepo(gomock.NewController(t))
			tt.prepare(repo)

			err := NewUsecase(repo, &mockAuthClient{}).RemoveFavorite(context.Background(), userID, noteID)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestGetFavorites(t *testing.T) {
	userID := uuid.NewV4()
	expected := []models.Note{{ID: uuid.NewV4(), CreatedBy: userID}}

	t.Run("ok", func(t *testing.T) {
		repo := mocks.NewMockRepo(gomock.NewController(t))
		repo.EXPECT().ReadFavorites(gomock.Any(), userID).Return(expected, nil)

		list, err := NewUsecase(repo, &mockAuthClient{}).GetFavorites(context.Background(), userID)

		require.NoError(t, err)
		assert.Equal(t, expected, list)
	})

	t.Run("repo error", func(t *testing.T) {
		repo := mocks.NewMockRepo(gomock.NewController(t))
		repo.EXPECT().ReadFavorites(gomock.Any(), userID).Return(nil, errDB)

		_, err := NewUsecase(repo, &mockAuthClient{}).GetFavorites(context.Background(), userID)

		assert.ErrorIs(t, err, errDB)
	})
}
