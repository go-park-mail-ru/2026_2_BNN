package mcp

import (
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestUpdateBlockTool(t *testing.T) {
	session, uc, userID := newSession(t)
	noteID, blockID := uuid.NewV4(), uuid.NewV4()
	note := models.Note{ID: noteID, Version: 7, Blocks: []models.Block{
		{ID: blockID, Version: 3, Content: []byte(`{"type":"checklist","text":"старое","checked":true,"color":"red"}`)},
	}}
	args := func(markdown string) map[string]any {
		return map[string]any{"note_id": noteID.String(), "block_id": blockID.String(), "markdown": markdown}
	}

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).
		DoAndReturn(func(_, _, _ any, req notes.ApplyOperationsRequest) (models.NoteOperationResult, error) {
			assert.Equal(t, int64(7), req.BaseVersion)
			require.Len(t, req.Operations, 1)
			op := req.Operations[0]
			assert.Equal(t, opUpdateBlock, op.Type)
			assert.Equal(t, blockID, op.BlockID)
			assert.Equal(t, int64(3), *op.ExpectedBlockVersion)
			// Тип, отметка и незнакомые поля сохраняются, меняется только текст.
			assert.JSONEq(t, `{"type":"checklist","text":"новое слово","checked":true,"color":"red"}`, string(op.Content))
			return models.NoteOperationResult{}, nil
		})
	text, isErr := callTool(t, session, "update_block", args("новое **слово**"))
	assert.False(t, isErr)
	assert.Equal(t, "Готово: текст блока заменён", text)

	// Конфликт — перечитываем заметку и повторяем один раз.
	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil).Times(2)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).Return(models.NoteOperationResult{}, models.ErrNoteConflict)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).Return(models.NoteOperationResult{}, nil)
	_, isErr = callTool(t, session, "update_block", args("ещё раз"))
	assert.False(t, isErr)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil).Times(2)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).Return(models.NoteOperationResult{}, models.ErrNoteConflict).Times(2)
	text, isErr = callTool(t, session, "update_block", args("ещё раз"))
	assert.True(t, isErr)
	assert.Equal(t, errConflict.Error(), text)
}

func TestUpdateBlockToolErrors(t *testing.T) {
	session, uc, userID := newSession(t)
	noteID, blockID, imageID, brokenID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	note := models.Note{ID: noteID, Blocks: []models.Block{
		{ID: blockID, Content: []byte(`{"type":"text","text":"a"}`)},
		{ID: imageID, Content: []byte(`{"type":"image","text":"фото.png"}`)},
		{ID: brokenID, Content: []byte(`не json`)},
	}}
	call := func(noteArg, blockArg, markdown string) (string, bool) {
		return callTool(t, session, "update_block", map[string]any{"note_id": noteArg, "block_id": blockArg, "markdown": markdown})
	}

	tests := []struct {
		name    string
		blockID uuid.UUID
		want    error
	}{
		{"image", imageID, errBlockNotEditable},
		{"missing", uuid.NewV4(), errBlockNotFound},
		{"broken", brokenID, errInternal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil)
			text, isErr := call(noteID.String(), tt.blockID.String(), "текст")
			assert.True(t, isErr)
			assert.Equal(t, tt.want.Error(), text)
		})
	}

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{}, models.ErrNoteNotFound)
	text, _ := call(noteID.String(), blockID.String(), "текст")
	assert.Equal(t, errNoteNotFound.Error(), text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).Return(models.NoteOperationResult{}, models.ErrForbidden)
	text, _ = call(noteID.String(), blockID.String(), "текст")
	assert.Equal(t, errForbidden.Error(), text)

	text, _ = call(noteID.String(), blockID.String(), "первый\n\nвторой")
	assert.Equal(t, errOneBlock.Error(), text)
	text, _ = call(noteID.String(), blockID.String(), "  ")
	assert.Equal(t, errEmptyMarkdown.Error(), text)
	text, _ = call("bad", blockID.String(), "текст")
	assert.Equal(t, errInvalidNoteID.Error(), text)
	text, _ = call(noteID.String(), "bad", "текст")
	assert.Equal(t, errInvalidBlockID.Error(), text)
}
