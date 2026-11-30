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

func TestGetCollaborators(t *testing.T) {
	owner, editor, noteID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	note := models.Note{ID: noteID, CreatedBy: owner}

	t.Run("owner gets list with logins", func(t *testing.T) {
		repo := mocks.NewMockRepo(gomock.NewController(t))
		repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(note, nil)
		repo.EXPECT().ReadCollaborators(gomock.Any(), noteID).Return([]models.Collaborator{{UserID: editor, Role: RoleEditor}}, nil)
		got, err := NewUsecase(repo, &mockAuthClient{}).GetCollaborators(context.Background(), owner, noteID)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, "user-"+editor.String()[:4], got[0].Login)
		assert.Equal(t, RoleEditor, got[0].Role)
	})

	t.Run("editor is forbidden", func(t *testing.T) {
		repo := mocks.NewMockRepo(gomock.NewController(t))
		repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(note, nil)
		repo.EXPECT().ReadCollaboratorRole(gomock.Any(), noteID, editor).Return(RoleEditor, nil)
		_, err := NewUsecase(repo, &mockAuthClient{}).GetCollaborators(context.Background(), editor, noteID)
		require.ErrorIs(t, err, models.ErrForbidden)
	})

	t.Run("stranger gets not found", func(t *testing.T) {
		stranger := uuid.NewV4()
		repo := mocks.NewMockRepo(gomock.NewController(t))
		repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(note, nil)
		repo.EXPECT().ReadCollaboratorRole(gomock.Any(), noteID, stranger).Return("", models.ErrNoteNotFound)
		_, err := NewUsecase(repo, &mockAuthClient{}).GetCollaborators(context.Background(), stranger, noteID)
		require.ErrorIs(t, err, models.ErrNoteNotFound)
	})

	t.Run("profile error", func(t *testing.T) {
		repo := mocks.NewMockRepo(gomock.NewController(t))
		repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(note, nil)
		repo.EXPECT().ReadCollaborators(gomock.Any(), noteID).Return([]models.Collaborator{{UserID: editor, Role: RoleEditor}}, nil)
		_, err := NewUsecase(repo, &mockAuthClient{err: errDB}).GetCollaborators(context.Background(), owner, noteID)
		require.ErrorIs(t, err, errDB)
	})
}
