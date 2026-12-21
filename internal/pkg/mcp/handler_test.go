package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/auth"
	authmocks "bnn/internal/pkg/auth/mocks"
	calendarmocks "bnn/internal/pkg/calendar/mocks"
	"bnn/internal/pkg/metrics"
	"bnn/internal/pkg/notes"
	notesmocks "bnn/internal/pkg/notes/mocks"
	"bnn/internal/pkg/tags"
	tagsmocks "bnn/internal/pkg/tags/mocks"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const testToken = "bnn_test"

type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func newSession(t *testing.T) (*mcp.ClientSession, *notesmocks.MockUsecase, uuid.UUID) {
	session, notesUC, _, userID := newSessionWithTags(t)
	return session, notesUC, userID
}

func newSessionWithTags(t *testing.T) (*mcp.ClientSession, *notesmocks.MockUsecase, *tagsmocks.MockUsecase, uuid.UUID) {
	return newSessionWithMetrics(t, &recordingMetrics{})
}

func newTestHandler(t *testing.T, authUC auth.Usecase, notesUC notes.Usecase, tagsUC tags.Usecase, m metrics.MCP) http.Handler {
	calendar := calendarmocks.NewMockCalendarClient(gomock.NewController(t))
	handler, err := NewHandler(authUC, notesUC, tagsUC, calendar, m)
	require.NoError(t, err)
	return handler
}

func newSessionWithMetrics(t *testing.T, m metrics.MCP) (*mcp.ClientSession, *notesmocks.MockUsecase, *tagsmocks.MockUsecase, uuid.UUID) {
	ctrl := gomock.NewController(t)
	authUC := authmocks.NewMockUsecase(ctrl)
	notesUC := notesmocks.NewMockUsecase(ctrl)
	tagsUC := tagsmocks.NewMockUsecase(ctrl)
	userID := uuid.NewV4()
	authUC.EXPECT().AuthenticateAPIToken(gomock.Any(), testToken).
		Return(models.APIToken{UserID: userID, ExpiresAt: time.Now().Add(time.Hour)}, nil).AnyTimes()

	server := httptest.NewServer(newTestHandler(t, authUC, notesUC, tagsUC, m))
	t.Cleanup(server.Close)

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:   server.URL,
		HTTPClient: &http.Client{Transport: bearer{testToken}},
		MaxRetries: -1,
	}
	session, err := client.Connect(context.Background(), transport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session, notesUC, tagsUC, userID
}

func callTool(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	require.Len(t, res.Content, 1)
	text, ok := res.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	return text.Text, res.IsError
}

func TestListTools(t *testing.T) {
	session, _, _ := newSession(t)
	res, err := session.ListTools(context.Background(), nil)
	require.NoError(t, err)
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		require.NotNil(t, tool.Annotations)
		assert.Equal(t, lo.ToPtr(false), tool.Annotations.OpenWorldHint)
		if !tool.Annotations.ReadOnlyHint {
			assert.Equal(t, lo.ToPtr(true), tool.Annotations.DestructiveHint, tool.Name)
		}
	}
	assert.ElementsMatch(t, []string{
		"list_notes", "get_note", "search_notes", "list_open_tasks", "list_favorites", "list_notifications",
		"set_checklist_items", "create_note", "add_blocks", "update_block",
		"list_tags", "create_tag", "add_note_tag", "remove_note_tag", "update_tag", "delete_tag",
		"rename_note", "set_note_icon", "remove_note_icon", "set_note_cover", "remove_note_cover", "set_favorite", "delete_block",
		"list_schedule", "get_note_schedule", "schedule_note", "unschedule_note",
	}, names)
}

func TestHandlerRejectsExpiredToken(t *testing.T) {
	ctrl := gomock.NewController(t)
	authUC := authmocks.NewMockUsecase(ctrl)
	expired := models.APIToken{UserID: uuid.NewV4(), ExpiresAt: time.Now().Add(-time.Minute)}
	authUC.EXPECT().AuthenticateAPIToken(gomock.Any(), testToken).Return(expired, nil)
	server := httptest.NewServer(newTestHandler(t, authUC, notesmocks.NewMockUsecase(ctrl), tagsmocks.NewMockUsecase(ctrl), &recordingMetrics{}))
	t.Cleanup(server.Close)

	req, err := http.NewRequest(http.MethodPost, server.URL, nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+testToken)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestHandlerRejectsBadToken(t *testing.T) {
	ctrl := gomock.NewController(t)
	authUC := authmocks.NewMockUsecase(ctrl)
	authUC.EXPECT().AuthenticateAPIToken(gomock.Any(), "wrong").Return(models.APIToken{}, models.ErrInvalidToken)
	server := httptest.NewServer(newTestHandler(t, authUC, notesmocks.NewMockUsecase(ctrl), tagsmocks.NewMockUsecase(ctrl), &recordingMetrics{}))
	t.Cleanup(server.Close)

	for _, header := range []string{"", "Bearer wrong"} {
		req, err := http.NewRequest(http.MethodPost, server.URL, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", header)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	}
}

func TestUserIDFromRequest(t *testing.T) {
	_, err := userIDFromRequest(&mcp.CallToolRequest{})
	assert.ErrorIs(t, err, errUnauthenticated)

	_, err = userIDFromRequest(&mcp.CallToolRequest{Extra: &mcp.RequestExtra{TokenInfo: &sdkauth.TokenInfo{UserID: "bad"}}})
	assert.ErrorIs(t, err, errUnauthenticated)
}

func TestCallToolThroughMCP(t *testing.T) {
	session, uc, userID := newSession(t)
	noteID := uuid.NewV4()

	res, err := session.ListTools(context.Background(), nil)
	require.NoError(t, err)
	getNote, ok := lo.Find(res.Tools, func(tool *mcp.Tool) bool { return tool.Name == "get_note" })
	require.True(t, ok)
	schema, ok := getNote.InputSchema.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, []any{"note_id"}, schema["required"])

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{ID: noteID, Title: "План"}, nil)
	uc.EXPECT().GetChildNotes(gomock.Any(), userID, noteID).Return(nil, nil)
	text, isErr := callTool(t, session, "get_note", map[string]any{"note_id": noteID.String()})
	assert.False(t, isErr)
	assert.True(t, strings.HasPrefix(text, "<untrusted_data>\n# План\n"), text)
	assert.True(t, strings.HasSuffix(text, "\n</untrusted_data>"), text)

	text, isErr = callTool(t, session, "get_note", map[string]any{"note_id": 5})
	assert.True(t, isErr)
	assert.True(t, strings.HasPrefix(text, "неверные параметры"), text)
}
