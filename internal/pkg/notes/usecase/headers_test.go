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

func publicPath(key string) (string, error) {
	return "/headers/" + key, nil
}

func TestUpdateHeader(t *testing.T) {
	userID := uuid.NewV4()
	otherID := uuid.NewV4()
	noteID := uuid.NewV4()
	data := []byte("image")
	saved := models.Note{ID: noteID, CreatedBy: userID, Header: "/headers/new.png"}
	errS3 := errors.New("s3 is down")

	tests := []struct {
		name        string
		contentType string
		prepare     func(repo *mocks.MockRepo, storage *mocks.MockFileStorage)
		expectedErr error
	}{
		{
			name:        "replace old header",
			contentType: "image/png",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				storage.EXPECT().PublicPath(gomock.Any()).DoAndReturn(publicPath)
				storage.EXPECT().PutFile(gomock.Any(), gomock.Any(), data, "image/png").Return(nil)
				repo.EXPECT().UpdateHeader(gomock.Any(), userID, noteID, gomock.Any(), "", "").Return("/headers/old.jpg", nil)
				storage.EXPECT().DeleteFile(gomock.Any(), "old.jpg").Return(nil)
				repo.EXPECT().ReadAccessibleSnapshot(gomock.Any(), userID, noteID).Return(saved, nil)
			},
		},
		{
			name:        "first header",
			contentType: "image/webp",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				storage.EXPECT().PublicPath(gomock.Any()).DoAndReturn(publicPath)
				storage.EXPECT().PutFile(gomock.Any(), gomock.Any(), data, "image/webp").Return(nil)
				repo.EXPECT().UpdateHeader(gomock.Any(), userID, noteID, gomock.Any(), "", "").Return("", nil)
				repo.EXPECT().ReadAccessibleSnapshot(gomock.Any(), userID, noteID).Return(saved, nil)
			},
		},
		{
			name:        "editor",
			contentType: "image/jpeg",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: otherID}, nil)
				repo.EXPECT().ReadCollaboratorRole(gomock.Any(), noteID, userID).Return(RoleEditor, nil)
				storage.EXPECT().PublicPath(gomock.Any()).DoAndReturn(publicPath)
				storage.EXPECT().PutFile(gomock.Any(), gomock.Any(), data, "image/jpeg").Return(nil)
				repo.EXPECT().UpdateHeader(gomock.Any(), userID, noteID, gomock.Any(), "", "").Return("", nil)
				repo.EXPECT().ReadAccessibleSnapshot(gomock.Any(), userID, noteID).Return(saved, nil)
			},
		},
		{
			name:        "unsupported type",
			contentType: "application/pdf",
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
			name:        "no access",
			contentType: "image/png",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{}, models.ErrNoteNotFound)
			},
			expectedErr: models.ErrNoteNotFound,
		},
		{
			name:        "s3 error",
			contentType: "image/png",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				storage.EXPECT().PublicPath(gomock.Any()).DoAndReturn(publicPath)
				storage.EXPECT().PutFile(gomock.Any(), gomock.Any(), data, "image/png").Return(errS3)
			},
			expectedErr: errS3,
		},
		{
			name:        "repo error removes new file",
			contentType: "image/png",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				storage.EXPECT().PublicPath(gomock.Any()).DoAndReturn(publicPath)
				storage.EXPECT().PutFile(gomock.Any(), gomock.Any(), data, "image/png").Return(nil)
				repo.EXPECT().UpdateHeader(gomock.Any(), userID, noteID, gomock.Any(), "", "").Return("", errDB)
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
			uc.SetHeaderStorage(storage)
			note, err := uc.UpdateHeader(context.Background(), userID, noteID, data, tt.contentType)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, saved, note)
		})
	}
}

