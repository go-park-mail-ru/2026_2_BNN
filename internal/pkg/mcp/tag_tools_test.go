package mcp

import (
	"errors"
	"testing"

	"bnn/internal/models"

	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
)

func TestListTagsTool(t *testing.T) {
	session, _, uc, userID := newSessionWithTags(t)

	uc.EXPECT().ListTags(gomock.Any(), userID).Return([]models.Tag{
		{Name: "учёба", Color: "#73B0FFFF"},
		{Name: "дом", Color: "#F47C7CFF"},
	}, nil)
	text, isErr := callTool(t, session, "list_tags", nil)
	assert.False(t, isErr)
	assert.Equal(t, "- учёба (цвет: #73B0FFFF)\n- дом (цвет: #F47C7CFF)\n", text)

	uc.EXPECT().ListTags(gomock.Any(), userID).Return(nil, nil)
	text, _ = callTool(t, session, "list_tags", nil)
	assert.Equal(t, noTags, text)

	uc.EXPECT().ListTags(gomock.Any(), userID).Return(nil, errors.New("db down"))
	text, isErr = callTool(t, session, "list_tags", nil)
	assert.True(t, isErr)
	assert.Equal(t, errInternal.Error(), text)
}

func TestCreateTagTool(t *testing.T) {
	session, _, uc, userID := newSessionWithTags(t)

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
			text, isErr := callTool(t, session, "create_tag", args)
			assert.False(t, isErr)
			assert.Equal(t, "Готово: тег «учёба» создан", text)
		})
	}

	for err, want := range map[error]error{
		models.ErrValidation: errInvalidTag,
		models.ErrTagExists:  errTagExists,
	} {
		uc.EXPECT().CreateTag(gomock.Any(), userID, "учёба", defaultTagColor).Return(models.Tag{}, err)
		text, isErr := callTool(t, session, "create_tag", map[string]any{"name": "учёба"})
		assert.True(t, isErr)
		assert.Equal(t, want.Error(), text)
	}
}
