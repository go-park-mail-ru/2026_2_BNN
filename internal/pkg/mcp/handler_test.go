package mcp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"bnn/internal/models"
	authmocks "bnn/internal/pkg/auth/mocks"
	"bnn/internal/pkg/metrics"
	notesmocks "bnn/internal/pkg/notes/mocks"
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

func newSessionWithMetrics(t *testing.T, m metrics.MCP) (*mcp.ClientSession, *notesmocks.MockUsecase, *tagsmocks.MockUsecase, uuid.UUID) {
	ctrl := gomock.NewController(t)
	authUC := authmocks.NewMockUsecase(ctrl)
	notesUC := notesmocks.NewMockUsecase(ctrl)
	tagsUC := tagsmocks.NewMockUsecase(ctrl)
	userID := uuid.NewV4()
	authUC.EXPECT().AuthenticateAPIToken(gomock.Any(), testToken).Return(userID, nil).AnyTimes()

	server := httptest.NewServer(NewHandler(authUC, notesUC, tagsUC, m))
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
			// Только update_block перезаписывает данные пользователя.
			assert.Equal(t, lo.ToPtr(tool.Name == "update_block"), tool.Annotations.DestructiveHint, tool.Name)
		}
	}
	assert.ElementsMatch(t, []string{
		"list_notes", "get_note", "search_notes", "list_open_tasks", "list_favorites", "list_notifications",
		"set_checklist_items", "create_note", "add_blocks", "update_block",
		"list_tags", "create_tag", "add_note_tag", "remove_note_tag",
	}, names)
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

	parentID, childID := uuid.NewV4(), uuid.NewV4()
	updated := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	tree := []models.Note{
		{ID: childID, ParentNoteID: &parentID, Title: "Подзаметка", Role: roleOwner, UpdatedAt: updated},
		{ID: parentID, Title: "План", Role: roleOwner, UpdatedAt: updated},
	}
	uc.EXPECT().GetNotes(gomock.Any(), userID, int64(defaultNotesLimit), int64(0)).Return(tree, nil)
	text, _ = callTool(t, session, "list_notes", nil)
	assert.Equal(t, "- План (id: "+parentID.String()+", роль: владелец, изменена: 2026-12-01)\n"+
		"  - Подзаметка (id: "+childID.String()+", роль: владелец, изменена: 2026-12-01)\n", text)

	uc.EXPECT().GetNotesByTag(gomock.Any(), userID, "учёба", int64(defaultNotesLimit), int64(0)).Return(tree[:1], nil)
	text, _ = callTool(t, session, "list_notes", map[string]any{"tag": "учёба"})
	assert.Equal(t, "- Подзаметка (id: "+childID.String()+", роль: владелец, родитель: "+parentID.String()+", изменена: 2026-12-01)\n", text)

	uc.EXPECT().GetNotesByTag(gomock.Any(), userID, "учёба", int64(defaultNotesLimit), int64(0)).Return(nil, models.ErrValidation)
	text, isErr = callTool(t, session, "list_notes", map[string]any{"tag": "учёба"})
	assert.True(t, isErr)
	assert.Equal(t, errInvalidArgs.Error(), text)
}

func TestGetNoteTool(t *testing.T) {
	session, uc, userID := newSession(t)
	noteID := uuid.NewV4()

	childID := uuid.NewV4()
	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{Title: "План", Role: roleViewer}, nil)
	uc.EXPECT().GetChildNotes(gomock.Any(), userID, noteID).Return([]models.Note{{ID: childID, Title: "Подзаметка"}}, nil)
	text, isErr := callTool(t, session, "get_note", map[string]any{"note_id": noteID.String()})
	assert.False(t, isErr)
	assert.Equal(t, "# План\nРоль: читатель\n\n"+emptyNote+"\n\nПодзаметки:\n- Подзаметка (id: "+childID.String()+")\n", text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{Title: "План"}, nil)
	uc.EXPECT().GetChildNotes(gomock.Any(), userID, noteID).Return(nil, errors.New("db down"))
	text, isErr = callTool(t, session, "get_note", map[string]any{"note_id": noteID.String()})
	assert.True(t, isErr)
	assert.Equal(t, errInternal.Error(), text)

	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(models.Note{}, models.ErrNoteNotFound)
	text, isErr = callTool(t, session, "get_note", map[string]any{"note_id": noteID.String()})
	assert.True(t, isErr)
	assert.Equal(t, errNoteNotFound.Error(), text)

	text, isErr = callTool(t, session, "get_note", map[string]any{"note_id": "bad"})
	assert.True(t, isErr)
	assert.Equal(t, errInvalidNoteID.Error(), text)
}

