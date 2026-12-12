package mcp

import (
	"context"
	"testing"

	"bnn/internal/models"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestPrompts(t *testing.T) {
	session, _, _ := newSession(t)

	list, err := session.ListPrompts(context.Background(), nil)
	require.NoError(t, err)
	var names []string
	for _, p := range list.Prompts {
		names = append(names, p.Name)
	}
	assert.ElementsMatch(t, []string{"daily_summary", "open_tasks"}, names)

	for name, want := range map[string]string{"daily_summary": dailySummaryPrompt, "open_tasks": openTasksPrompt} {
		res, err := session.GetPrompt(context.Background(), &mcp.GetPromptParams{Name: name})
		require.NoError(t, err)
		require.Len(t, res.Messages, 1)
		assert.Equal(t, mcp.Role("user"), res.Messages[0].Role)
		assert.Equal(t, want, res.Messages[0].Content.(*mcp.TextContent).Text)
	}
}

func TestToolMetrics(t *testing.T) {
	m := &recordingMetrics{}
	session, uc, _, userID := newSessionWithMetrics(t, m)

	uc.EXPECT().GetFavorites(gomock.Any(), userID).Return(nil, nil)
	callTool(t, session, "list_favorites", nil)
	uc.EXPECT().GetFavorites(gomock.Any(), userID).Return(nil, models.ErrForbidden)
	callTool(t, session, "list_favorites", nil)
	_, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "no_such_tool"})
	require.Error(t, err)
	_, err = session.ListTools(context.Background(), nil)
	require.NoError(t, err)

	assert.Equal(t, []toolCall{
		{"list_favorites", resultOK},
		{"list_favorites", resultError},
		{unknownTool, resultFailed},
	}, m.recorded())
}
