package usecase

import (
	"context"
	"errors"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/mocks"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func iconPath(key string) (string, error) {
	return "/note-icons/" + key, nil
}

func TestUpdateIcon(t *testing.T) {
	userID := uuid.NewV4()
	otherID := uuid.NewV4()
	noteID := uuid.NewV4()
	data := []byte("image")
	saved := models.Note{ID: noteID, CreatedBy: userID, IconImage: "/note-icons/new.webp"}
	errS3 := errors.New("s3 is down")

	tests := []struct {
		name        string
		contentType string
		prepare     func(repo *mocks.MockRepo, storage *mocks.MockFileStorage)
		expectedErr error
	}{
		{
			name:        "replace old image",
			contentType: "image/webp",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				storage.EXPECT().PublicPath(gomock.Any()).DoAndReturn(iconPath)
				storage.EXPECT().PutFile(gomock.Any(), gomock.Any(), data, "image/webp").Return(nil)
				repo.EXPECT().UpdateIcon(gomock.Any(), userID, noteID, "", "", gomock.Any()).Return("/note-icons/old.png", nil)
				storage.EXPECT().DeleteFile(gomock.Any(), "old.png").Return(nil)
				repo.EXPECT().ReadAccessibleSnapshot(gomock.Any(), userID, noteID).Return(saved, nil)
			},
		},
		{
			name:        "editor first image",
			contentType: "image/png",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: otherID}, nil)
				repo.EXPECT().ReadCollaboratorRole(gomock.Any(), noteID, userID).Return(RoleEditor, nil)
				storage.EXPECT().PublicPath(gomock.Any()).DoAndReturn(iconPath)
				storage.EXPECT().PutFile(gomock.Any(), gomock.Any(), data, "image/png").Return(nil)
				repo.EXPECT().UpdateIcon(gomock.Any(), userID, noteID, "", "", gomock.Any()).Return("", nil)
				repo.EXPECT().ReadAccessibleSnapshot(gomock.Any(), userID, noteID).Return(saved, nil)
			},
		},
		{
			name:        "unsupported type",
			contentType: "image/gif",
			prepare:     func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {},
			expectedErr: models.ErrUnsupportedFileType,
		},
		{
			name:        "viewer",
			contentType: "image/png",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: otherID}, nil)
				repo.EXPECT().ReadCollaboratorRole(gomock.Any(), noteID, userID).Return(RoleViewer, nil)
			},
			expectedErr: models.ErrForbidden,
		},
		{
			name:        "s3 error",
			contentType: "image/png",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				storage.EXPECT().PublicPath(gomock.Any()).DoAndReturn(iconPath)
				storage.EXPECT().PutFile(gomock.Any(), gomock.Any(), data, "image/png").Return(errS3)
			},
			expectedErr: errS3,
		},
		{
			name:        "repo error removes new file",
			contentType: "image/png",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				storage.EXPECT().PublicPath(gomock.Any()).DoAndReturn(iconPath)
				storage.EXPECT().PutFile(gomock.Any(), gomock.Any(), data, "image/png").Return(nil)
				repo.EXPECT().UpdateIcon(gomock.Any(), userID, noteID, "", "", gomock.Any()).Return("", errDB)
				storage.EXPECT().DeleteFile(gomock.Any(), gomock.Any()).Return(nil)
			},
			expectedErr: errDB,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mocks.NewMockRepo(ctrl)
			storage := mocks.NewMockFileStorage(ctrl)
			tt.prepare(repo, storage)

			uc := NewUsecase(repo, &mockAuthClient{})
			uc.SetIconStorage(storage)
			note, err := uc.UpdateIcon(context.Background(), userID, noteID, data, tt.contentType)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, saved, note)
		})
	}
}

