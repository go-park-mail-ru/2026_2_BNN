package aitools

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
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
	noteID, firstID, secondID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	args := func(items ...map[string]any) map[string]any {
		return map[string]any{"note_id": noteID.String(), "items": items}
	}
	item := func(id uuid.UUID, checked bool) map[string]any {
		return map[string]any{"block_id": id.String(), "checked": checked}
	}

	uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, firstID, true).Return(nil)
	uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, secondID, false).Return(nil)
	text, isErr := callTool(t, tools, "set_checklist_items", args(item(firstID, true), item(secondID, false)))
	assert.False(t, isErr)
	assert.Equal(t, "Готово: изменено пунктов: 2 из 2\n"+
		"- "+firstID.String()+": "+itemChecked+"\n"+
		"- "+secondID.String()+": "+itemUnchecked+"\n", text)

	uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, firstID, true).Return(models.ErrBlockNotFound)
	uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, secondID, true).Return(nil)
	text, isErr = callTool(t, tools, "set_checklist_items", args(item(firstID, true), item(secondID, true)))
	assert.False(t, isErr)
	assert.Equal(t, "Готово: изменено пунктов: 1 из 2\n"+
		"- "+firstID.String()+": ошибка — "+errBlockNotFound.Error()+"\n"+
		"- "+secondID.String()+": "+itemChecked+"\n", text)

	for err, want := range map[error]error{
		models.ErrBlockNotFound: errBlockNotFound,
		models.ErrValidation:    errInvalidArgs,
		models.ErrNoteConflict:  errConflict,
	} {
		uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, firstID, true).Return(err)
		text, isErr = callTool(t, tools, "set_checklist_items", args(item(firstID, true)))
		assert.True(t, isErr)
		assert.Equal(t, want.Error(), text)
	}

	for err, want := range map[error]error{
		models.ErrForbidden:    errForbidden,
		models.ErrNoteNotFound: errNoteNotFound,
	} {
		uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, firstID, true).Return(err)
		text, isErr = callTool(t, tools, "set_checklist_items", args(item(firstID, true), item(secondID, true)))
		assert.True(t, isErr)
		assert.Equal(t, want.Error(), text)
	}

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
