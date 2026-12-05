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

func TestUpdateNoteChecksVersionBeforeMissingBlock(t *testing.T) {
	tests := []struct {
		name            string
		expectedVersion int64
		expectedErr     error
	}{
		{
			name:            "stale version with deleted block",
			expectedVersion: 7,
			expectedErr:     models.ErrNoteConflict,
		},
		{
			name:            "current version with unknown block",
			expectedVersion: 8,
			expectedErr:     models.ErrBlockNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ownerID := uuid.NewV4()
			noteID := uuid.NewV4()
			missingBlockID := uuid.NewV4()

			repo := mocks.NewMockRepo(gomock.NewController(t))

			snapshot := models.Note{
				ID:        noteID,
				CreatedBy: ownerID,
				Role:      RoleOwner,
				Version:   8,
				Blocks:    []models.Block{},
			}

			gomock.InOrder(
				repo.EXPECT().
					ReadNote(gomock.Any(), noteID).
					Return(snapshot, nil),

				repo.EXPECT().
					ReadAccessibleSnapshot(
						gomock.Any(), ownerID, noteID,
					).
					Return(snapshot, nil),
			)

			_, err := NewUsecase(repo, &mockAuthClient{}).
				UpdateNote(
					context.Background(),
					ownerID,
					noteID,
					notes.UpdateNoteRequest{
						Title:           "Черновик",
						ExpectedVersion: tt.expectedVersion,
						Blocks: []notes.BlockInput{
							{
								ID: &missingBlockID,
								Content: []byte(
									`{"type":"text","text":"Правка"}`,
								),
							},
						},
					},
				)

			require.ErrorIs(t, err, tt.expectedErr)
		})
	}
}
