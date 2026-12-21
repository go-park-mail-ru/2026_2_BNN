package aitools

import (
	"context"
	"errors"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestCreateNoteTool(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID, parentID := uuid.NewV4(), uuid.NewV4()

	uc.EXPECT().CreateNote(gomock.Any(), userID, gomock.Any()).DoAndReturn(
		func(_ context.Context, _ uuid.UUID, req notes.CreateNoteRequest) (models.Note, error) {
			assert.Equal(t, "Покупки", req.Title)
			assert.Equal(t, &parentID, req.ParentNoteID)
			require.Len(t, req.InitialBlocks, 2)
			assert.JSONEq(t, `{"type":"checklist","text":"молоко","checked":false}`, string(req.InitialBlocks[0]))
			return models.Note{ID: noteID}, nil
		})
	lastID := uuid.NewV4()
	parent := models.Note{ID: parentID, Version: 4, OrderVersion: 2, Blocks: []models.Block{{ID: lastID}}}
	uc.EXPECT().GetNote(gomock.Any(), userID, parentID).Return(parent, nil)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, parentID, gomock.Any()).DoAndReturn(
		func(_ context.Context, _, _ uuid.UUID, req notes.ApplyOperationsRequest) (models.NoteOperationResult, error) {
			assert.Equal(t, int64(4), req.BaseVersion)
			assert.Equal(t, int64(2), *req.ExpectedOrderVersion)
			require.Len(t, req.Operations, 1)
			assert.Equal(t, opInsertBlock, req.Operations[0].Type)
			assert.Equal(t, &lastID, req.Operations[0].AfterBlockID)
			assert.JSONEq(t, `{"type":"subnote","text":"","childNoteId":"`+noteID.String()+`"}`, string(req.Operations[0].Content))
			return models.NoteOperationResult{}, nil
		})
	text, isErr := callTool(t, tools, "create_note", map[string]any{
		"title": "Покупки", "markdown": "- [ ] молоко\n- [ ] хлеб", "parent_note_id": parentID.String(),
	})
	assert.False(t, isErr)
	assert.Equal(t, "Готово: заметка создана (id: "+noteID.String()+")", text)

	uc.EXPECT().CreateNote(gomock.Any(), userID, notes.CreateNoteRequest{Title: "Пустая"}).Return(models.Note{ID: noteID}, nil)
	_, isErr = callTool(t, tools, "create_note", map[string]any{"title": "Пустая"})
	assert.False(t, isErr)

	uc.EXPECT().CreateNote(gomock.Any(), userID, gomock.Any()).Return(models.Note{}, models.ErrForbidden)
	text, isErr = callTool(t, tools, "create_note", map[string]any{"title": "Под", "parent_note_id": parentID.String()})
	assert.True(t, isErr)
	assert.Equal(t, errForbidden.Error(), text)

	uc.EXPECT().CreateNote(gomock.Any(), userID, gomock.Any()).Return(models.Note{ID: noteID}, nil)
	uc.EXPECT().GetNote(gomock.Any(), userID, parentID).Return(parent, nil).Times(2)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, parentID, gomock.Any()).Return(models.NoteOperationResult{}, models.ErrNoteConflict).Times(2)
	uc.EXPECT().DeleteNote(gomock.Any(), userID, noteID).Return(nil)
	text, isErr = callTool(t, tools, "create_note", map[string]any{"title": "Под", "parent_note_id": parentID.String()})
	assert.True(t, isErr)
	assert.Equal(t, errConflict.Error(), text)

	uc.EXPECT().CreateNote(gomock.Any(), userID, gomock.Any()).Return(models.Note{ID: noteID}, nil)
	uc.EXPECT().GetNote(gomock.Any(), userID, parentID).Return(models.Note{}, models.ErrForbidden)
	uc.EXPECT().DeleteNote(gomock.Any(), userID, noteID).Return(errors.New("db down"))
	text, isErr = callTool(t, tools, "create_note", map[string]any{"title": "Под", "parent_note_id": parentID.String()})
	assert.True(t, isErr)
	assert.Equal(t, errForbidden.Error(), text)

	text, isErr = callTool(t, tools, "create_note", map[string]any{"title": "Под", "parent_note_id": "bad"})
	assert.True(t, isErr)
	assert.Equal(t, errInvalidParentID.Error(), text)

	text, isErr = callTool(t, tools, "create_note", map[string]any{"title": "Т", "markdown": "  "})
	assert.True(t, isErr)
	assert.Equal(t, errEmptyMarkdown.Error(), text)
}

