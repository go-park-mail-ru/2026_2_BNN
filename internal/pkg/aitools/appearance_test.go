package aitools

import (
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestSetNoteIconTool(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID := uuid.NewV4()

	tests := []struct {
		name   string
		args   map[string]any
		preset string
		color  string
	}{
		{"by id", map[string]any{"preset": "book", "color": "#F47C7CFF"}, "book", "#F47C7CFF"},
		{"by label", map[string]any{"preset": "Чтение", "color": "мятный"}, "book", "#5CC9A7FF"},
		{"default color", map[string]any{"preset": " chef-hat "}, "chef-hat", "#73B0FFFF"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.args["note_id"] = noteID.String()
			uc.EXPECT().SetIconPreset(gomock.Any(), userID, noteID, tt.preset, tt.color).Return(models.Note{}, nil)
			text, isErr := callTool(t, tools, "set_note_icon", tt.args)
			assert.False(t, isErr)
			assert.Equal(t, "Готово: иконка заметки изменена", text)
		})
	}
}

func TestSetNoteCoverTool(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID := uuid.NewV4()

	uc.EXPECT().SetHeaderPreset(gomock.Any(), userID, noteID, "dunes", "#A98BF0FF").Return(models.Note{}, nil)
	text, isErr := callTool(t, tools, "set_note_cover", map[string]any{"note_id": noteID.String(), "preset": "Дюны", "color": "сиреневый"})
	assert.False(t, isErr)
	assert.Equal(t, "Готово: шапка заметки изменена", text)
}

func TestAppearanceToolErrors(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID := uuid.NewV4().String()

	tests := []struct {
		name string
		tool string
		args map[string]any
		want error
	}{
		{"bad note id", "set_note_icon", map[string]any{"note_id": "x", "preset": "book"}, errInvalidNoteID},
		{"unknown icon", "set_note_icon", map[string]any{"note_id": noteID, "preset": "rocket"}, errUnknownIcon},
		{"cover as icon", "set_note_icon", map[string]any{"note_id": noteID, "preset": "dunes"}, errUnknownIcon},
		{"unknown cover", "set_note_cover", map[string]any{"note_id": noteID, "preset": "book"}, errUnknownCover},
		{"unknown color", "set_note_cover", map[string]any{"note_id": noteID, "preset": "dunes", "color": "#000000"}, errUnknownColor},
		{"bad note id on remove", "remove_note_cover", map[string]any{"note_id": "x"}, errInvalidNoteID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text, isErr := callTool(t, tools, tt.tool, tt.args)
			assert.True(t, isErr)
			assert.Equal(t, tt.want.Error(), text)
		})
	}

	id := uuid.FromStringOrNil(noteID)
	uc.EXPECT().SetIconPreset(gomock.Any(), userID, id, "book", "#73B0FFFF").Return(models.Note{}, models.ErrForbidden)
	text, isErr := callTool(t, tools, "set_note_icon", map[string]any{"note_id": noteID, "preset": "book"})
	assert.True(t, isErr)
	assert.Equal(t, errForbidden.Error(), text)
}

func TestRemoveAppearanceTools(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID := uuid.NewV4()
	args := map[string]any{"note_id": noteID.String()}

	uc.EXPECT().DeleteIcon(gomock.Any(), userID, noteID).Return(models.Note{}, nil)
	text, isErr := callTool(t, tools, "remove_note_icon", args)
	assert.False(t, isErr)
	assert.Equal(t, "Готово: иконка заметки убрана", text)

	uc.EXPECT().DeleteHeader(gomock.Any(), userID, noteID).Return(models.Note{}, models.ErrNoteNotFound)
	text, isErr = callTool(t, tools, "remove_note_cover", args)
	assert.True(t, isErr)
	assert.Equal(t, errNoteNotFound.Error(), text)
}

