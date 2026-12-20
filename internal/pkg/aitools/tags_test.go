package aitools

import (
	"errors"
	"testing"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
)

func TestListTagsTool(t *testing.T) {
	tools, _, uc, userID := newToolsWithTags(t)

	uc.EXPECT().ListTags(gomock.Any(), userID).Return([]models.Tag{
		{Name: "учёба", Color: "#73B0FFFF"},
		{Name: "дом", Color: "#F47C7CFF"},
	}, nil)
	text, isErr := callTool(t, tools, "list_tags", nil)
	assert.False(t, isErr)
	assert.Equal(t, "- учёба (цвет: #73B0FFFF)\n- дом (цвет: #F47C7CFF)\n", text)

	uc.EXPECT().ListTags(gomock.Any(), userID).Return(nil, nil)
	text, _ = callTool(t, tools, "list_tags", nil)
	assert.Equal(t, noTags, text)

	uc.EXPECT().ListTags(gomock.Any(), userID).Return(nil, errors.New("db down"))
	text, isErr = callTool(t, tools, "list_tags", nil)
	assert.True(t, isErr)
	assert.Equal(t, errInternal.Error(), text)
}

func TestCreateTagTool(t *testing.T) {
	tools, _, uc, userID := newToolsWithTags(t)

	tests := []struct {
		name  string
		color any
		want  string
	}{
		{"default color", nil, defaultTagColor},
		{"short color", "#FF8800", "#FF8800FF"},
		{"full color", "#FF880080", "#FF880080"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc.EXPECT().CreateTag(gomock.Any(), userID, "учёба", tt.want).Return(models.Tag{Name: "учёба"}, nil)
			args := map[string]any{"name": "учёба"}
			if tt.color != nil {
				args["color"] = tt.color
			}
			text, isErr := callTool(t, tools, "create_tag", args)
			assert.False(t, isErr)
			assert.Equal(t, "Готово: тег «учёба» создан", text)
		})
	}

	for err, want := range map[error]error{
		models.ErrValidation: errInvalidTag,
		models.ErrTagExists:  errTagExists,
	} {
		uc.EXPECT().CreateTag(gomock.Any(), userID, "учёба", defaultTagColor).Return(models.Tag{}, err)
		text, isErr := callTool(t, tools, "create_tag", map[string]any{"name": "учёба"})
		assert.True(t, isErr)
		assert.Equal(t, want.Error(), text)
	}
}

func TestUpdateTagTool(t *testing.T) {
	tools, _, uc, userID := newToolsWithTags(t)
	tagID := uuid.NewV4()
	list := []models.Tag{{ID: uuid.NewV4(), Name: "дом"}, {ID: tagID, Name: "Учёба", Color: "#73B0FFFF"}}

	tests := []struct {
		name      string
		args      map[string]any
		wantName  string
		wantColor string
	}{
		{"rename", map[string]any{"tag": " учёба ", "name": " Универ "}, "Универ", "#73B0FFFF"},
		{"recolor", map[string]any{"tag": "Учёба", "color": "#FF8800"}, "Учёба", "#FF8800FF"},
		{"both", map[string]any{"tag": "учёба", "name": "Универ", "color": "#FF880080"}, "Универ", "#FF880080"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc.EXPECT().ListTags(gomock.Any(), userID).Return(list, nil)
			uc.EXPECT().UpdateTag(gomock.Any(), userID, tagID, tt.wantName, tt.wantColor).Return(models.Tag{Name: tt.wantName}, nil)
			text, isErr := callTool(t, tools, "update_tag", tt.args)
			assert.False(t, isErr)
			assert.Equal(t, "Готово: тег «"+tt.wantName+"» обновлён", text)
		})
	}
}

func TestUpdateTagToolErrors(t *testing.T) {
	tools, _, uc, userID := newToolsWithTags(t)
	tagID := uuid.NewV4()
	list := []models.Tag{{ID: tagID, Name: "учёба", Color: "#73B0FFFF"}}

	text, isErr := callTool(t, tools, "update_tag", map[string]any{"tag": "учёба", "name": "  "})
	assert.True(t, isErr)
	assert.Equal(t, errNothingToChange.Error(), text)

	uc.EXPECT().ListTags(gomock.Any(), userID).Return(list, nil)
	text, _ = callTool(t, tools, "update_tag", map[string]any{"tag": "работа", "name": "дом"})
	assert.Equal(t, errTagNotFound.Error(), text)

	uc.EXPECT().ListTags(gomock.Any(), userID).Return(nil, errors.New("db down"))
	text, _ = callTool(t, tools, "update_tag", map[string]any{"tag": "учёба", "name": "дом"})
	assert.Equal(t, errInternal.Error(), text)

	for err, want := range map[error]error{
		models.ErrValidation:  errInvalidTag,
		models.ErrTagExists:   errTagExists,
		models.ErrTagNotFound: errTagNotFound,
	} {
		uc.EXPECT().ListTags(gomock.Any(), userID).Return(list, nil)
		uc.EXPECT().UpdateTag(gomock.Any(), userID, tagID, "дом", "#73B0FFFF").Return(models.Tag{}, err)
		text, isErr = callTool(t, tools, "update_tag", map[string]any{"tag": "учёба", "name": "дом"})
		assert.True(t, isErr)
		assert.Equal(t, want.Error(), text)
	}
}

func TestDeleteTagTool(t *testing.T) {
	tools, _, uc, userID := newToolsWithTags(t)
	tagID := uuid.NewV4()
	list := []models.Tag{{ID: tagID, Name: "Учёба"}}

	uc.EXPECT().ListTags(gomock.Any(), userID).Return(list, nil)
	uc.EXPECT().DeleteTag(gomock.Any(), userID, tagID).Return(nil)
	text, isErr := callTool(t, tools, "delete_tag", map[string]any{"tag": "учёба"})
	assert.False(t, isErr)
	assert.Equal(t, "Готово: тег «Учёба» удалён", text)

	uc.EXPECT().ListTags(gomock.Any(), userID).Return(list, nil)
	text, isErr = callTool(t, tools, "delete_tag", map[string]any{"tag": "дом"})
	assert.True(t, isErr)
	assert.Equal(t, errTagNotFound.Error(), text)

	uc.EXPECT().ListTags(gomock.Any(), userID).Return(list, nil)
	uc.EXPECT().DeleteTag(gomock.Any(), userID, tagID).Return(models.ErrTagNotFound)
	text, _ = callTool(t, tools, "delete_tag", map[string]any{"tag": "учёба"})
	assert.Equal(t, errTagNotFound.Error(), text)
}
