package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/notes/mocks"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

var errDB = errors.New("db is down")

// Обновленный мок: теперь умеет искать по логину
type mockAuthClient struct {
	exists   bool
	err      error
	userID   uuid.UUID // ID, который вернется при поиске по логину
	loginErr error     // Ошибка, если пользователь не найден
}

func (m *mockAuthClient) CheckUserExists(ctx context.Context, userID uuid.UUID) (bool, error) {
	return m.exists, m.err
}

func (m *mockAuthClient) GetUser(ctx context.Context, userID uuid.UUID) (models.User, error) {
	return models.User{ID: userID, Login: "user-" + userID.String()[:4]}, m.err
}

func (m *mockAuthClient) GetUserByLogin(ctx context.Context, login string) (uuid.UUID, error) {
	if m.loginErr != nil {
		return uuid.Nil, m.loginErr
	}
	return m.userID, nil
}

func TestGetNote(t *testing.T) {
	owner, id := uuid.NewV4(), uuid.NewV4()
	snapshot := models.Note{ID: id, CreatedBy: owner, Role: RoleOwner, Version: 3, Blocks: []models.Block{{ID: uuid.NewV4()}}, Tags: []models.Tag{{ID: uuid.NewV4(), Name: "tag"}}}
	for _, test := range []struct {
		name string
		err  error
	}{{"ok", nil}, {"not found", models.ErrNoteNotFound}, {"database failure", errDB}} {
		t.Run(test.name, func(t *testing.T) {
			repo := mocks.NewMockRepo(gomock.NewController(t))
			repo.EXPECT().ReadAccessibleSnapshot(gomock.Any(), owner, id).Return(snapshot, test.err)
			got, err := NewUsecase(repo, &mockAuthClient{}).GetNote(context.Background(), owner, id)
			if test.err != nil {
				require.ErrorIs(t, err, test.err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, snapshot, got)
		})
	}
}

func TestGetNoteUpdatedAt(t *testing.T) {
	noteID := uuid.NewV4()
	now := time.Now().UTC()

	tests := []struct {
		name        string
		prepare     func(repo *mocks.MockRepo)
		expected    time.Time
		expectedErr error
	}{
		{
			name: "ok",
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().GetNoteUpdatedAt(gomock.Any(), noteID).Return(now, nil)
			},
			expected: now,
		},
		{
			name: "error",
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().GetNoteUpdatedAt(gomock.Any(), noteID).Return(time.Time{}, errDB)
			},
			expectedErr: errDB,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mocks.NewMockRepo(ctrl)
			tt.prepare(repo)

			res, err := NewUsecase(repo, &mockAuthClient{}).GetNoteUpdatedAt(context.Background(), noteID)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expected, res)
		})
	}
}

func TestGetNotes(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockRepo(ctrl)
	userID := uuid.NewV4()
	expected := []models.Note{{ID: uuid.NewV4(), CreatedBy: userID}}

	repo.EXPECT().ReadNotes(gomock.Any(), userID, int64(10), int64(5)).Return(expected, nil)

	list, err := NewUsecase(repo, &mockAuthClient{exists: true}).GetNotes(context.Background(), userID, 10, 5)

	require.NoError(t, err)
	assert.Equal(t, expected, list)
}

