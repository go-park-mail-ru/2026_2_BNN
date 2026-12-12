package mcp

import (
	"errors"
	"strings"
	"testing"
	"time"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
)

func TestSearchNotesTool(t *testing.T) {
	session, uc, userID := newSession(t)
	noteID, blockID := uuid.NewV4(), uuid.NewV4()
	updated := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	long := strings.Repeat("я", maxSnippet+5)
	found := []models.Note{{
		ID: noteID, Title: "Покупки", Role: roleOwner, UpdatedAt: updated,
		Blocks: []models.Block{
			{ID: blockID, Content: []byte(`{"type":"text","text":"купить молоко"}`)},
			{ID: blockID, Content: []byte(`{"type":"text","text":"` + long + `"}`)},
			{ID: blockID, Content: []byte(`не json`)},
		},
	}}

	uc.EXPECT().SearchNotes(gomock.Any(), userID, "молоко", int64(defaultSearchLimit)).Return(found, nil)
	text, isErr := callTool(t, session, "search_notes", map[string]any{"query": "молоко"})
	assert.False(t, isErr)
	suffix := "  (block: " + blockID.String() + ")\n"
	assert.Equal(t, "- Покупки (id: "+noteID.String()+", роль: владелец, изменена: 2026-12-01)\n"+
		"  > купить **молоко**"+suffix+
		"  > "+strings.Repeat("я", maxSnippet)+snippetMore+suffix, text)

	uc.EXPECT().SearchNotes(gomock.Any(), userID, "нет", int64(5)).Return(nil, nil)
	text, _ = callTool(t, session, "search_notes", map[string]any{"query": "нет", "limit": 5})
	assert.Equal(t, nothingFound, text)

	uc.EXPECT().SearchNotes(gomock.Any(), userID, "", int64(defaultSearchLimit)).Return(nil, models.ErrValidation)
	text, isErr = callTool(t, session, "search_notes", map[string]any{"query": ""})
	assert.True(t, isErr)
	assert.Equal(t, errInvalidQuery.Error(), text)

	uc.EXPECT().SearchNotes(gomock.Any(), userID, "x", int64(defaultSearchLimit)).Return(nil, errors.New("db down"))
	text, isErr = callTool(t, session, "search_notes", map[string]any{"query": "x"})
	assert.True(t, isErr)
	assert.Equal(t, errInternal.Error(), text)

	for _, limit := range []int{-1, maxSearchLimit + 1} {
		text, isErr = callTool(t, session, "search_notes", map[string]any{"query": "x", "limit": limit})
		assert.True(t, isErr)
		assert.Equal(t, errInvalidSearchPage.Error(), text)
	}
}

func TestListOpenTasksTool(t *testing.T) {
	session, uc, userID := newSession(t)
	noteID, otherID, blockID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	task := func(text string) models.Block {
		return models.Block{ID: blockID, Content: []byte(`{"type":"checklist","text":"` + text + `"}`)}
	}
	list := []models.Note{
		{ID: noteID, Title: "Учёба", Blocks: []models.Block{task("курсач"), task("лабы")}},
		{ID: otherID, Blocks: []models.Block{task("молоко"), {ID: blockID, Content: []byte(`не json`)}}},
	}
	suffix := "  (block: " + blockID.String() + ")\n"
	want := "## Учёба (id: " + noteID.String() + ")\n" +
		"- [ ] курсач" + suffix + "- [ ] лабы" + suffix +
		"\n## " + untitled + " (id: " + otherID.String() + ")\n" +
		"- [ ] молоко" + suffix

	uc.EXPECT().GetOpenTasks(gomock.Any(), userID, (*uuid.UUID)(nil), int64(defaultTasksLimit)).Return(list, nil)
	text, isErr := callTool(t, session, "list_open_tasks", nil)
	assert.False(t, isErr)
	assert.Equal(t, want, text)

	// Пунктов ровно столько, сколько лимит, — подсказываем, что могут быть ещё.
	uc.EXPECT().GetOpenTasks(gomock.Any(), userID, &noteID, int64(3)).Return(list, nil)
	text, _ = callTool(t, session, "list_open_tasks", map[string]any{"note_id": noteID.String(), "limit": 3})
	assert.Equal(t, want+"\nПоказано пунктов: 3 — это лимит, могут быть ещё: укажи note_id или увеличь limit\n", text)

	uc.EXPECT().GetOpenTasks(gomock.Any(), userID, (*uuid.UUID)(nil), int64(defaultTasksLimit)).Return(nil, nil)
	text, _ = callTool(t, session, "list_open_tasks", nil)
	assert.Equal(t, noOpenTasks, text)

	uc.EXPECT().GetOpenTasks(gomock.Any(), userID, &noteID, int64(defaultTasksLimit)).Return(nil, models.ErrNoteNotFound)
	text, isErr = callTool(t, session, "list_open_tasks", map[string]any{"note_id": noteID.String()})
	assert.True(t, isErr)
	assert.Equal(t, errNoteNotFound.Error(), text)

	text, isErr = callTool(t, session, "list_open_tasks", map[string]any{"note_id": "bad"})
	assert.True(t, isErr)
	assert.Equal(t, errInvalidNoteID.Error(), text)

	for _, limit := range []int{-1, maxTasksLimit + 1} {
		text, isErr = callTool(t, session, "list_open_tasks", map[string]any{"limit": limit})
		assert.True(t, isErr)
		assert.Equal(t, errInvalidTasksLimit.Error(), text)
	}
}
