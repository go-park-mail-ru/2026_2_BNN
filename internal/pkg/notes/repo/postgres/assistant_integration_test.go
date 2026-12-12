package postgres_test

import (
	"context"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/notes/repo/postgres"
	notesusecase "bnn/internal/pkg/notes/usecase"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAssistantQueries(t *testing.T) {
	pool := collaborationPool(t)
	ctx := context.Background()
	owner, noteID := seedCollaboration(t, pool)
	editor, _ := seedCollaboration(t, pool)
	viewer, _ := seedCollaboration(t, pool)
	stranger, _ := seedCollaboration(t, pool)
	repo := postgres.NewRepo(pool)
	require.NoError(t, repo.AddCollaborator(ctx, noteID, editor, "editor"))
	require.NoError(t, repo.AddCollaborator(ctx, noteID, viewer, "viewer"))
	uc := notesusecase.NewUsecase(repo, nil)

	// Содержимое общей заметки: жирное «молоко» и чек-лист.
	_, err := uc.ApplyOperations(ctx, owner, noteID, insertBlocks(t, uc, owner, noteID,
		`{"type":"text","text":"купить молоко и хлеб"}`,
		`{"type":"checklist","text":"сдать курсач","checked":false}`,
		`{"type":"checklist","text":"готово","checked":true}`,
		`{"type":"checklist","text":"без отметки"}`,
	))
	require.NoError(t, err)
	child, err := uc.CreateNote(ctx, owner, notes.CreateNoteRequest{
		Title: "Молочные продукты", ParentNoteID: &noteID,
		InitialBlocks: [][]byte{[]byte(`{"type":"checklist","text":"кефир","checked":false}`)},
	})
	require.NoError(t, err)
	tagID := uuid.NewV4()
	_, err = pool.Exec(ctx, "INSERT INTO tags(id,created_by,name,color) VALUES($1,$2,$3,$4)", tagID, owner, "учёба", "#73B0FFFF")
	require.NoError(t, err)

	t.Run("role in list", func(t *testing.T) {
		for user, role := range map[uuid.UUID]string{owner: "owner", editor: "editor", viewer: "viewer"} {
			list, err := uc.GetNotes(ctx, user, 100, 0)
			require.NoError(t, err)
			found := false
			for _, n := range list {
				if n.ID == noteID {
					found = true
					assert.Equal(t, role, n.Role)
				}
			}
			assert.True(t, found)
		}
	})

	t.Run("note tags", func(t *testing.T) {
		require.NoError(t, uc.AddNoteTag(ctx, owner, noteID, " УЧЁБА "))
		require.NoError(t, uc.AddNoteTag(ctx, editor, noteID, "учёба"))
		note, err := uc.GetNote(ctx, owner, noteID)
		require.NoError(t, err)
		require.Len(t, note.Tags, 1)
		assert.Equal(t, tagID, note.Tags[0].ID)

		list, err := uc.GetNotesByTag(ctx, viewer, "Учёба", 10, 0)
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Equal(t, "viewer", list[0].Role)
		list, err = uc.GetNotesByTag(ctx, stranger, "учёба", 10, 0)
		require.NoError(t, err)
		assert.Empty(t, list)

		assert.ErrorIs(t, uc.AddNoteTag(ctx, owner, noteID, "нет такого"), models.ErrTagNotFound)
		assert.ErrorIs(t, uc.AddNoteTag(ctx, viewer, noteID, "учёба"), models.ErrForbidden)
		assert.ErrorIs(t, uc.AddNoteTag(ctx, stranger, noteID, "учёба"), models.ErrNoteNotFound)
		assert.ErrorIs(t, uc.AddNoteTag(ctx, owner, uuid.NewV4(), "учёба"), models.ErrNoteNotFound)

		require.NoError(t, uc.RemoveNoteTag(ctx, editor, noteID, "учёба"))
		require.NoError(t, uc.RemoveNoteTag(ctx, editor, noteID, "учёба"))
		note, err = uc.GetNote(ctx, owner, noteID)
		require.NoError(t, err)
		assert.Empty(t, note.Tags)

		// Редактор менял теги — владелец получил уведомление.
		page, err := uc.GetNotifications(ctx, owner, 10, "")
		require.NoError(t, err)
		assert.NotEmpty(t, page.Items)
	})

	t.Run("child notes", func(t *testing.T) {
		list, err := uc.GetChildNotes(ctx, owner, noteID)
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Equal(t, child.ID, list[0].ID)
		assert.Equal(t, "owner", list[0].Role)

		// Доступ выдаётся на каждую заметку отдельно: подзаметку владельца редактор не видит.
		list, err = uc.GetChildNotes(ctx, editor, noteID)
		require.NoError(t, err)
		assert.Empty(t, list)

		_, err = uc.GetChildNotes(ctx, stranger, noteID)
		assert.ErrorIs(t, err, models.ErrNoteNotFound)
	})

	t.Run("search", func(t *testing.T) {
		list, err := uc.SearchNotes(ctx, owner, "КУПИТЬ МОЛОКО", 10)
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Equal(t, noteID, list[0].ID)
		require.Len(t, list[0].Blocks, 1)
		assert.Contains(t, string(list[0].Blocks[0].Content), "купить")

		list, err = uc.SearchNotes(ctx, owner, "молоч", 10)
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Equal(t, child.ID, list[0].ID)
		assert.Empty(t, list[0].Blocks)

		list, err = uc.SearchNotes(ctx, viewer, "молоко", 10)
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Equal(t, "viewer", list[0].Role)

		list, err = uc.SearchNotes(ctx, stranger, "молоко", 10)
		require.NoError(t, err)
		assert.Empty(t, list)

		list, err = uc.SearchNotes(ctx, owner, "%", 10)
		require.NoError(t, err)
		assert.Empty(t, list)
	})

	t.Run("open tasks", func(t *testing.T) {
		list, err := uc.GetOpenTasks(ctx, owner, nil, 100)
		require.NoError(t, err)
		var texts []string
		for _, n := range list {
			for _, b := range n.Blocks {
				texts = append(texts, string(b.Content))
			}
		}
		// Ещё один пункт — из приветственной заметки, которую получает каждый новый пользователь.
		assert.Len(t, texts, 4)
		assert.Contains(t, texts, `{"text": "кефир", "type": "checklist", "checked": false}`)
		assert.Contains(t, texts, `{"text": "без отметки", "type": "checklist"}`)
		assert.NotContains(t, texts, `{"text": "готово", "type": "checklist", "checked": true}`)

		list, err = uc.GetOpenTasks(ctx, viewer, &noteID, 100)
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Len(t, list[0].Blocks, 2)
		assert.Equal(t, "viewer", list[0].Role)

		list, err = uc.GetOpenTasks(ctx, owner, nil, 1)
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Len(t, list[0].Blocks, 1)

		_, err = uc.GetOpenTasks(ctx, stranger, &noteID, 100)
		assert.ErrorIs(t, err, models.ErrNoteNotFound)
	})
}

func insertBlocks(t *testing.T, uc *notesusecase.Usecase, userID, noteID uuid.UUID, contents ...string) notes.ApplyOperationsRequest {
	t.Helper()
	note, err := uc.GetNote(context.Background(), userID, noteID)
	require.NoError(t, err)
	req := notes.ApplyOperationsRequest{BaseVersion: note.Version, RequestID: uuid.NewV4(), ExpectedOrderVersion: &note.OrderVersion}
	var after *uuid.UUID
	for _, content := range contents {
		id := uuid.NewV4()
		req.Operations = append(req.Operations, notes.NoteOperation{Type: "insert_block", BlockID: id, Content: []byte(content), AfterBlockID: after})
		after = &id
	}
	return req
}