func TestSetIconPreset(t *testing.T) {
	userID := uuid.NewV4()
	otherID := uuid.NewV4()
	noteID := uuid.NewV4()
	saved := models.Note{ID: noteID, CreatedBy: userID, IconPreset: "bookmark", IconColor: "#A98BF0FF"}

	tests := []struct {
		name        string
		presetID    string
		color       string
		prepare     func(repo *mocks.MockRepo, storage *mocks.MockFileStorage)
		expectedErr error
	}{
		{
			name:     "replace image",
			presetID: "bookmark",
			color:    "#a98bf0ff",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				repo.EXPECT().UpdateIcon(gomock.Any(), userID, noteID, "bookmark", "#A98BF0FF", "").Return("/note-icons/old.webp", nil)
				storage.EXPECT().DeleteFile(gomock.Any(), "old.webp").Return(nil)
				repo.EXPECT().ReadAccessibleSnapshot(gomock.Any(), userID, noteID).Return(saved, nil)
			},
		},
		{
			name:        "bad id",
			presetID:    "Book Mark",
			color:       "#A98BF0FF",
			prepare:     func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {},
			expectedErr: models.ErrValidation,
		},
		{
			name:        "unknown color",
			presetID:    "bookmark",
			color:       "#000000FF",
			prepare:     func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {},
			expectedErr: models.ErrValidation,
		},
		{
			name:     "viewer",
			presetID: "bookmark",
			color:    "#A98BF0FF",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: otherID}, nil)
				repo.EXPECT().ReadCollaboratorRole(gomock.Any(), noteID, userID).Return(RoleViewer, nil)
			},
			expectedErr: models.ErrForbidden,
		},
		{
			name:     "repo error",
			presetID: "bookmark",
			color:    "#A98BF0FF",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				repo.EXPECT().UpdateIcon(gomock.Any(), userID, noteID, "bookmark", "#A98BF0FF", "").Return("", errDB)
			},
			expectedErr: errDB,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mocks.NewMockRepo(ctrl)
			storage := mocks.NewMockFileStorage(ctrl)
			tt.prepare(repo, storage)

			uc := NewUsecase(repo, &mockAuthClient{})
			uc.SetIconStorage(storage)
			note, err := uc.SetIconPreset(context.Background(), userID, noteID, tt.presetID, tt.color)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, saved, note)
		})
	}
}

func TestDeleteIcon(t *testing.T) {
	userID := uuid.NewV4()
	otherID := uuid.NewV4()
	noteID := uuid.NewV4()
	saved := models.Note{ID: noteID, CreatedBy: userID}

	tests := []struct {
		name        string
		prepare     func(repo *mocks.MockRepo, storage *mocks.MockFileStorage)
		expectedErr error
	}{
		{
			name: "ok",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				repo.EXPECT().UpdateIcon(gomock.Any(), userID, noteID, "", "", "").Return("/note-icons/old.webp", nil)
				storage.EXPECT().DeleteFile(gomock.Any(), "old.webp").Return(nil)
				repo.EXPECT().ReadAccessibleSnapshot(gomock.Any(), userID, noteID).Return(saved, nil)
			},
		},
		{
			name: "viewer",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: otherID}, nil)
				repo.EXPECT().ReadCollaboratorRole(gomock.Any(), noteID, userID).Return(RoleViewer, nil)
			},
			expectedErr: models.ErrForbidden,
		},
		{
			name: "repo error",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				repo.EXPECT().UpdateIcon(gomock.Any(), userID, noteID, "", "", "").Return("", errDB)
			},
			expectedErr: errDB,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mocks.NewMockRepo(ctrl)
			storage := mocks.NewMockFileStorage(ctrl)
			tt.prepare(repo, storage)

			uc := NewUsecase(repo, &mockAuthClient{})
			uc.SetIconStorage(storage)
			note, err := uc.DeleteIcon(context.Background(), userID, noteID)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, saved, note)
		})
	}
}

func TestIconStorageNotConfigured(t *testing.T) {
	uc := NewUsecase(mocks.NewMockRepo(gomock.NewController(t)), &mockAuthClient{})

	_, err := uc.UpdateIcon(context.Background(), uuid.NewV4(), uuid.NewV4(), []byte("image"), "image/png")
	assert.ErrorIs(t, err, errIconsUnconfigured)

	_, err = uc.SetIconPreset(context.Background(), uuid.NewV4(), uuid.NewV4(), "bookmark", "#A98BF0FF")
	assert.ErrorIs(t, err, errIconsUnconfigured)

	_, err = uc.DeleteIcon(context.Background(), uuid.NewV4(), uuid.NewV4())
	assert.ErrorIs(t, err, errIconsUnconfigured)
}