func TestAddBlocksToEnd(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID, firstID, lastID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	note := models.Note{ID: noteID, Version: 7, OrderVersion: 3, Blocks: []models.Block{{ID: firstID}, {ID: lastID}}}

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).DoAndReturn(
		func(_ context.Context, _, _ uuid.UUID, req notes.ApplyOperationsRequest) (models.NoteOperationResult, error) {
			assert.Equal(t, int64(7), req.BaseVersion)
			assert.Equal(t, int64(3), *req.ExpectedOrderVersion)
			assert.NotEqual(t, uuid.Nil, req.RequestID)
			require.Len(t, req.Operations, 2)
			assert.Equal(t, opInsertBlock, req.Operations[0].Type)
			assert.Equal(t, lastID, *req.Operations[0].AfterBlockID)
			assert.Equal(t, req.Operations[0].BlockID, *req.Operations[1].AfterBlockID)
			assert.JSONEq(t, `{"type":"heading","text":"Итоги"}`, string(req.Operations[0].Content))
			return models.NoteOperationResult{}, nil
		})

	text, isErr := callTool(t, tools, "add_blocks", map[string]any{"note_id": noteID.String(), "markdown": "# Итоги\n\nвсё сделано"})
	assert.False(t, isErr)
	assert.Equal(t, "Готово: добавлено блоков: 2", text)
}

func TestAddBlocksToEmptyNote(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID := uuid.NewV4()

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{ID: noteID, Version: 1, OrderVersion: 1}, nil)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).DoAndReturn(
		func(_ context.Context, _, _ uuid.UUID, req notes.ApplyOperationsRequest) (models.NoteOperationResult, error) {
			assert.Nil(t, req.Operations[0].AfterBlockID)
			return models.NoteOperationResult{}, nil
		})

	_, isErr := callTool(t, tools, "add_blocks", map[string]any{"note_id": noteID.String(), "markdown": "первый"})
	assert.False(t, isErr)
}

func TestAddBlocksAfterBlock(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID, firstID, lastID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	note := models.Note{ID: noteID, Version: 2, OrderVersion: 2, Blocks: []models.Block{{ID: firstID}, {ID: lastID}}}

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).DoAndReturn(
		func(_ context.Context, _, _ uuid.UUID, req notes.ApplyOperationsRequest) (models.NoteOperationResult, error) {
			assert.Equal(t, firstID, *req.Operations[0].AfterBlockID)
			return models.NoteOperationResult{}, nil
		})
	_, isErr := callTool(t, tools, "add_blocks", map[string]any{
		"note_id": noteID.String(), "markdown": "в середину", "after_block_id": firstID.String(),
	})
	assert.False(t, isErr)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil)
	text, isErr := callTool(t, tools, "add_blocks", map[string]any{
		"note_id": noteID.String(), "markdown": "текст", "after_block_id": uuid.NewV4().String(),
	})
	assert.True(t, isErr)
	assert.Equal(t, errBlockNotFound.Error(), text)

	text, isErr = callTool(t, tools, "add_blocks", map[string]any{
		"note_id": noteID.String(), "markdown": "текст", "after_block_id": "bad",
	})
	assert.True(t, isErr)
	assert.Equal(t, errInvalidAfterBlockID.Error(), text)
}

func TestAddBlocksConflict(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID := uuid.NewV4()
	conflict := &models.NoteOperationConflict{Code: "note_operation_conflict"}
	args := map[string]any{"note_id": noteID.String(), "markdown": "текст"}

	var requestIDs []uuid.UUID
	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{Version: 1, OrderVersion: 1}, nil).Times(2)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).DoAndReturn(
		func(_ context.Context, _, _ uuid.UUID, req notes.ApplyOperationsRequest) (models.NoteOperationResult, error) {
			requestIDs = append(requestIDs, req.RequestID)
			if len(requestIDs) == 1 {
				return models.NoteOperationResult{}, conflict
			}
			return models.NoteOperationResult{}, nil
		}).Times(2)
	_, isErr := callTool(t, tools, "add_blocks", args)
	assert.False(t, isErr)
	require.Len(t, requestIDs, 2)
	assert.Equal(t, requestIDs[0], requestIDs[1])

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{Version: 1, OrderVersion: 1}, nil).Times(2)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).Return(models.NoteOperationResult{}, conflict).Times(2)
	text, isErr := callTool(t, tools, "add_blocks", args)
	assert.True(t, isErr)
	assert.Equal(t, errConflict.Error(), text)
}

