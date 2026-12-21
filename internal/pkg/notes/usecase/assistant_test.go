package usecase

import (
	"context"
	"strings"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/mocks"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func newAssistantUsecase(t *testing.T) (*Usecase, *mocks.MockRepo) {
	repo := mocks.NewMockRepo(gomock.NewController(t))
	return NewUsecase(repo, nil), repo
}

func TestGetNotesByTag(t *testing.T) {
	uc, repo := newAssistantUsecase(t)
	ctx := context.Background()
	userID := uuid.NewV4()
	list := []models.Note{{ID: uuid.NewV4(), Role: RoleOwner}}

	repo.EXPECT().ReadNotesByTag(ctx, userID, "учёба", int64(10), int64(5)).Return(list, nil)
	got, err := uc.GetNotesByTag(ctx, userID, "  учёба ", 10, 5)
	require.NoError(t, err)
	assert.Equal(t, list, got)

	for _, tt := range []struct {
		tag           string
		limit, offset int64
	}{{" ", 10, 0}, {"a", 0, 0}, {"a", maxListLimit + 1, 0}, {"a", 10, -1}} {
		_, err := uc.GetNotesByTag(ctx, userID, tt.tag, tt.limit, tt.offset)
		assert.ErrorIs(t, err, models.ErrValidation)
	}
}

func TestGetChildNotes(t *testing.T) {
	uc, repo := newAssistantUsecase(t)
	ctx := context.Background()
	userID, noteID := uuid.NewV4(), uuid.NewV4()
	list := []models.Note{{ID: uuid.NewV4()}}

	repo.EXPECT().ReadNote(ctx, noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
	repo.EXPECT().ReadChildNotes(ctx, userID, noteID).Return(list, nil)
	got, err := uc.GetChildNotes(ctx, userID, noteID)
	require.NoError(t, err)
	assert.Equal(t, list, got)

	repo.EXPECT().ReadNote(ctx, noteID).Return(models.Note{}, models.ErrNoteNotFound)
	_, err = uc.GetChildNotes(ctx, userID, noteID)
	assert.ErrorIs(t, err, models.ErrNoteNotFound)
}

func TestSearchNotes(t *testing.T) {
	uc, repo := newAssistantUsecase(t)
	ctx := context.Background()
	userID := uuid.NewV4()
	list := []models.Note{{ID: uuid.NewV4()}}

	repo.EXPECT().SearchNotes(ctx, userID, "молоко", int64(20)).Return(list, nil)
	got, err := uc.SearchNotes(ctx, userID, " молоко ", 20)
	require.NoError(t, err)
	assert.Equal(t, list, got)

	for _, tt := range []struct {
		query string
		limit int64
	}{{"", 20}, {"  ", 20}, {strings.Repeat("я", maxQueryLength+1), 20}, {"a", 0}, {"a", maxListLimit + 1}} {
		_, err := uc.SearchNotes(ctx, userID, tt.query, tt.limit)
		assert.ErrorIs(t, err, models.ErrValidation)
	}
}

func TestGetOpenTasks(t *testing.T) {
	uc, repo := newAssistantUsecase(t)
	ctx := context.Background()
	userID, noteID := uuid.NewV4(), uuid.NewV4()
	list := []models.Note{{ID: noteID}}

	repo.EXPECT().ReadOpenTasks(ctx, userID, (*uuid.UUID)(nil), int64(50)).Return(list, nil)
	got, err := uc.GetOpenTasks(ctx, userID, nil, 50)
	require.NoError(t, err)
	assert.Equal(t, list, got)

	repo.EXPECT().ReadNote(ctx, noteID).Return(models.Note{ID: noteID, CreatedBy: uuid.NewV4()}, nil)
	repo.EXPECT().ReadCollaboratorRole(ctx, noteID, userID).Return(RoleViewer, nil)
	repo.EXPECT().ReadOpenTasks(ctx, userID, &noteID, int64(50)).Return(list, nil)
	_, err = uc.GetOpenTasks(ctx, userID, &noteID, 50)
	require.NoError(t, err)

	repo.EXPECT().ReadNote(ctx, noteID).Return(models.Note{}, models.ErrNoteNotFound)
	_, err = uc.GetOpenTasks(ctx, userID, &noteID, 50)
	assert.ErrorIs(t, err, models.ErrNoteNotFound)

	for _, limit := range []int64{0, maxOpenTasksLimit + 1} {
		_, err = uc.GetOpenTasks(ctx, userID, nil, limit)
		assert.ErrorIs(t, err, models.ErrValidation)
	}
}

func TestChangeNoteTag(t *testing.T) {
	uc, repo := newAssistantUsecase(t)
	ctx := context.Background()
	userID, noteID := uuid.NewV4(), uuid.NewV4()

	repo.EXPECT().AddNoteTag(ctx, userID, noteID, "учёба").Return(nil)
	require.NoError(t, uc.AddNoteTag(ctx, userID, noteID, " учёба "))

	repo.EXPECT().RemoveNoteTag(ctx, userID, noteID, "учёба").Return(models.ErrTagNotFound)
	assert.ErrorIs(t, uc.RemoveNoteTag(ctx, userID, noteID, "учёба"), models.ErrTagNotFound)

	assert.ErrorIs(t, uc.AddNoteTag(ctx, userID, noteID, " "), models.ErrValidation)
	assert.ErrorIs(t, uc.RemoveNoteTag(ctx, userID, noteID, ""), models.ErrValidation)
}
