package aitools

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestListNotesTool(t *testing.T) {
	tools, uc, userID := newTools(t)

	uc.EXPECT().GetNotes(gomock.Any(), userID, int64(defaultNotesLimit), int64(0)).Return(nil, nil)
	text, isErr := callTool(t, tools, "list_notes", nil)
	assert.False(t, isErr)
	assert.Equal(t, noNotes, text)

	uc.EXPECT().GetNotes(gomock.Any(), userID, int64(5), int64(10)).Return(nil, errors.New("db down"))
	text, isErr = callTool(t, tools, "list_notes", map[string]any{"limit": 5, "offset": 10})
	assert.True(t, isErr)
	assert.Equal(t, errInternal.Error(), text)

	for _, args := range []map[string]any{{"limit": 101}, {"limit": -1}, {"offset": -1}} {
		text, isErr = callTool(t, tools, "list_notes", args)
		assert.True(t, isErr)
		assert.Equal(t, errInvalidPage.Error(), text)
	}

	parentID, childID := uuid.NewV4(), uuid.NewV4()
	updated := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	tree := []models.Note{
		{ID: childID, ParentNoteID: &parentID, Title: "Подзаметка", Role: roleOwner, UpdatedAt: updated},
		{ID: parentID, Title: "План", Role: roleOwner, UpdatedAt: updated},
	}
	uc.EXPECT().GetNotes(gomock.Any(), userID, int64(defaultNotesLimit), int64(0)).Return(tree, nil)
	text, _ = callTool(t, tools, "list_notes", nil)
	assert.Equal(t, "- План (id: "+parentID.String()+", роль: владелец, изменена: 2026-12-01)\n"+
		"  - Подзаметка (id: "+childID.String()+", роль: владелец, изменена: 2026-12-01)\n", text)

	uc.EXPECT().GetNotesByTag(gomock.Any(), userID, "учёба", int64(defaultNotesLimit), int64(0)).Return(tree[:1], nil)
	text, _ = callTool(t, tools, "list_notes", map[string]any{"tag": "учёба"})
	assert.Equal(t, "- Подзаметка (id: "+childID.String()+", роль: владелец, родитель: "+parentID.String()+", изменена: 2026-12-01)\n", text)

	uc.EXPECT().GetNotesByTag(gomock.Any(), userID, "учёба", int64(defaultNotesLimit), int64(0)).Return(nil, models.ErrValidation)
	text, isErr = callTool(t, tools, "list_notes", map[string]any{"tag": "учёба"})
	assert.True(t, isErr)
	assert.Equal(t, errInvalidArgs.Error(), text)
}

func TestGetNoteTool(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID := uuid.NewV4()

	childID := uuid.NewV4()
	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{Title: "План", Role: roleViewer}, nil)
	uc.EXPECT().GetChildNotes(gomock.Any(), userID, noteID).Return([]models.Note{{ID: childID, Title: "Подзаметка"}}, nil)
	text, isErr := callTool(t, tools, "get_note", map[string]any{"note_id": noteID.String()})
	assert.False(t, isErr)
	assert.Equal(t, "# План\nРоль: читатель\n\n"+emptyNote+"\n\nПодзаметки:\n- Подзаметка (id: "+childID.String()+")\n", text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{Title: "План"}, nil)
	uc.EXPECT().GetChildNotes(gomock.Any(), userID, noteID).Return(nil, errors.New("db down"))
	text, isErr = callTool(t, tools, "get_note", map[string]any{"note_id": noteID.String()})
	assert.True(t, isErr)
	assert.Equal(t, errInternal.Error(), text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{}, models.ErrNoteNotFound)
	text, isErr = callTool(t, tools, "get_note", map[string]any{"note_id": noteID.String()})
	assert.True(t, isErr)
	assert.Equal(t, errNoteNotFound.Error(), text)

	text, isErr = callTool(t, tools, "get_note", map[string]any{"note_id": "bad"})
	assert.True(t, isErr)
	assert.Equal(t, errInvalidNoteID.Error(), text)
}

