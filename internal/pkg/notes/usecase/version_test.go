package usecase

import (
	"context"
	"strconv"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/notes/mocks"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestWholeNoteSaveRequiresVersion(t *testing.T) {
	for _, version := range []int64{0, -1} {
		t.Run(strconv.FormatInt(version, 10), func(t *testing.T) {
			owner, id := uuid.NewV4(), uuid.NewV4()
			repo := mocks.NewMockRepo(gomock.NewController(t))
			repo.EXPECT().ReadNote(gomock.Any(), id).Return(models.Note{ID: id, CreatedBy: owner}, nil)
			_, err := NewUsecase(repo, &mockAuthClient{}).UpdateNote(context.Background(), owner, id, notes.UpdateNoteRequest{Title: "title", ExpectedVersion: version})
			require.ErrorIs(t, err, models.ErrValidation)
		})
	}
}

func TestStaleSaveWithDeletedBlockIsConflict(t *testing.T) {
	owner, id, deletedBlock := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	repo := mocks.NewMockRepo(gomock.NewController(t))
	repo.EXPECT().ReadNote(gomock.Any(), id).Return(models.Note{ID: id, CreatedBy: owner, Version: 8}, nil).Times(2)
	req := notes.UpdateNoteRequest{
		Title:           "title",
		ExpectedVersion: 7,
		Blocks:          []notes.BlockInput{{ID: &deletedBlock, Content: []byte(`{"type":"text"}`)}},
	}
	_, err := NewUsecase(repo, &mockAuthClient{}).UpdateNote(context.Background(), owner, id, req)
	require.ErrorIs(t, err, models.ErrNoteConflict)
}