func TestCreateNote(t *testing.T) {

	userID := uuid.NewV4()
	parentID := uuid.NewV4()
	icon := "📒"

	tests := []struct {
		name        string
		req         notes.CreateNoteRequest
		prepare     func(repo *mocks.MockRepo)
		expectedErr error
	}{
		{
			name: "ok",
			req:  notes.CreateNoteRequest{Title: "Заметка", Icon: &icon},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().CreateNote(gomock.Any(), gomock.Any(), gomock.Nil()).Return(nil)
			},
		},
		{
			name: "own parent",
			req:  notes.CreateNoteRequest{Title: "Заметка", ParentNoteID: &parentID},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), parentID).Return(models.Note{ID: parentID, CreatedBy: userID}, nil)
				repo.EXPECT().CreateNote(gomock.Any(), gomock.Any(), gomock.Nil()).Return(nil)
			},
		},
		{
			name: "parent not found",
			req:  notes.CreateNoteRequest{ParentNoteID: &parentID},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), parentID).Return(models.Note{}, models.ErrNoteNotFound)
			},
			expectedErr: models.ErrNoteNotFound,
		},
		{
			name: "foreign parent",
			req:  notes.CreateNoteRequest{ParentNoteID: &parentID},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), parentID).Return(models.Note{ID: parentID, CreatedBy: uuid.NewV4()}, nil)
				repo.EXPECT().ReadCollaboratorRole(gomock.Any(), parentID, userID).Return("", models.ErrNoteNotFound)
			},
			expectedErr: models.ErrNoteNotFound,
		},
		{
			name: "read parent error",
			req:  notes.CreateNoteRequest{ParentNoteID: &parentID},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), parentID).Return(models.Note{}, errDB)
			},
			expectedErr: errDB,
		},
		{
			name: "create error",
			req:  notes.CreateNoteRequest{Title: "Заметка"},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().CreateNote(gomock.Any(), gomock.Any(), gomock.Nil()).Return(errDB)
			},
			expectedErr: errDB,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mocks.NewMockRepo(ctrl)
			tt.prepare(repo)

			note, err := NewUsecase(repo, &mockAuthClient{exists: true}).CreateNote(context.Background(), userID, tt.req)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}

			require.NoError(t, err)
			assert.NotEqual(t, uuid.Nil, note.ID)
			assert.Equal(t, userID, note.CreatedBy)
			assert.Equal(t, tt.req.Title, note.Title)
			assert.Equal(t, tt.req.ParentNoteID, note.ParentNoteID)
			if tt.req.Icon != nil {
				assert.Equal(t, icon, note.Icon)
			}
		})
	}
}