func TestSetChecklistItemsTool(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID, firstID, secondID, textID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	note := models.Note{ID: noteID, Version: 7, Blocks: []models.Block{
		{ID: firstID, Version: 2, Content: []byte(`{"type":"checklist","text":"Молоко","checked":false}`)},
		{ID: secondID, Version: 3, Content: []byte(`{"type":"checklist","text":"Хлеб","checked":true}`)},
		{ID: textID, Version: 1, Content: []byte(`{"type":"text","text":"Просто текст"}`)},
	}}
	args := func(items ...map[string]any) map[string]any {
		return map[string]any{"note_id": noteID.String(), "items": items}
	}
	item := func(id uuid.UUID, checked bool) map[string]any {
		return map[string]any{"block_id": id.String(), "checked": checked}
	}

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).
		DoAndReturn(func(_, _, _ any, req notes.ApplyOperationsRequest) (models.NoteOperationResult, error) {
			assert.Equal(t, int64(7), req.BaseVersion)
			assert.NotEqual(t, uuid.Nil, req.RequestID)
			require.Len(t, req.Operations, 2)
			assert.Equal(t, notes.NoteOperation{
				Type: opUpdateBlock, BlockID: firstID, ExpectedBlockVersion: lo.ToPtr(int64(2)),
				Content: []byte(`{"checked":true,"text":"Молоко","type":"checklist"}`),
			}, req.Operations[0])
			assert.Equal(t, notes.NoteOperation{
				Type: opUpdateBlock, BlockID: secondID, ExpectedBlockVersion: lo.ToPtr(int64(3)),
				Content: []byte(`{"checked":false,"text":"Хлеб","type":"checklist"}`),
			}, req.Operations[1])
			return models.NoteOperationResult{}, nil
		})
	text, isErr := callTool(t, tools, "set_checklist_items", args(item(firstID, true), item(secondID, false), item(firstID, true)))
	assert.False(t, isErr)
	assert.Equal(t, "Готово: изменено пунктов: 2 из 2\n"+
		"- "+firstID.String()+": "+itemChecked+"\n"+
		"- "+secondID.String()+": "+itemUnchecked+"\n", text)

	missingID := uuid.NewV4()
	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).
		DoAndReturn(func(_, _, _ any, req notes.ApplyOperationsRequest) (models.NoteOperationResult, error) {
			require.Len(t, req.Operations, 1)
			assert.Equal(t, firstID, req.Operations[0].BlockID)
			return models.NoteOperationResult{}, nil
		})
	text, isErr = callTool(t, tools, "set_checklist_items", args(item(missingID, true), item(textID, true), item(firstID, true)))
	assert.False(t, isErr)
	assert.Equal(t, "Готово: изменено пунктов: 1 из 3\n"+
		"- "+missingID.String()+": ошибка — "+errBlockNotFound.Error()+"\n"+
		"- "+textID.String()+": ошибка — "+errNotChecklist.Error()+"\n"+
		"- "+firstID.String()+": "+itemChecked+"\n", text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil)
	text, isErr = callTool(t, tools, "set_checklist_items", args(item(missingID, true), item(textID, true)))
	assert.True(t, isErr)
	assert.Equal(t, errNotChecklist.Error(), text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{ID: noteID, Blocks: []models.Block{{ID: firstID, Content: []byte(`не json`)}}}, nil)
	text, isErr = callTool(t, tools, "set_checklist_items", args(item(firstID, true)))
	assert.True(t, isErr)
	assert.Equal(t, errNotChecklist.Error(), text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil).Times(2)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).Return(models.NoteOperationResult{}, models.ErrNoteConflict)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).Return(models.NoteOperationResult{}, nil)
	text, isErr = callTool(t, tools, "set_checklist_items", args(item(firstID, true)))
	assert.False(t, isErr)
	assert.True(t, strings.HasPrefix(text, "Готово: изменено пунктов: 1 из 1\n"), text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil).Times(2)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).Return(models.NoteOperationResult{}, models.ErrNoteConflict).Times(2)
	text, isErr = callTool(t, tools, "set_checklist_items", args(item(firstID, true)))
	assert.True(t, isErr)
	assert.Equal(t, errConflict.Error(), text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).Return(models.NoteOperationResult{}, models.ErrForbidden)
	text, isErr = callTool(t, tools, "set_checklist_items", args(item(firstID, true)))
	assert.True(t, isErr)
	assert.Equal(t, errForbidden.Error(), text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{}, models.ErrNoteNotFound)
	text, isErr = callTool(t, tools, "set_checklist_items", args(item(firstID, true)))
	assert.True(t, isErr)
	assert.Equal(t, errNoteNotFound.Error(), text)

	text, isErr = callTool(t, tools, "set_checklist_items", map[string]any{"note_id": "bad", "items": []map[string]any{item(firstID, true)}})
	assert.True(t, isErr)
	assert.Equal(t, errInvalidNoteID.Error(), text)

	text, isErr = callTool(t, tools, "set_checklist_items", args(item(firstID, true), map[string]any{"block_id": "bad", "checked": true}))
	assert.True(t, isErr)
	assert.Equal(t, errInvalidBlockID.Error(), text)

	text, isErr = callTool(t, tools, "set_checklist_items", args())
	assert.True(t, isErr)
	assert.Equal(t, errInvalidItems.Error(), text)

	many := make([]map[string]any, maxChecklistItems+1)
	for i := range many {
		many[i] = item(firstID, true)
	}
	text, isErr = callTool(t, tools, "set_checklist_items", args(many...))
	assert.True(t, isErr)
	assert.Equal(t, errInvalidItems.Error(), text)
}

func TestListFavoritesTool(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID := uuid.NewV4()
	updated := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	uc.EXPECT().GetFavorites(gomock.Any(), userID).Return([]models.Note{{ID: noteID, Title: "Важное", UpdatedAt: updated}}, nil)
	text, isErr := callTool(t, tools, "list_favorites", nil)
	assert.False(t, isErr)
	assert.Equal(t, "- Важное (id: "+noteID.String()+", изменена: 2026-12-01)\n", text)

	uc.EXPECT().GetFavorites(gomock.Any(), userID).Return(nil, nil)
	text, _ = callTool(t, tools, "list_favorites", nil)
	assert.Equal(t, noFavorites, text)

	uc.EXPECT().GetFavorites(gomock.Any(), userID).Return(nil, errors.New("db down"))
	text, isErr = callTool(t, tools, "list_favorites", nil)
	assert.True(t, isErr)
	assert.Equal(t, errInternal.Error(), text)
}

func TestCut(t *testing.T) {
	assert.Equal(t, "коротко", cut("коротко"))

	text := cut(strings.Repeat("я", maxResultRunes+10))
	assert.True(t, strings.HasSuffix(text, resultCut))
	assert.Equal(t, maxResultRunes+utf8.RuneCountInString(resultCut), utf8.RuneCountInString(text))
}
