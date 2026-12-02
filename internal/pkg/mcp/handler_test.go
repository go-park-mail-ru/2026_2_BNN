package mcp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"bnn/internal/models"
	authmocks "bnn/internal/pkg/auth/mocks"
	notesmocks "bnn/internal/pkg/notes/mocks"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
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
	ctrl := gomock.NewController(t)
	authUC := authmocks.NewMockUsecase(ctrl)
	notesUC := notesmocks.NewMockUsecase(ctrl)
	userID := uuid.NewV4()
	authUC.EXPECT().AuthenticateAPIToken(gomock.Any(), testToken).Return(userID, nil).AnyTimes()

	server := httptest.NewServer(NewHandler(authUC, notesUC))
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
	return session, notesUC, userID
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
	}
	assert.ElementsMatch(t, []string{"ping", "list_notes", "get_note", "set_checklist_item"}, names)
}

func TestPing(t *testing.T) {
	session, _, _ := newSession(t)
	text, isErr := callTool(t, session, "ping", nil)
	assert.False(t, isErr)
	assert.Equal(t, "pong", text)
}

func TestListNotesTool(t *testing.T) {
	session, uc, userID := newSession(t)

	uc.EXPECT().GetNotes(gomock.Any(), userID, int64(defaultNotesLimit), int64(0)).Return(nil, nil)
	text, isErr := callTool(t, session, "list_notes", nil)
	assert.False(t, isErr)
	assert.Equal(t, noNotes, text)

	uc.EXPECT().GetNotes(gomock.Any(), userID, int64(5), int64(10)).Return(nil, errors.New("db down"))
	text, isErr = callTool(t, session, "list_notes", map[string]any{"limit": 5, "offset": 10})
	assert.True(t, isErr)
	assert.Equal(t, errInternal.Error(), text)

	for _, args := range []map[string]any{{"limit": 101}, {"limit": -1}, {"offset": -1}} {
		text, isErr = callTool(t, session, "list_notes", args)
		assert.True(t, isErr)
		assert.Equal(t, errInvalidPage.Error(), text)
	}
}

func TestGetNoteTool(t *testing.T) {
	session, uc, userID := newSession(t)
	noteID := uuid.NewV4()

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{Title: "План"}, nil)
	text, isErr := callTool(t, session, "get_note", map[string]any{"note_id": noteID.String()})
	assert.False(t, isErr)
	assert.Equal(t, "# План\n\n"+emptyNote, text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{}, models.ErrNoteNotFound)
	text, isErr = callTool(t, session, "get_note", map[string]any{"note_id": noteID.String()})
	assert.True(t, isErr)
	assert.Equal(t, errNoteNotFound.Error(), text)

	text, isErr = callTool(t, session, "get_note", map[string]any{"note_id": "bad"})
	assert.True(t, isErr)
	assert.Equal(t, errInvalidNoteID.Error(), text)
}

func TestSetChecklistItemTool(t *testing.T) {
	session, uc, userID := newSession(t)
	noteID, blockID := uuid.NewV4(), uuid.NewV4()
	args := func(checked bool) map[string]any {
		return map[string]any{"note_id": noteID.String(), "block_id": blockID.String(), "checked": checked}
	}

	uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, blockID, true).Return(nil)
	text, isErr := callTool(t, session, "set_checklist_item", args(true))
	assert.False(t, isErr)
	assert.Equal(t, itemChecked, text)

	uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, blockID, false).Return(nil)
	text, _ = callTool(t, session, "set_checklist_item", args(false))
	assert.Equal(t, itemUnchecked, text)

	for err, want := range map[error]error{
		models.ErrBlockNotFound: errBlockNotFound,
		models.ErrForbidden:     errForbidden,
		models.ErrValidation:    errInvalidArgs,
	} {
		uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, blockID, true).Return(err)
		text, isErr = callTool(t, session, "set_checklist_item", args(true))
		assert.True(t, isErr)
		assert.Equal(t, want.Error(), text)
	}

	text, isErr = callTool(t, session, "set_checklist_item", map[string]any{"note_id": "bad", "block_id": blockID.String(), "checked": true})
	assert.True(t, isErr)
	assert.Equal(t, errInvalidNoteID.Error(), text)

	text, isErr = callTool(t, session, "set_checklist_item", map[string]any{"note_id": noteID.String(), "block_id": "bad", "checked": true})
	assert.True(t, isErr)
	assert.Equal(t, errInvalidBlockID.Error(), text)
}

func TestHandlerRejectsBadToken(t *testing.T) {
	ctrl := gomock.NewController(t)
	authUC := authmocks.NewMockUsecase(ctrl)
	authUC.EXPECT().AuthenticateAPIToken(gomock.Any(), "wrong").Return(uuid.Nil, models.ErrInvalidToken)
	server := httptest.NewServer(NewHandler(authUC, notesmocks.NewMockUsecase(ctrl)))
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