func TestUpdateNote(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	blockID := uuid.NewV4()
	tagID := uuid.NewV4()
	own := models.Note{
		ID:        noteID,
		CreatedBy: userID,
		Role:      RoleOwner,
		Version:   1,
	}
	tag := models.Tag{ID: tagID, CreatedBy: userID, Name: "учёба"}

	tests := []struct {
		name        string
		req         notes.UpdateNoteRequest
		prepare     func(repo *mocks.MockRepo)
		expectedErr error
		expectedTag []models.Tag
	}{
		{
			name: "set tags",
			req:  notes.UpdateNoteRequest{ExpectedVersion: 1, Title: "t", TagIDs: []uuid.UUID{tagID}},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().
					ReadNote(gomock.Any(), noteID).
					Return(own, nil)

				repo.EXPECT().
					ReadAccessibleSnapshot(gomock.Any(), userID, noteID).
					Return(own, nil)
				repo.EXPECT().ReadUserTags(gomock.Any(), userID, []uuid.UUID{tagID}).Return([]models.Tag{tag}, nil)
				repo.EXPECT().UpdateNote(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
				repo.EXPECT().ReadAccessibleSnapshot(gomock.Any(), userID, noteID).Return(models.Note{ID: noteID, CreatedBy: userID, Tags: []models.Tag{tag}, Version: 2}, nil)
			},
			expectedTag: []models.Tag{tag},
		},
		{
			name: "tags not sent keep old",
			req:  notes.UpdateNoteRequest{ExpectedVersion: 1, Title: "t"},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().
					ReadNote(gomock.Any(), noteID).
					Return(own, nil)

				repo.EXPECT().
					ReadAccessibleSnapshot(gomock.Any(), userID, noteID).
					Return(own, nil)

				repo.EXPECT().ReadNoteTags(gomock.Any(), noteID).Return([]models.Tag{tag}, nil)
				repo.EXPECT().UpdateNote(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
				repo.EXPECT().ReadAccessibleSnapshot(gomock.Any(), userID, noteID).Return(models.Note{ID: noteID, CreatedBy: userID, Tags: []models.Tag{tag}, Version: 2}, nil)
			},
			expectedTag: []models.Tag{tag},
		},
		{
			name: "foreign tag",
			req:  notes.UpdateNoteRequest{ExpectedVersion: 1, Title: "t", TagIDs: []uuid.UUID{tagID}},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().
					ReadNote(gomock.Any(), noteID).
					Return(own, nil)

				repo.EXPECT().
					ReadAccessibleSnapshot(gomock.Any(), userID, noteID).
					Return(own, nil)

				repo.EXPECT().ReadUserTags(gomock.Any(), userID, []uuid.UUID{tagID}).Return([]models.Tag{}, nil)
			},
			expectedErr: models.ErrTagNotFound,
		},
		{
			name: "read tags error",
			req:  notes.UpdateNoteRequest{ExpectedVersion: 1, Title: "t", TagIDs: []uuid.UUID{tagID}},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().
					ReadNote(gomock.Any(), noteID).
					Return(own, nil)

				repo.EXPECT().
					ReadAccessibleSnapshot(gomock.Any(), userID, noteID).
					Return(own, nil)

				repo.EXPECT().ReadUserTags(gomock.Any(), userID, []uuid.UUID{tagID}).Return(nil, errDB)
			},
			expectedErr: errDB,
		},
		{
			name: "foreign block",
			req:  notes.UpdateNoteRequest{ExpectedVersion: 1, Title: "t", Blocks: []notes.BlockInput{{ID: &blockID}}},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().
					ReadNote(gomock.Any(), noteID).
					Return(own, nil)

				repo.EXPECT().
					ReadAccessibleSnapshot(gomock.Any(), userID, noteID).
					Return(own, nil)

			},
			expectedErr: models.ErrBlockNotFound,
		},
		{
			name: "foreign note (IDOR)",
			req:  notes.UpdateNoteRequest{ExpectedVersion: 1, Title: "t"},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: uuid.NewV4()}, nil)
				repo.EXPECT().ReadCollaboratorRole(gomock.Any(), noteID, userID).Return("", models.ErrNoteNotFound)
			},
			expectedErr: models.ErrNoteNotFound,
		},
		{
			name: "read note error",
			req:  notes.UpdateNoteRequest{ExpectedVersion: 1, Title: "t"},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{}, errDB)
			},
			expectedErr: errDB,
		},
		{
			name: "read snapshot error",
			req: notes.UpdateNoteRequest{
				ExpectedVersion: 1,
				Title:           "t",
			},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().
					ReadNote(gomock.Any(), noteID).
					Return(own, nil)

				repo.EXPECT().
					ReadAccessibleSnapshot(gomock.Any(), userID, noteID).
					Return(models.Note{}, errDB)
			},
			expectedErr: errDB,
		},
		{
			name: "save error",
			req:  notes.UpdateNoteRequest{ExpectedVersion: 1, Title: "t"},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().
					ReadNote(gomock.Any(), noteID).
					Return(own, nil)

				repo.EXPECT().
					ReadAccessibleSnapshot(gomock.Any(), userID, noteID).
					Return(own, nil)

				repo.EXPECT().ReadNoteTags(gomock.Any(), noteID).Return(nil, nil)
				repo.EXPECT().UpdateNote(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(errDB)
			},
			expectedErr: errDB,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mocks.NewMockRepo(ctrl)
			tt.prepare(repo)

			note, err := NewUsecase(repo, &mockAuthClient{exists: true}).UpdateNote(context.Background(), userID, noteID, tt.req)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expectedTag, note.Tags)
		})
	}
}