func TestAddBlocksRepeated(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID := uuid.NewV4()
	args := map[string]any{"note_id": noteID.String(), "markdown": "молоко\n\nхлеб"}
	reused := &models.NoteOperationConflict{Code: notes.ConflictRequestReused}

	var first notes.ApplyOperationsRequest
	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{Version: 1, OrderVersion: 1}, nil)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).DoAndReturn(
		func(_ context.Context, _, _ uuid.UUID, req notes.ApplyOperationsRequest) (models.NoteOperationResult, error) {
			first = req
			return models.NoteOperationResult{}, nil
		})
	text, isErr := callTool(t, tools, "add_blocks", args)
	assert.False(t, isErr)
	assert.Equal(t, "Готово: добавлено блоков: 2", text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{Version: 2, OrderVersion: 2}, nil)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).DoAndReturn(
		func(_ context.Context, _, _ uuid.UUID, req notes.ApplyOperationsRequest) (models.NoteOperationResult, error) {
			assert.Equal(t, first.RequestID, req.RequestID)
			require.Len(t, req.Operations, 2)
			assert.Equal(t, first.Operations[0].BlockID, req.Operations[0].BlockID)
			assert.Equal(t, first.Operations[1].BlockID, req.Operations[1].BlockID)
			return models.NoteOperationResult{}, reused
		})
	text, isErr = callTool(t, tools, "add_blocks", args)
	assert.False(t, isErr)
	assert.Equal(t, alreadyAdded, text)
}

func TestAddBlocksRequestID(t *testing.T) {
	userID, noteID := uuid.NewV4(), uuid.NewV4()
	now := time.Date(2026, 12, 15, 10, 1, 0, 0, time.UTC)
	args := addBlocksArgs{Markdown: "молоко"}

	id := addBlocksRequestID(userID, noteID, args, now)
	assert.Equal(t, id, addBlocksRequestID(userID, noteID, args, now.Add(5*time.Minute)))
	assert.NotEqual(t, id, addBlocksRequestID(userID, noteID, args, now.Add(addBlockWindow)))
	assert.NotEqual(t, id, addBlocksRequestID(userID, noteID, addBlocksArgs{Markdown: "хлеб"}, now))
	assert.NotEqual(t, id, addBlocksRequestID(userID, noteID, addBlocksArgs{Markdown: "молоко", AfterBlockID: uuid.NewV4().String()}, now))
	assert.NotEqual(t, id, addBlocksRequestID(userID, uuid.NewV4(), args, now))
	assert.NotEqual(t, id, addBlocksRequestID(uuid.NewV4(), noteID, args, now))
}

func TestAddBlocksErrors(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID := uuid.NewV4()

	text, isErr := callTool(t, tools, "add_blocks", map[string]any{"note_id": "bad", "markdown": "текст"})
	assert.True(t, isErr)
	assert.Equal(t, errInvalidNoteID.Error(), text)

	text, isErr = callTool(t, tools, "add_blocks", map[string]any{"note_id": noteID.String(), "markdown": ""})
	assert.True(t, isErr)
	assert.Equal(t, errEmptyMarkdown.Error(), text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{}, models.ErrNoteNotFound)
	text, isErr = callTool(t, tools, "add_blocks", map[string]any{"note_id": noteID.String(), "markdown": "текст"})
	assert.True(t, isErr)
	assert.Equal(t, errNoteNotFound.Error(), text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{Version: 1, OrderVersion: 1}, nil)
	uc.EXPECT().ApplyOperations(gomock.Any(), userID, noteID, gomock.Any()).Return(models.NoteOperationResult{}, models.ErrForbidden)
	text, isErr = callTool(t, tools, "add_blocks", map[string]any{"note_id": noteID.String(), "markdown": "текст"})
	assert.True(t, isErr)
	assert.Equal(t, errForbidden.Error(), text)
}