func TestSetChecklistItemsTool(t *testing.T) {
	session, uc, userID := newSession(t)
	noteID, firstID, secondID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	args := func(items ...map[string]any) map[string]any {
		return map[string]any{"note_id": noteID.String(), "items": items}
	}
	item := func(id uuid.UUID, checked bool) map[string]any {
		return map[string]any{"block_id": id.String(), "checked": checked}
	}

	uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, firstID, true).Return(nil)
	uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, secondID, false).Return(nil)
	text, isErr := callTool(t, session, "set_checklist_items", args(item(firstID, true), item(secondID, false)))
	assert.False(t, isErr)
	assert.Equal(t, "Готово: изменено пунктов: 2 из 2\n"+
		"- "+firstID.String()+": "+itemChecked+"\n"+
		"- "+secondID.String()+": "+itemUnchecked+"\n", text)

	// Один пункт не нашёлся — остальные всё равно меняются.
	uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, firstID, true).Return(models.ErrBlockNotFound)
	uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, secondID, true).Return(nil)
	text, isErr = callTool(t, session, "set_checklist_items", args(item(firstID, true), item(secondID, true)))
	assert.False(t, isErr)
	assert.Equal(t, "Готово: изменено пунктов: 1 из 2\n"+
		"- "+firstID.String()+": ошибка — "+errBlockNotFound.Error()+"\n"+
		"- "+secondID.String()+": "+itemChecked+"\n", text)

	// Ни один пункт не изменился — это ошибка.
	for err, want := range map[error]error{
		models.ErrBlockNotFound: errBlockNotFound,
		models.ErrValidation:    errInvalidArgs,
		models.ErrNoteConflict:  errConflict,
	} {
		uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, firstID, true).Return(err)
		text, isErr = callTool(t, session, "set_checklist_items", args(item(firstID, true)))
		assert.True(t, isErr)
		assert.Equal(t, want.Error(), text)
	}

	// Нет прав или заметки — останавливаемся на первом пункте.
	for err, want := range map[error]error{
		models.ErrForbidden:    errForbidden,
		models.ErrNoteNotFound: errNoteNotFound,
	} {
		uc.EXPECT().SetChecklistItem(gomock.Any(), userID, noteID, firstID, true).Return(err)
		text, isErr = callTool(t, session, "set_checklist_items", args(item(firstID, true), item(secondID, true)))
		assert.True(t, isErr)
		assert.Equal(t, want.Error(), text)
	}

	text, isErr = callTool(t, session, "set_checklist_items", map[string]any{"note_id": "bad", "items": []map[string]any{item(firstID, true)}})
	assert.True(t, isErr)
	assert.Equal(t, errInvalidNoteID.Error(), text)

	// Кривой id второго пункта — не меняем даже первый.
	text, isErr = callTool(t, session, "set_checklist_items", args(item(firstID, true), map[string]any{"block_id": "bad", "checked": true}))
	assert.True(t, isErr)
	assert.Equal(t, errInvalidBlockID.Error(), text)

	text, isErr = callTool(t, session, "set_checklist_items", args())
	assert.True(t, isErr)
	assert.Equal(t, errInvalidItems.Error(), text)

	many := make([]map[string]any, maxChecklistItems+1)
	for i := range many {
		many[i] = item(firstID, true)
	}
	text, isErr = callTool(t, session, "set_checklist_items", args(many...))
	assert.True(t, isErr)
	assert.Equal(t, errInvalidItems.Error(), text)
}

func TestListFavoritesTool(t *testing.T) {
	session, uc, userID := newSession(t)
	noteID := uuid.NewV4()
	updated := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	uc.EXPECT().GetFavorites(gomock.Any(), userID).Return([]models.Note{{ID: noteID, Title: "Важное", UpdatedAt: updated}}, nil)
	text, isErr := callTool(t, session, "list_favorites", nil)
	assert.False(t, isErr)
	assert.Equal(t, "- Важное (id: "+noteID.String()+", изменена: 2026-12-01)\n", text)

	uc.EXPECT().GetFavorites(gomock.Any(), userID).Return(nil, nil)
	text, _ = callTool(t, session, "list_favorites", nil)
	assert.Equal(t, noFavorites, text)

	uc.EXPECT().GetFavorites(gomock.Any(), userID).Return(nil, errors.New("db down"))
	text, isErr = callTool(t, session, "list_favorites", nil)
	assert.True(t, isErr)
	assert.Equal(t, errInternal.Error(), text)
}

func TestHandlerRejectsBadToken(t *testing.T) {
	ctrl := gomock.NewController(t)
	authUC := authmocks.NewMockUsecase(ctrl)
	authUC.EXPECT().AuthenticateAPIToken(gomock.Any(), "wrong").Return(uuid.Nil, models.ErrInvalidToken)
	server := httptest.NewServer(NewHandler(authUC, notesmocks.NewMockUsecase(ctrl), tagsmocks.NewMockUsecase(ctrl), &recordingMetrics{}))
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

func TestTextResultCut(t *testing.T) {
	short := textResult("коротко")
	assert.Equal(t, "коротко", short.Content[0].(*mcp.TextContent).Text)

	long := textResult(strings.Repeat("я", maxResultRunes+10))
	text := long.Content[0].(*mcp.TextContent).Text
	assert.True(t, strings.HasSuffix(text, resultCut))
	assert.Equal(t, maxResultRunes+utf8.RuneCountInString(resultCut), utf8.RuneCountInString(text))
}