func TestUpdateNoteBlocks(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockRepo(ctrl)
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	keptID := uuid.NewV4()
	removedID := uuid.NewV4()
	header := "Шапка"
	icon := "📒"

	snapshot := models.Note{
		ID:        noteID,
		CreatedBy: userID,
		Role:      RoleOwner,
		Version:   1,
		Header:    header,
		Blocks: []models.Block{
			{ID: keptID},
			{ID: removedID},
		},
	}

	repo.EXPECT().
		ReadNote(gomock.Any(), noteID).
		Return(snapshot, nil)

	repo.EXPECT().
		ReadAccessibleSnapshot(gomock.Any(), userID, noteID).
		Return(snapshot, nil)
	repo.EXPECT().ReadNoteTags(gomock.Any(), noteID).Return(nil, nil)
	repo.EXPECT().UpdateNote(gomock.Any(), gomock.Any(), gomock.Any(), []uuid.UUID{removedID}, gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, note models.Note, blocks []models.Block, deleted []uuid.UUID, _ *time.Time, _ int64, _ uuid.UUID) error {
			require.Len(t, blocks, 2)
			assert.Equal(t, keptID, blocks[0].ID)
			assert.NotEqual(t, uuid.Nil, blocks[1].ID)
			assert.Equal(t, "Новый заголовок", note.Title)
			assert.Equal(t, header, note.Header)
			assert.Equal(t, icon, note.Icon)
			return nil
		})

	repo.EXPECT().ReadAccessibleSnapshot(gomock.Any(), userID, noteID).Return(models.Note{ID: noteID, Version: 2}, nil)
	req := notes.UpdateNoteRequest{ExpectedVersion: 1,
		Title: "Новый заголовок",
		Icon:  &icon,
		Blocks: []notes.BlockInput{
			{ID: &keptID, Content: []byte(`{"text":"старый"}`)},
			{Content: []byte(`{"text":"новый"}`)},
		},
	}
	_, err := NewUsecase(repo, &mockAuthClient{exists: true}).UpdateNote(context.Background(), userID, noteID, req)

	require.NoError(t, err)
}

func TestDeleteNote(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()

	tests := []struct {
		name        string
		prepare     func(repo *mocks.MockRepo)
		expectedErr error
	}{
		{
			name: "ok",
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: userID}, nil)
				repo.EXPECT().DeleteNote(gomock.Any(), noteID, userID).Return(nil)
			},
		},
		{
			name: "not found",
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{}, models.ErrNoteNotFound)
			},
			expectedErr: models.ErrNoteNotFound,
		},
		{
			name: "foreign note",
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(models.Note{ID: noteID, CreatedBy: uuid.NewV4()}, nil)
				repo.EXPECT().ReadCollaboratorRole(gomock.Any(), noteID, userID).Return("", models.ErrNoteNotFound)
			},
			expectedErr: models.ErrNoteNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mocks.NewMockRepo(ctrl)
			tt.prepare(repo)

			err := NewUsecase(repo, &mockAuthClient{exists: true}).DeleteNote(context.Background(), userID, noteID)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}

			require.NoError(t, err)
		})
	}
}

func TestNoteTitleTooLong(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockRepo(ctrl)
	u := NewUsecase(repo, &mockAuthClient{exists: true})
	long := strings.Repeat("я", maxTitleLength+1)
	userID := uuid.NewV4()
	noteID := uuid.NewV4()

	_, err := u.CreateNote(context.Background(), userID, notes.CreateNoteRequest{Title: long})
	assert.ErrorIs(t, err, models.ErrValidation)

	_, err = u.UpdateNote(context.Background(), userID, noteID, notes.UpdateNoteRequest{ExpectedVersion: 1, Title: long})
	assert.ErrorIs(t, err, models.ErrValidation)
}

