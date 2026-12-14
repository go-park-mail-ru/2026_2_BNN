package aitools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	notesmocks "bnn/internal/pkg/notes/mocks"
	tagsmocks "bnn/internal/pkg/tags/mocks"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

type testTools struct {
	list   []Tool
	userID uuid.UUID
}

func newTools(t *testing.T) (*testTools, *notesmocks.MockUsecase, uuid.UUID) {
	tools, notesUC, _, userID := newToolsWithTags(t)
	return tools, notesUC, userID
}

func newToolsWithTags(t *testing.T) (*testTools, *notesmocks.MockUsecase, *tagsmocks.MockUsecase, uuid.UUID) {
	ctrl := gomock.NewController(t)
	notesUC := notesmocks.NewMockUsecase(ctrl)
	tagsUC := tagsmocks.NewMockUsecase(ctrl)
	userID := uuid.NewV4()
	return &testTools{list: New(notesUC, tagsUC), userID: userID}, notesUC, tagsUC, userID
}

func callTool(t *testing.T, tools *testTools, name string, args map[string]any) (string, bool) {
	tool, ok := lo.Find(tools.list, func(tool Tool) bool { return tool.Name == name })
	require.True(t, ok, name)

	raw, err := json.Marshal(args)
	require.NoError(t, err)

	text, err := tool.Run(context.Background(), tools.userID, raw)
	if err != nil {
		return err.Error(), true
	}
	return text, false
}

func TestNew(t *testing.T) {
	tools, _, _ := newTools(t)

	var names []string
	for _, tool := range tools.list {
		names = append(names, tool.Name)
		assert.NotEmpty(t, tool.Description, tool.Name)
		assert.Equal(t, "object", tool.InputSchema.Type, tool.Name)
		assert.Equal(t, tool.Name == "update_block", tool.Destructive, tool.Name)
		if tool.ReadOnly {
			assert.False(t, tool.Idempotent, tool.Name)
		}
	}
	assert.ElementsMatch(t, []string{
		"list_notes", "get_note", "search_notes", "list_open_tasks", "list_favorites", "list_notifications",
		"set_checklist_items", "create_note", "add_blocks", "update_block",
		"list_tags", "create_tag", "add_note_tag", "remove_note_tag",
	}, names)
}

func TestRunInvalidArgs(t *testing.T) {
	tools, _, _ := newTools(t)
	tool, _ := lo.Find(tools.list, func(tool Tool) bool { return tool.Name == "get_note" })

	for _, raw := range []string{`[]`, `{"note_id": 5}`, `{}`, `{"note_id": "x", "extra": 1}`, `не json`} {
		_, err := tool.Run(context.Background(), tools.userID, json.RawMessage(raw))
		assert.ErrorIs(t, err, errInvalidArgs, raw)
	}

	_, err := tool.Run(context.Background(), tools.userID, json.RawMessage(`{"note_id": 5}`))
	assert.True(t, strings.HasPrefix(err.Error(), errInvalidArgs.Error()+": "))
}