func TestDeleteHeader(t *testing.T) {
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
				repo.EXPECT().UpdateHeader(gomock.Any(), userID, noteID, "", "", "").Return("/headers/old.png", nil)
				storage.EXPECT().DeleteFile(gomock.Any(), "old.png").Return(nil)
				repo.EXPECT().ReadAccessibleSnapshot(gomock.Any(), userID, noteID).Return(saved, nil)
			},
		},
		{
			name: "no header",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				repo.EXPECT().UpdateHeader(gomock.Any(), userID, noteID, "", "", "").Return("", nil)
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
				repo.EXPECT().UpdateHeader(gomock.Any(), userID, noteID, "", "", "").Return("", errDB)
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
			uc.SetHeaderStorage(storage)
			note, err := uc.DeleteHeader(context.Background(), userID, noteID)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, saved, note)
		})
	}
}

func TestSetHeaderPreset(t *testing.T) {
	userID := uuid.NewV4()
	otherID := uuid.NewV4()
	noteID := uuid.NewV4()
	saved := models.Note{ID: noteID, CreatedBy: userID, CoverPreset: "lagoon", CoverColor: "#73B0FFFF"}

	tests := []struct {
		name        string
		presetID    string
		color       string
		prepare     func(repo *mocks.MockRepo, storage *mocks.MockFileStorage)
		expectedErr error
	}{
		{
			name:     "replace image",
			presetID: "lagoon",
			color:    "#73B0FFFF",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				repo.EXPECT().UpdateHeader(gomock.Any(), userID, noteID, "", "lagoon", "#73B0FFFF").Return("/headers/old.png", nil)
				storage.EXPECT().DeleteFile(gomock.Any(), "old.png").Return(nil)
				repo.EXPECT().ReadAccessibleSnapshot(gomock.Any(), userID, noteID).Return(saved, nil)
			},
		},
		{
			name:     "lower case color",
			presetID: "lagoon",
			color:    "#73b0ffff",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: otherID}, nil)
				repo.EXPECT().ReadCollaboratorRole(gomock.Any(), noteID, userID).Return(RoleEditor, nil)
				repo.EXPECT().UpdateHeader(gomock.Any(), userID, noteID, "", "lagoon", "#73B0FFFF").Return("", nil)
				repo.EXPECT().ReadAccessibleSnapshot(gomock.Any(), userID, noteID).Return(saved, nil)
			},
		},
		{
			name:        "unknown preset",
			presetID:    "sea",
			color:       "#73B0FFFF",
			prepare:     func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {},
			expectedErr: models.ErrValidation,
		},
		{
			name:        "unknown color",
			presetID:    "lagoon",
			color:       "#000000FF",
			prepare:     func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {},
			expectedErr: models.ErrValidation,
		},
		{
			name:     "viewer",
			presetID: "lagoon",
			color:    "#73B0FFFF",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: otherID}, nil)
				repo.EXPECT().ReadCollaboratorRole(gomock.Any(), noteID, userID).Return(RoleViewer, nil)
			},
			expectedErr: models.ErrForbidden,
		},
		{
			name:     "repo error",
			presetID: "lagoon",
			color:    "#73B0FFFF",
			prepare: func(repo *mocks.MockRepo, storage *mocks.MockFileStorage) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				repo.EXPECT().UpdateHeader(gomock.Any(), userID, noteID, "", "lagoon", "#73B0FFFF").Return("", errDB)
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
			uc.SetHeaderStorage(storage)
			note, err := uc.SetHeaderPreset(context.Background(), userID, noteID, tt.presetID, tt.color)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, saved, note)
		})
	}
}

func TestHeaderStorageNotConfigured(t *testing.T) {
	uc := NewUsecase(mocks.NewMockRepo(gomock.NewController(t)), &mockAuthClient{})

	_, err := uc.UpdateHeader(context.Background(), uuid.NewV4(), uuid.NewV4(), []byte("image"), "image/png")
	assert.ErrorIs(t, err, errHeadersUnconfigured)

	_, err = uc.SetHeaderPreset(context.Background(), uuid.NewV4(), uuid.NewV4(), "lagoon", "#73B0FFFF")
	assert.ErrorIs(t, err, errHeadersUnconfigured)

	_, err = uc.DeleteHeader(context.Background(), uuid.NewV4(), uuid.NewV4())
	assert.ErrorIs(t, err, errHeadersUnconfigured)
}