func TestGetNote_CheckAccess(t *testing.T) {
	id := uuid.NewV4()
	for _, test := range []struct {
		role string
		err  error
	}{{"owner", nil}, {"editor", nil}, {"viewer", nil}, {"", models.ErrNoteNotFound}} {
		t.Run("role "+test.role, func(t *testing.T) {
			userID := uuid.NewV4()
			repo := mocks.NewMockRepo(gomock.NewController(t))
			repo.EXPECT().ReadAccessibleSnapshot(gomock.Any(), userID, id).Return(models.Note{ID: id, Role: test.role}, test.err)
			note, err := NewUsecase(repo, &mockAuthClient{}).GetNote(context.Background(), userID, id)
			if test.err != nil {
				require.ErrorIs(t, err, test.err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.role, note.Role)
		})
	}
}

func TestUpdateNoteBlockLimits(t *testing.T) {
	block := func(size int) notes.BlockInput {
		return notes.BlockInput{Content: []byte(`{"type":"text","text":"` + strings.Repeat("a", size) + `"}`)}
	}

	tests := []struct {
		name   string
		blocks []notes.BlockInput
	}{
		{name: "one block too large", blocks: []notes.BlockInput{block(notes.MaxOperationContentBytes)}},
		{name: "all blocks too large", blocks: []notes.BlockInput{block(notes.MaxOperationContentBytes / 2), block(notes.MaxOperationContentBytes / 2), block(notes.MaxOperationContentBytes / 2), block(notes.MaxOperationContentBytes / 2), block(100)}},
		{name: "too many blocks", blocks: make([]notes.BlockInput, maxNoteBlocks+1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockRepo(gomock.NewController(t))
			req := notes.UpdateNoteRequest{ExpectedVersion: 1, Title: "t", Blocks: tt.blocks}

			_, err := NewUsecase(repo, &mockAuthClient{exists: true}).UpdateNote(context.Background(), uuid.NewV4(), uuid.NewV4(), req)
			assert.ErrorIs(t, err, models.ErrValidation)
		})
	}
}

func TestUpdateNote_ViewerCannotEdit(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	own := models.Note{ID: noteID, CreatedBy: uuid.NewV4()}

	ctrl := gomock.NewController(t)
	repo := mocks.NewMockRepo(ctrl)

	repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(own, nil).Times(1)
	repo.EXPECT().ReadCollaboratorRole(gomock.Any(), noteID, userID).Return("viewer", nil)

	_, err := NewUsecase(repo, &mockAuthClient{exists: true}).UpdateNote(context.Background(), userID, noteID, notes.UpdateNoteRequest{ExpectedVersion: 1, Title: "new"})

	assert.ErrorIs(t, err, models.ErrForbidden)
}

func TestAddCollaborator(t *testing.T) {
	ownerID := uuid.NewV4()
	noteID := uuid.NewV4()
	targetID := uuid.NewV4()
	own := models.Note{ID: noteID, CreatedBy: ownerID}

	tests := []struct {
		name        string
		userID      uuid.UUID
		login       string
		authMock    *mockAuthClient
		prepare     func(repo *mocks.MockRepo)
		expectedErr error
	}{
		{
			name:   "owner adds collaborator",
			userID: ownerID,
			login:  "vasya",
			authMock: &mockAuthClient{
				userID: targetID, // auth вернет этот ID
			},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(own, nil)
				repo.EXPECT().AddCollaborator(gomock.Any(), noteID, targetID, "editor").Return(nil)
			},
		},
		{
			name:     "not owner tries to add",
			userID:   uuid.NewV4(),
			login:    "vasya",
			authMock: &mockAuthClient{},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(own, nil)
			},
			expectedErr: models.ErrForbidden,
		},
		{
			name:   "target user not found",
			userID: ownerID,
			login:  "unknown",
			authMock: &mockAuthClient{
				loginErr: models.ErrUserNotFound, // auth вернет ошибку
			},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(own, nil)
			},
			expectedErr: models.ErrUserNotFound,
		},
		{
			name:   "add self",
			userID: ownerID,
			login:  "owner_login",
			authMock: &mockAuthClient{
				userID: ownerID, // auth вернет ID самого владельца
			},
			prepare: func(repo *mocks.MockRepo) {
				repo.EXPECT().ReadNote(gomock.Any(), noteID).Return(own, nil)
			},
			expectedErr: models.ErrValidation,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mocks.NewMockRepo(ctrl)
			tt.prepare(repo)

			err := NewUsecase(repo, tt.authMock).AddCollaborator(context.Background(), tt.userID, noteID, tt.login, "editor")

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestValidateIcon(t *testing.T) {
	tests := []struct {
		name    string
		icon    string
		wantErr bool
	}{
		{name: "empty", icon: ""},
		{name: "simple emoji", icon: "👋"},
		{name: "emoji with skin tone", icon: "👍🏽"},
		{name: "family with zero width joiner", icon: "👨‍👩‍👧"},
		{name: "flag", icon: "🇷🇺"},
		{name: "emoji with variation selector", icon: "❤️"},
		{name: "letter", icon: "a", wantErr: true},
		{name: "digit", icon: "1", wantErr: true},
		{name: "space", icon: " ", wantErr: true},
		{name: "ascii symbol", icon: "^", wantErr: true},
		{name: "html", icon: "<script>", wantErr: true},
		{name: "emoji with text", icon: "👋 hi", wantErr: true},
		{name: "too long", icon: strings.Repeat("👋", maxIconLength+1), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateIcon(tt.icon)
			if tt.wantErr {
				assert.ErrorIs(t, err, models.ErrValidation)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestNoteInvalidIcon(t *testing.T) {
	ctrl := gomock.NewController(t)
	u := NewUsecase(mocks.NewMockRepo(ctrl), &mockAuthClient{})
	userID := uuid.NewV4()
	badIcon := "<script>"

	_, err := u.CreateNote(context.Background(), userID, notes.CreateNoteRequest{Title: "ok", Icon: &badIcon})
	assert.ErrorIs(t, err, models.ErrValidation)

	_, err = u.UpdateNote(context.Background(), userID, uuid.NewV4(), notes.UpdateNoteRequest{ExpectedVersion: 1, Title: "ok", Icon: &badIcon})
	assert.ErrorIs(t, err, models.ErrValidation)
}

func TestGetCollaboratorsRepositoryErrors(t *testing.T) {
	ownerID, otherID, noteID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()

	items := []models.Collaborator{
		{
			UserID: otherID,
			Login:  "user-" + otherID.String()[:4],
			Role:   RoleViewer,
		},
	}

	tests := []struct {
		name        string
		userID      uuid.UUID
		readErr     error
		items       []models.Collaborator
		listErr     error
		expectedErr error
	}{
		{
			name:   "owner gets participants",
			userID: ownerID,
			items:  items,
		},
		{
			name:   "empty list",
			userID: ownerID,
			items:  []models.Collaborator{},
		},
		{
			name:        "non-owner is forbidden",
			userID:      otherID,
			expectedErr: models.ErrForbidden,
		},
		{
			name:        "note not found",
			userID:      ownerID,
			readErr:     models.ErrNoteNotFound,
			expectedErr: models.ErrNoteNotFound,
		},
		{
			name:        "read note failure",
			userID:      ownerID,
			readErr:     errDB,
			expectedErr: errDB,
		},
		{
			name:        "read participants failure",
			userID:      ownerID,
			listErr:     errDB,
			expectedErr: errDB,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockRepo(gomock.NewController(t))

			repo.EXPECT().
				ReadNote(gomock.Any(), noteID).
				Return(models.Note{
					ID:        noteID,
					CreatedBy: ownerID,
				}, tt.readErr)

			if tt.readErr == nil && tt.userID != ownerID {
				repo.EXPECT().ReadCollaboratorRole(gomock.Any(), noteID, tt.userID).Return(RoleViewer, nil)
			}

			if tt.readErr == nil && tt.userID == ownerID {
				repo.EXPECT().
					ReadCollaborators(gomock.Any(), noteID).
					Return(tt.items, tt.listErr)
			}

			got, err := NewUsecase(repo, &mockAuthClient{}).
				GetCollaborators(context.Background(), tt.userID, noteID)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				require.Nil(t, got)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.items, got)
		})
	}
}
