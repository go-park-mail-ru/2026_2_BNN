package postgres_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/database"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/notes/delivery/http/api"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/require"
)

func TestDeleteNotificationRemovesOnlyRecipientsItem(t *testing.T) {
	h := newCollaborationHTTP(t)
	id := uuid.NewV4()
	otherID := uuid.NewV4()
	_, err := h.pool.Exec(h.ctx, `INSERT INTO note_notifications (id, user_id, type, actor_login, note_id, note_title)
		VALUES ($1, $2, 'note_reminder', '', $3, 'Reminder'), ($4, $5, 'note_reminder', '', $3, 'Other reminder')`,
		id, h.owner, h.noteID, otherID, h.editor)
	require.NoError(t, err)

	path := "/notifications/" + id.String()
	require.Equal(t, http.StatusUnauthorized, h.call(http.MethodDelete, path, uuid.Nil, nil).Code)
	require.Equal(t, http.StatusBadRequest, h.call(http.MethodDelete, "/notifications/invalid", h.owner, nil).Code)
	require.Equal(t, http.StatusNotFound, h.call(http.MethodDelete, path, h.editor, nil).Code)
	before, err := h.uc.GetNotifications(h.ctx, h.owner, 20, "")
	require.NoError(t, err)
	require.EqualValues(t, 1, before.UnreadCount)

	response := h.call(http.MethodDelete, path, h.owner, nil)
	require.Equal(t, http.StatusNoContent, response.Code)
	require.Empty(t, response.Body.String())
	require.Equal(t, http.StatusNotFound, h.call(http.MethodDelete, path, h.owner, nil).Code)
	list := h.call(http.MethodGet, "/notifications", h.owner, nil)
	require.Equal(t, http.StatusOK, list.Code)
	var page api.NotificationPage
	require.NoError(t, json.Unmarshal(list.Body.Bytes(), &page))
	require.Empty(t, page.Items)
	require.Zero(t, page.UnreadCount)
	other, err := h.uc.GetNotifications(h.ctx, h.editor, 20, "")
	require.NoError(t, err)
	require.Len(t, other.Items, 1)
	require.Equal(t, otherID, other.Items[0].ID)
}

func TestNotificationsPersistGroupAndRespectAccess(t *testing.T) {
	h := newCollaborationHTTP(t)
	save := func(actor uuid.UUID, title string) {
		t.Helper()
		current := h.snapshot()
		_, err := h.uc.UpdateNote(h.ctx, actor, h.noteID, notes.UpdateNoteRequest{Title: title, ExpectedVersion: current.Version})
		require.NoError(t, err)
	}
	page := func(user uuid.UUID, query string) api.NotificationPage {
		t.Helper()
		response := h.call(http.MethodGet, "/notifications"+query, user, nil)
		require.Equal(t, 200, response.Code, response.Body.String())
		var result api.NotificationPage
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
		require.NotNil(t, result.Items)
		return result
	}
	require.Equal(t, 401, h.call(http.MethodGet, "/notifications", uuid.Nil, nil).Code)
	require.Equal(t, 400, h.call(http.MethodGet, "/notifications?cursor=bad", h.owner, nil).Code)
	require.Equal(t, 400, h.call(http.MethodGet, "/notifications?limit=0", h.owner, nil).Code)
	save(h.editor, "first")
	first := page(h.owner, "")
	require.Len(t, first.Items, 1)
	require.Equal(t, int64(1), first.UnreadCount)
	require.True(t, first.Items[0].NoteAvailable)
	require.Equal(t, "u"+h.editor.String()[:8], first.Items[0].Actor.Login)
	require.Empty(t, page(h.editor, "").Items)
	save(h.editor, "second")
	second := page(h.owner, "")
	require.Len(t, second.Items, 1)
	require.Equal(t, first.Items[0].Id, second.Items[0].Id)
	require.Equal(t, "second", second.Items[0].NoteTitle)

	foreign := "/notifications/" + first.Items[0].Id.String() + "/read"
	require.Equal(t, 404, h.call(http.MethodPost, foreign, h.editor, nil).Code)
	require.Equal(t, 204, h.call(http.MethodPost, foreign, h.owner, nil).Code)
	read := page(h.owner, "")
	require.Zero(t, read.UnreadCount)
	require.NotNil(t, read.Items[0].ReadAt)
	require.Equal(t, 204, h.call(http.MethodPost, foreign, h.owner, nil).Code)
	require.Equal(t, read.Items[0].ReadAt, page(h.owner, "").Items[0].ReadAt)

	save(h.editor, "third")
	third := page(h.owner, "")
	require.Len(t, third.Items, 2)
	require.Equal(t, int64(1), third.UnreadCount)
	require.NotEqual(t, third.Items[0].Id, first.Items[0].Id)
	one := page(h.owner, "?limit=1")
	require.NotNil(t, one.NextCursor)
	two := page(h.owner, "?limit=1&cursor="+*one.NextCursor)
	require.Len(t, two.Items, 1)
	require.NotEqual(t, one.Items[0].Id, two.Items[0].Id)
	require.Nil(t, two.NextCursor)

	before := page(h.owner, "")
	tx, err := h.pool.Begin(h.ctx)
	require.NoError(t, err)
	_, err = tx.Exec(h.ctx, "UPDATE notes SET title='rolled back' WHERE id=$1", h.noteID)
	require.NoError(t, err)
	require.NoError(t, database.RecordNoteEdit(h.ctx, tx, h.noteID, h.editor, database.DefaultMergeWindow))
	require.NoError(t, tx.Rollback(h.ctx))
	require.Equal(t, before, page(h.owner, ""))

	_, err = h.pool.Exec(h.ctx, "UPDATE note_notifications SET created_at=clock_timestamp()-interval '6 minutes' WHERE id=$1", third.Items[0].Id)
	require.NoError(t, err)
	save(h.editor, "last title")
	require.Len(t, page(h.owner, "").Items, 3)
	require.NoError(t, h.repo.RemoveCollaborator(h.ctx, h.noteID, h.viewer))
	for _, item := range page(h.viewer, "").Items {
		require.False(t, item.NoteAvailable)
	}
	require.NoError(t, h.uc.DeleteNote(h.ctx, h.owner, h.noteID))
	deleted := page(h.editor, "")
	require.Len(t, deleted.Items, 1)
	require.Equal(t, "note_deleted", string(deleted.Items[0].Type))
	require.Equal(t, "last title", deleted.Items[0].NoteTitle)
	require.False(t, deleted.Items[0].NoteAvailable)
	for _, item := range page(h.owner, "").Items {
		require.False(t, item.NoteAvailable)
	}
	again, err := h.uc.GetNotifications(h.ctx, h.editor, 20, "")
	require.NoError(t, err)
	again.Items[0].CreatedAt = again.Items[0].CreatedAt.UTC()
	require.Equal(t, models.Notification{ID: uuid.UUID(deleted.Items[0].Id), Type: "note_deleted", ActorLogin: "u" + h.owner.String()[:8], NoteID: h.noteID, NoteTitle: "last title", CreatedAt: deleted.Items[0].CreatedAt}, again.Items[0])
}