func TestRenameNoteTool(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID, firstID, secondID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	note := models.Note{ID: noteID, Title: "Старое", Version: 4, Blocks: []models.Block{
		{ID: firstID, Content: []byte(`{"type":"text","text":"a"}`)},
		{ID: secondID, Content: []byte(`{"type":"text","text":"b"}`)},
	}}
	args := map[string]any{"note_id": noteID.String(), "title": "  Новое  "}

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil)
	uc.EXPECT().UpdateNote(gomock.Any(), userID, noteID, gomock.Any()).
		DoAndReturn(func(_, _, _ any, req notes.UpdateNoteRequest) (models.Note, error) {
			assert.Equal(t, int64(4), req.ExpectedVersion)
			assert.Equal(t, "Новое", req.Title)
			assert.Nil(t, req.TagIDs)
			assert.Nil(t, req.Icon)
			require.Len(t, req.Blocks, 2)
			assert.Equal(t, firstID, *req.Blocks[0].ID)
			assert.Equal(t, secondID, *req.Blocks[1].ID)
			assert.JSONEq(t, `{"type":"text","text":"b"}`, string(req.Blocks[1].Content))
			return models.Note{}, nil
		})
	text, isErr := callTool(t, tools, "rename_note", args)
	assert.False(t, isErr)
	assert.Equal(t, "Готово: заметка переименована в «Новое»", text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil).Times(2)
	uc.EXPECT().UpdateNote(gomock.Any(), userID, noteID, gomock.Any()).Return(models.Note{}, models.ErrNoteConflict)
	uc.EXPECT().UpdateNote(gomock.Any(), userID, noteID, gomock.Any()).Return(models.Note{}, nil)
	_, isErr = callTool(t, tools, "rename_note", args)
	assert.False(t, isErr)
}

func TestRenameNoteToolErrors(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID := uuid.NewV4()
	call := func(title string) (string, bool) {
		return callTool(t, tools, "rename_note", map[string]any{"note_id": noteID.String(), "title": title})
	}

	text, isErr := call("   ")
	assert.True(t, isErr)
	assert.Equal(t, errEmptyTitle.Error(), text)

	text, _ = callTool(t, tools, "rename_note", map[string]any{"note_id": "x", "title": "a"})
	assert.Equal(t, errInvalidNoteID.Error(), text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{}, nil)
	uc.EXPECT().UpdateNote(gomock.Any(), userID, noteID, gomock.Any()).Return(models.Note{}, models.ErrValidation)
	text, _ = call("длинное")
	assert.Equal(t, errLongTitle.Error(), text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{}, models.ErrNoteNotFound)
	text, _ = call("новое")
	assert.Equal(t, errNoteNotFound.Error(), text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{}, nil).Times(2)
	uc.EXPECT().UpdateNote(gomock.Any(), userID, noteID, gomock.Any()).Return(models.Note{}, models.ErrNoteConflict).Times(2)
	text, _ = call("новое")
	assert.Equal(t, errConflict.Error(), text)
}

func TestSetFavoriteTool(t *testing.T) {
	tools, uc, userID := newTools(t)
	noteID := uuid.NewV4()

	uc.EXPECT().AddFavorite(gomock.Any(), userID, noteID).Return(nil)
	text, isErr := callTool(t, tools, "set_favorite", map[string]any{"note_id": noteID.String(), "favorite": true})
	assert.False(t, isErr)
	assert.Equal(t, "Готово: заметка в избранном", text)

	uc.EXPECT().RemoveFavorite(gomock.Any(), userID, noteID).Return(nil)
	text, isErr = callTool(t, tools, "set_favorite", map[string]any{"note_id": noteID.String(), "favorite": false})
	assert.False(t, isErr)
	assert.Equal(t, "Готово: заметка убрана из избранного", text)

	uc.EXPECT().AddFavorite(gomock.Any(), userID, noteID).Return(models.ErrNoteNotFound)
	text, isErr = callTool(t, tools, "set_favorite", map[string]any{"note_id": noteID.String(), "favorite": true})
	assert.True(t, isErr)
	assert.Equal(t, errNoteNotFound.Error(), text)

	text, _ = callTool(t, tools, "set_favorite", map[string]any{"note_id": "x", "favorite": true})
	assert.Equal(t, errInvalidNoteID.Error(), text)
}

func TestFindPreset(t *testing.T) {
	preset, ok := findPreset(notes.IconPresets, " HEART ")
	assert.True(t, ok)
	assert.Equal(t, "heart", preset.ID)

	_, ok = findPreset(notes.IconPresets, "")
	assert.False(t, ok)

	assert.Contains(t, presetList(notes.CoverPresets), "dunes (дюны)")
	assert.Contains(t, colorList(), "серый")
}
