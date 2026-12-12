package mcp

import (
	"testing"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
)

func TestNoteTagTools(t *testing.T) {
	session, uc, userID := newSession(t)
	noteID := uuid.NewV4()
	args := map[string]any{"note_id": noteID.String(), "tag": " учёба "}

	uc.EXPECT().AddNoteTag(gomock.Any(), userID, noteID, " учёба ").Return(nil)
	text, isErr := callTool(t, session, "add_note_tag", args)
	assert.False(t, isErr)
	assert.Equal(t, "Готово: тег «учёба» на заметке", text)

	uc.EXPECT().RemoveNoteTag(gomock.Any(), userID, noteID, " учёба ").Return(nil)
	text, isErr = callTool(t, session, "remove_note_tag", args)
	assert.False(t, isErr)
	assert.Equal(t, "Готово: тега «учёба» на заметке нет", text)

	for err, want := range map[error]error{
		models.ErrTagNotFound:  errTagNotFound,
		models.ErrForbidden:    errForbidden,
		models.ErrNoteNotFound: errNoteNotFound,
		models.ErrValidation:   errInvalidArgs,
	} {
		uc.EXPECT().AddNoteTag(gomock.Any(), userID, noteID, " учёба ").Return(err)
		text, isErr = callTool(t, session, "add_note_tag", args)
		assert.True(t, isErr)
		assert.Equal(t, want.Error(), text)
	}

	text, isErr = callTool(t, session, "remove_note_tag", map[string]any{"note_id": "bad", "tag": "x"})
	assert.True(t, isErr)
	assert.Equal(t, errInvalidNoteID.Error(), text)
}
